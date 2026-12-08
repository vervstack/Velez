package jobs

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
)

type sidecarState struct {
	name     string
	image    string
	env      map[string]string
	imageEnv map[string]string
	info     container.InspectResponse
}

type sidecarSyncPlan struct {
	create   []verv.Sidecar
	recreate []verv.Sidecar
	remove   []sidecarState
}

// planSidecarSync validates the host before returning any operations.
func planSidecarSync(
	host, actualHost, appName string, desired []verv.Sidecar, actual []sidecarState, variables map[string]string,
) (sidecarSyncPlan, error) {
	var plan sidecarSyncPlan

	if host == "" || host != actualHost {
		return plan, rerrors.New("cannot change or remove the network namespace host")
	}

	existing := make(map[string]sidecarState, len(actual))
	for _, item := range actual {
		existing[item.name] = item
	}

	seen := make(map[string]bool, len(desired))
	for _, item := range desired {
		if item.Name == "" || item.Image == "" || seen[item.Name] || item.Name == appName ||
			(item.Role != verv.SidecarRoleHost && item.Role != verv.SidecarRoleMember) {
			return sidecarSyncPlan{}, rerrors.New("invalid or duplicate sidecar entry")
		}

		seen[item.Name] = true

		var desiredEnv map[string]string

		if item.Env != nil {
			var err error

			desiredEnv, _, err = planEnvSync(item.Env, nil, variables)
			if err != nil {
				return sidecarSyncPlan{}, rerrors.Wrap(err)
			}
		}

		if (item.Name == host) != (item.Role == verv.SidecarRoleHost) {
			return sidecarSyncPlan{}, rerrors.New("cannot change the network namespace host role")
		}

		current, exists := existing[item.Name]
		if !exists {
			if item.Name == host {
				return sidecarSyncPlan{}, rerrors.New("cannot create or replace the network namespace host")
			}

			plan.create = append(plan.create, item)

			continue
		}

		changed := isSidecarChanged(item, current, desiredEnv)

		if changed {
			if item.Name == host {
				return sidecarSyncPlan{}, rerrors.New("cannot change the network namespace host")
			}

			plan.recreate = append(plan.recreate, item)
		}
	}

	for _, item := range actual {
		if seen[item.name] {
			continue
		}

		if item.name == host {
			return sidecarSyncPlan{}, rerrors.New("cannot remove the network namespace host")
		}

		plan.remove = append(plan.remove, item)
	}

	return plan, nil
}

func isSidecarChanged(item verv.Sidecar, current sidecarState, desiredEnv map[string]string) bool {
	changed := item.Image != current.image
	if item.Vcn != nil {
		if item.Vcn.Hostname != "" && item.Vcn.Hostname != current.env["TS_HOSTNAME"] {
			changed = true
		}

		if item.Vcn.LoginServer != "" &&
			!strings.Contains(current.env["TS_EXTRA_ARGS"], "--login-server="+item.Vcn.LoginServer) {
			changed = true
		}
	}

	if item.Env != nil {
		expected := maps.Clone(current.imageEnv)
		if expected == nil {
			expected = make(map[string]string)
		}

		maps.Copy(expected, desiredEnv)

		applyExpectedVcnEnv(expected, item.Vcn)

		actualEnv := current.env
		if item.Vcn != nil {
			actualEnv = maps.Clone(current.env)
			delete(actualEnv, "TS_AUTHKEY")
		}

		changed = changed || !maps.Equal(expected, actualEnv)
	}

	return changed
}

func applyExpectedVcnEnv(env map[string]string, vcn *verv.SidecarVcn) {
	if vcn == nil {
		return
	}

	if vcn.Hostname != "" {
		env["TS_HOSTNAME"] = vcn.Hostname
	}

	if vcn.LoginServer != "" {
		env["TS_EXTRA_ARGS"] = "--login-server=" + vcn.LoginServer
	}
}

type syncSidecarsJob struct {
	storage        VervonomiconProvider
	runtimes       container_runtime.RuntimeResolver
	configService  service.ConfigurationService
	payload        *SyncVervonomiconPayload
	isValidateOnly bool
	connect        *connectServiceToVpnHandler
}

func (j *syncSidecarsJob) Do(ctx context.Context) error {
	p := j.payload

	files, err := j.storage.Vervonomicons().Get(ctx, p.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return rerrors.Wrap(errVervonomiconMissing)
	}

	req := p.Upgrade.GetUpgradeRequest()

	descriptor, err := vervonomicon.MergeEnvironment(files, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	if descriptor.Deployment.Sidecars == nil {
		return nil
	}

	runtime, err := j.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	app, found, err := runtime.Inspect(ctx, req.GetName())
	if err != nil {
		return rerrors.Wrap(err, "error inspecting app container")
	}

	if !found || app.Config == nil {
		return rerrors.Wrap(errSyncContainerMissing)
	}

	if !j.isValidateOnly {
		err = restoreInterruptedSidecars(ctx, runtime, p.ServiceName, descriptor.Deployment.NetworkHost,
			*descriptor.Deployment.Sidecars)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	actualHost, hostId, actual, err := inspectSidecarGroup(ctx, runtime, app)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = resolveSidecarImageEnv(ctx, runtime, *descriptor.Deployment.Sidecars, actual)
	if err != nil {
		return rerrors.Wrap(err)
	}

	variables := make(map[string]string)
	configName := vervonomicon.MatreshkaConfigName(p.ServiceName, app.Config.Image, app.Config.Labels)

	for _, sidecar := range *descriptor.Deployment.Sidecars {
		loaded, loadErr := loadVervonomiconVariables(ctx, j.configService, configName, sidecar.Env)
		if loadErr != nil {
			return rerrors.Wrap(loadErr)
		}

		maps.Copy(variables, loaded)
	}

	appName := strings.TrimPrefix(app.Name, "/")

	plan, err := planSidecarSync(
		descriptor.Deployment.NetworkHost, actualHost, appName, *descriptor.Deployment.Sidecars, actual, variables,
	)
	if err != nil {
		return rerrors.Wrap(err, "error planning sidecar sync")
	}

	if j.isValidateOnly {
		return nil
	}

	err = j.applyPlan(ctx, runtime, hostId, plan, variables)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return j.resumeMembers(ctx, runtime, *descriptor.Deployment.Sidecars)
}

func (j *syncSidecarsJob) resumeMembers(
	ctx context.Context, runtime container_runtime.ContainerRuntime, desired []verv.Sidecar,
) error {
	var err error

	for _, entry := range desired {
		if entry.Role == verv.SidecarRoleHost {
			continue
		}

		if entry.Vcn == nil {
			err = resumePlainSidecar(ctx, runtime, entry.Name)
			if err != nil {
				return rerrors.Wrap(err)
			}

			continue
		}

		if j.connect == nil {
			return rerrors.New("VCN sidecar provisioning unavailable")
		}

		err = j.connect.resumeSidecar(ctx, runtime, j.payload.ServiceName, entry)
		if err != nil {
			return rerrors.Wrap(err, "error resuming VCN sidecar")
		}
	}

	return nil
}

func resumePlainSidecar(ctx context.Context, runtime container_runtime.ContainerRuntime, name string) error {
	running, exists, err := runtime.IsContainerRunning(ctx, name)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting sidecar state")
	}

	if !exists {
		return rerrors.New("sidecar disappeared during sync")
	}

	if !running {
		err = runtime.Start(ctx, name)
		if err != nil {
			return rerrors.Wrap(err, "error starting sidecar")
		}
	}

	return nil
}

func (j *syncSidecarsJob) applyPlan(
	ctx context.Context, runtime container_runtime.ContainerRuntime, hostId string,
	plan sidecarSyncPlan, variables map[string]string,
) error {
	p := j.payload

	var err error

	for _, entry := range plan.create {
		if entry.Vcn != nil {
			if j.connect == nil {
				return rerrors.New("VCN sidecar provisioning unavailable")
			}

			env, envErr := sidecarEnv(entry, variables)
			if envErr != nil {
				return rerrors.Wrap(envErr)
			}

			key := ""
			if p.VcnSidecarName == entry.Name {
				key = p.VcnAuthKey
			}

			err = j.connect.provisionSidecar(ctx, p.ServiceName, hostId, entry, env, key)
		} else {
			err = createPlainSidecar(ctx, runtime, p.ServiceName, hostId, entry, variables)
		}

		if err != nil {
			return rerrors.Wrapf(err, "error creating sidecar %q", entry.Name)
		}
	}

	for _, entry := range plan.recreate {
		err = recreateDescriptorSidecar(ctx, runtime, p.ServiceName, hostId, entry, variables)
		if err != nil {
			return rerrors.Wrapf(err, "error recreating sidecar %q", entry.Name)
		}
	}

	for _, entry := range plan.remove {
		owned, exists, inspectErr := runtime.Inspect(ctx, entry.name)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		if !exists || owned.ID != entry.info.ID {
			return rerrors.New("cannot remove sidecar outside service environment")
		}

		err = runtime.Remove(ctx, entry.name)
		if err != nil {
			return rerrors.Wrapf(err, "error removing sidecar %q", entry.name)
		}
	}

	return nil
}

func inspectSidecarGroup(
	ctx context.Context, runtime container_runtime.ContainerRuntime, app container.InspectResponse,
) (string, string, []sidecarState, error) {
	containers, err := runtime.ListAllContainers(ctx, listAllContainersLimitNone)
	if err != nil {
		return "", "", nil, rerrors.Wrap(err, "error listing sidecars")
	}

	owners := network_owner.OwnerIds(containers)
	hostId := app.ID

	if id, ok := owners[app.ID]; ok {
		hostId = id
	}

	var (
		hostName string
		result   []sidecarState
	)

	for _, summary := range containers {
		if summary.ID != hostId && owners[summary.ID] != hostId {
			continue
		}

		if len(summary.Names) == 0 {
			return "", "", nil, rerrors.New("network group container has no name")
		}

		name := strings.TrimPrefix(summary.Names[0], "/")
		if summary.ID == hostId {
			hostName = name
		}

		if summary.ID == app.ID {
			continue
		}

		info, found, inspectErr := runtime.InspectAny(ctx, summary.ID)
		if inspectErr != nil {
			return "", "", nil, rerrors.Wrap(inspectErr)
		}

		if !found || info.Config == nil {
			return "", "", nil, rerrors.New("network group container disappeared")
		}

		env := make(map[string]string)

		for _, pair := range info.Config.Env {
			key, value, ok := strings.Cut(pair, "=")
			if ok {
				env[key] = value
			}
		}

		result = append(result, sidecarState{name: name, image: info.Config.Image, env: env, info: info})
	}

	if hostName == "" {
		return "", "", nil, rerrors.New("network namespace host not found")
	}

	sort.Slice(result, func(i, k int) bool { return result[i].name < result[k].name })

	return hostName, hostId, result, nil
}

func sidecarEnv(entry verv.Sidecar, variables map[string]string) ([]string, error) {
	values, _, err := planEnvSync(entry.Env, nil, variables)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, fmt.Sprintf("%s=%s", key, values[key]))
	}

	return result, nil
}

func createPlainSidecar(
	ctx context.Context, runtime container_runtime.ContainerRuntime, serviceName, hostId string,
	entry verv.Sidecar, variables map[string]string,
) error {
	env, err := sidecarEnv(entry, variables)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = runtime.PullImage(ctx, entry.Image)
	if err != nil {
		return rerrors.Wrap(err, "error pulling sidecar image")
	}

	config := &container.Config{Image: entry.Image, Env: env, Labels: sidecarLabels(serviceName)}
	hostConfig := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + hostId)}
	req := container_runtime.ContainerCreateRequest{
		ContainerName: entry.Name,
		Config:        &container_runtime.ContainerConfig{Config: config},
		HostConfig:    &container_runtime.HostConfig{HostConfig: hostConfig},
	}

	created, err := runtime.ContainerCreate(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = runtime.Start(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func recreateDescriptorSidecar(
	ctx context.Context, runtime container_runtime.ContainerRuntime, serviceName, hostId string,
	entry verv.Sidecar, variables map[string]string,
) error {
	current, found, err := runtime.Inspect(ctx, entry.Name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found || current.Config == nil || current.HostConfig == nil {
		return rerrors.New("sidecar is unavailable in service environment")
	}

	_, err = runtime.PullImage(ctx, entry.Image)
	if err != nil {
		return rerrors.Wrap(err, "error pulling sidecar image")
	}

	env := current.Config.Env
	if entry.Env != nil {
		env, err = sidecarEnv(entry, variables)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if entry.Vcn != nil {
			for _, pair := range current.Config.Env {
				if strings.HasPrefix(pair, "TS_AUTHKEY=") {
					env = append(env, pair)
				}
			}
		}
	}

	env = applySidecarVcnEnv(entry, env)

	helper := &recreateSidecarsJob{}
	backup := entry.Name + sidecarBackupSuffix

	_, exists, err := runtime.Inspect(ctx, backup)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if exists {
		return rerrors.New("sidecar backup already exists")
	}

	err = helper.moveAside(ctx, runtime, entry.Name, backup)
	if err != nil {
		return rerrors.Wrap(err)
	}

	req := sidecarCreateRequest(entry.Name, serviceName, container.NetworkMode("container:"+hostId), current)

	req.Config.Image = entry.Image
	req.Config.Env = env

	created, err := runtime.ContainerCreate(ctx, req)
	if err == nil {
		err = runtime.Start(ctx, created.ID)
	}

	if err != nil {
		isOurs := func(labels map[string]string) bool { return isRegisteredSidecar(labels, serviceName) }

		_, restoreErr := helper.restoreAside(ctx, runtime, entry.Name, isOurs)
		if restoreErr == nil {
			restoreErr = runtime.Start(ctx, entry.Name)
		}

		return rerrors.Wrap(rerrors.Join(err, restoreErr), "error creating replacement")
	}

	err = runtime.Remove(ctx, backup)
	if err != nil {
		return rerrors.Wrap(err, "error removing sidecar backup")
	}

	return nil
}

func applySidecarVcnEnv(entry verv.Sidecar, env []string) []string {
	if entry.Vcn != nil {
		var hasHostname, hasLoginServer bool

		for i, pair := range env {
			if entry.Vcn.Hostname != "" && strings.HasPrefix(pair, "TS_HOSTNAME=") {
				env[i] = "TS_HOSTNAME=" + entry.Vcn.Hostname
				hasHostname = true
			}

			if entry.Vcn.LoginServer != "" && strings.HasPrefix(pair, "TS_EXTRA_ARGS=") {
				env[i] = "TS_EXTRA_ARGS=--login-server=" + entry.Vcn.LoginServer
				hasLoginServer = true
			}
		}

		if entry.Vcn.Hostname != "" && !hasHostname {
			env = append(env, "TS_HOSTNAME="+entry.Vcn.Hostname)
		}

		if entry.Vcn.LoginServer != "" && !hasLoginServer {
			env = append(env, "TS_EXTRA_ARGS=--login-server="+entry.Vcn.LoginServer)
		}
	}

	return env
}

func resolveSidecarImageEnv(
	ctx context.Context, runtime container_runtime.ContainerRuntime, desired []verv.Sidecar, actual []sidecarState,
) error {
	byName := make(map[string]verv.Sidecar, len(desired))
	for _, entry := range desired {
		byName[entry.Name] = entry
	}

	for i := range actual {
		entry, exists := byName[actual[i].name]
		if !exists || entry.Env == nil || entry.Image != actual[i].image {
			continue
		}

		image, err := runtime.PullImage(ctx, entry.Image)
		if err != nil {
			return rerrors.Wrap(err, "error inspecting sidecar image")
		}

		if image.Config == nil {
			continue
		}

		actual[i].imageEnv = make(map[string]string)

		for _, pair := range image.Config.Env {
			key, value, ok := strings.Cut(pair, "=")
			if ok {
				actual[i].imageEnv[key] = value
			}
		}
	}

	return nil
}

func restoreInterruptedSidecars(ctx context.Context, runtime container_runtime.ContainerRuntime,
	serviceName, host string, desired []verv.Sidecar) error {
	helper := &recreateSidecarsJob{}

	for _, entry := range desired {
		if entry.Name == host {
			continue
		}

		_, exists, err := runtime.Inspect(ctx, entry.Name+sidecarBackupSuffix)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if !exists {
			continue
		}

		isOurs := func(labels map[string]string) bool { return isRegisteredSidecar(labels, serviceName) }

		restored, err := helper.restoreAside(ctx, runtime, entry.Name, isOurs)
		if err != nil {
			return rerrors.Wrap(err, "error restoring interrupted sidecar")
		}

		if !restored {
			return rerrors.New("sidecar backup conflicts with another container")
		}

		err = runtime.Start(ctx, entry.Name)
		if err != nil {
			return rerrors.Wrap(err, "error starting restored sidecar")
		}
	}

	return nil
}
