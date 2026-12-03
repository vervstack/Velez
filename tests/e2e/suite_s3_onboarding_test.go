//go:build e2e_full

package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/garage"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	clusterenv "go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	rawGarageImage     = "dxflrs/garage:v2.4.0"
	rawGarageToken     = "dGVzdC1hZG1pbi10b2tlbi1mb3ItcmF3LWdhcmFnZQ=="
	rawGarageRpcSecret = "fa74ab042760de4dfde9edc083954c4f8322d25ae704bbdaca842d57c87127bc"
	rawGarageBucket    = "raw-garage-bucket"
	rawGarageKey       = "raw-garage-key"

	rawGarageConfig = `metadata_dir = "/var/lib/garage/meta"
data_dir = "/var/lib/garage/data"
db_engine = "sqlite"
replication_factor = 1
rpc_bind_addr = "[::]:3901"
rpc_public_addr = "%s:3901"

[s3_api]
s3_region = "garage"
api_bind_addr = "[::]:3900"

[admin]
api_bind_addr = "[::]:3903"
%s
`
)

type rawGarage struct {
	id    string
	name  string
	admin *garage.Client
}

func (s *S3InstanceSuite) Test_S3Instance_OnboardRawGarage() {
	t := s.T()
	t.Parallel()

	const instance = "e2e-raw-garage"

	env := s.garageOnboardingEnvironment(t)
	raw := startRawGarage(t, env, s.planeName(instance), true)
	ctx := t.Context()

	bucket, err := raw.admin.CreateBucket(ctx, rawGarageBucket)
	require.NoError(t, err)

	key, err := raw.admin.CreateKey(ctx, rawGarageKey)
	require.NoError(t, err)
	require.NotNil(t, key.SecretAccessKey)

	grants := garage.BucketKeyPerm{Read: true, Write: true, Owner: true}

	_, err = raw.admin.AllowBucketKey(ctx, bucket.Id, key.AccessKeyId, grants)
	require.NoError(t, err)

	endpoint := "http://" + net.JoinHostPort(raw.name, strconv.Itoa(domain.S3ApiContainerPort))
	rawS3 := newS3Client(t, env, endpoint, key.AccessKeyId, *key.SecretAccessKey)

	putS3Object(t, rawS3, rawGarageBucket)

	candidate := requireOnboardingCandidate(t, listOnboardingCandidates(t, env), raw.id)
	require.Equal(t, "s3", candidate.GetServiceType())

	registerReq := garageRegisterRequest(raw.id, candidate.GetEnvironment(), instance, "")
	requireGarageRegistered(t, env, registerReq)

	managed := findS3Instance(t, env, instance)
	require.NotNil(t, managed)

	assertAdoptedGarageIdentity(t, env, raw, instance, s.plane.Mode == ModeCluster)

	managedBucket := findS3Bucket(t, env, instance, rawGarageBucket)
	require.NotNil(t, managedBucket)

	keyCreds := getS3KeyCredentials(t, env, instance, key.AccessKeyId)
	require.Equal(t, *key.SecretAccessKey, keyCreds.GetSecretAccessKey())

	managedS3 := newS3Client(t, env, keyCreds.GetInternalS3Endpoint(), key.AccessKeyId, *key.SecretAccessKey)
	require.Equal(t, s3ObjectBody, getS3Object(t, managedS3, rawGarageBucket))
	putS3Object(t, managedS3, rawGarageBucket)

	dropS3Instance(t, env, instance)
	require.Nil(t, findS3Instance(t, env, instance))

	detached, err := env.DockerClient().ContainerInspect(ctx, raw.name)
	require.NoError(t, err)
	require.True(t, detached.State.Running)
	require.Equal(t, container.RestartPolicyAlways, detached.HostConfig.RestartPolicy.Name)
	require.Equal(t, managed.GetS3Port(), boundGaragePort(t, detached, "3900/tcp"))
	require.NotContains(t, detached.Config.Labels, labels.S3InstanceLabel)
	require.NotContains(t, detached.Config.Labels, labels.VervServiceLabel)
	require.Equal(t, s3ObjectBody, getS3Object(t, rawS3, rawGarageBucket))

	candidate = requireOnboardingCandidate(t, listOnboardingCandidates(t, env), detached.ID)
	require.Equal(t, "s3", candidate.GetServiceType())

	registerReq = garageRegisterRequest(detached.ID, candidate.GetEnvironment(), instance, "")
	requireGarageRegistered(t, env, registerReq)
	require.NotNil(t, findS3Instance(t, env, instance))
	require.Equal(t, s3ObjectBody, getS3Object(t, rawS3, rawGarageBucket))

	dropS3Instance(t, env, instance)
}

func (s *S3InstanceSuite) Test_S3Instance_OnboardingErrors() {
	t := s.T()
	t.Parallel()

	const instance = "e2e-raw-garage-errors"

	env := s.garageOnboardingEnvironment(t)
	raw := startRawGarage(t, env, s.planeName(instance), false)

	candidate := requireOnboardingCandidate(t, listOnboardingCandidates(t, env), raw.id)
	environment := candidate.GetEnvironment()

	req := garageRegisterRequest(raw.id, environment, instance, "")
	requireGarageRegisterError(t, env, req, "Garage admin token is required")

	req = garageRegisterRequest(raw.id, environment, instance, "invalid-token")
	requireGarageRegisterError(t, env, req, "Garage rejected the admin token")

	info, err := env.DockerClient().ContainerInspect(t.Context(), raw.id)
	require.NoError(t, err)
	require.True(t, info.State.Running)
	require.NotContains(t, info.Config.Labels, labels.S3InstanceLabel)
	require.Nil(t, findS3Instance(t, env, instance))

	req = garageRegisterRequest(raw.id, environment, instance, rawGarageToken)
	requireGarageRegistered(t, env, req)

	creds := getS3InstanceCredentials(t, env, instance)
	require.Equal(t, rawGarageToken, creds.GetAdminToken())

	dropS3Instance(t, env, instance)

	stopOpts := container.StopOptions{}

	err = env.DockerClient().ContainerStop(t.Context(), raw.name, stopOpts)
	require.NoError(t, err)

	info, err = env.DockerClient().ContainerInspect(t.Context(), raw.name)
	require.NoError(t, err)

	req = garageRegisterRequest(info.ID, environment, instance, rawGarageToken)
	requireGarageRegisterError(t, env, req, "This container is no longer eligible for onboarding")
}

func (s *S3InstanceSuite) garageOnboardingEnvironment(t *testing.T) *TestEnvironment {
	t.Helper()

	if s.plane.Mode == ModeCluster {
		env, _ := enableStatefullPgUnderDind(t, s.plane, "garage-onboarding")

		return env
	}

	return s.plane.NewEnvironment(t)
}

func garageRegisterRequest(id, environment, name, token string) *velez_api.RegisterContainer_Request {
	pattern := &velez_api.RegisterContainer_Request_S3Pattern{InstanceName: name, AdminToken: token}
	variant := &velez_api.RegisterContainer_Request_S3{S3: pattern}

	return &velez_api.RegisterContainer_Request{ContainerId: id, Environment: environment, Pattern: variant}
}

func requireGarageRegistered(t *testing.T, env *TestEnvironment, req *velez_api.RegisterContainer_Request) {
	t.Helper()

	resp := registerContainer(t, env, req)
	task := awaitRegisterTask(t, env, resp)
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), "%s", task.GetError())
}

func requireGarageRegisterError(
	t *testing.T, env *TestEnvironment, req *velez_api.RegisterContainer_Request, wantError string,
) {
	t.Helper()

	resp := registerContainer(t, env, req)
	task := awaitRegisterTask(t, env, resp)
	require.Equal(t, velez_api.TaskStatus_FAILED, task.GetStatus())

	message, _, _ := strings.Cut(task.GetError(), ":")
	require.Equal(t, wantError, message)
}

func assertAdoptedGarageIdentity(t *testing.T, env *TestEnvironment, raw rawGarage, name string, isCluster bool) {
	t.Helper()

	info, err := env.DockerClient().ContainerInspect(t.Context(), raw.name)
	require.NoError(t, err)
	require.True(t, info.State.Running)

	if isCluster {
		require.Equal(t, raw.id, info.ID)
		require.NotContains(t, info.Config.Labels, labels.S3InstanceLabel)

		return
	}

	require.NotEqual(t, raw.id, info.ID)
	require.Equal(t, raw.id, info.Config.Labels[labels.OnboardedFromLabel])
	require.Equal(t, name, info.Config.Labels[labels.S3InstanceLabel])
}

func startRawGarage(t *testing.T, env *TestEnvironment, name string, hasTokenEnv bool) rawGarage {
	t.Helper()

	cli := env.DockerClient()
	ensureImagePresent(t, cli, rawGarageImage)

	meta, data := name+"-meta", name+"-data"
	s3Port, adminPort := nat.Port("3900/tcp"), nat.Port("3903/tcp")

	cfg := &container.Config{
		Image:        rawGarageImage,
		Env:          []string{"GARAGE_RPC_SECRET=" + rawGarageRpcSecret},
		Labels:       map[string]string{testCaseNameLabel: t.Name()},
		ExposedPorts: nat.PortSet{s3Port: {}, adminPort: {}},
	}

	var tokenLine string

	if hasTokenEnv {
		cfg.Env = append(cfg.Env, "GARAGE_ADMIN_TOKEN="+rawGarageToken)
	} else {
		tokenLine = fmt.Sprintf("admin_token = %q", rawGarageToken)
	}

	hostCfg := &container.HostConfig{
		NetworkMode:   container.NetworkMode(clusterenv.VervNetwork),
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyAlways},
		Binds:         []string{meta + ":" + domain.S3MetaPath, data + ":" + domain.S3DataPath},
		PortBindings:  nat.PortMap{s3Port: {{HostIP: pgRegAllInterfaces}}, adminPort: {{HostIP: pgRegAllInterfaces}}},
	}

	ctx := t.Context()
	created, err := cli.ContainerCreate(ctx, cfg, hostCfg, nil, nil, name)
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		info, inspectErr := cli.ContainerInspect(cleanupCtx, name)

		_ = cli.ContainerRemove(cleanupCtx, name, container.RemoveOptions{Force: true})
		_ = cli.ContainerRemove(cleanupCtx, created.ID, container.RemoveOptions{Force: true})

		if inspectErr == nil {
			snapshot := info.Config.Labels[container_runtime.OnboardingSnapshotLabel]
			if snapshot != "" {
				_, _ = cli.ImageRemove(cleanupCtx, snapshot, image.RemoveOptions{})
			}

			if strings.HasPrefix(info.Config.Image, "velez-onboarding/garage:") {
				_, _ = cli.ImageRemove(cleanupCtx, info.Config.Image, image.RemoveOptions{})
			}
		}

		_ = cli.VolumeRemove(cleanupCtx, meta, true)
		_ = cli.VolumeRemove(cleanupCtx, data, true)
	})

	var archive bytes.Buffer

	writer := tar.NewWriter(&archive)
	content := fmt.Sprintf(rawGarageConfig, name, tokenLine)

	addTarFile(t, writer, strings.TrimPrefix(domain.S3ConfigPath, "/"), []byte(content))
	require.NoError(t, writer.Close())

	copyOpts := container.CopyToContainerOptions{}

	err = cli.CopyToContainer(ctx, created.ID, "/", &archive, copyOpts)
	require.NoError(t, err)

	startOpts := container.StartOptions{}

	err = cli.ContainerStart(ctx, created.ID, startOpts)
	require.NoError(t, err)

	adminUrl := "http://" + net.JoinHostPort(name, strconv.Itoa(domain.S3AdminContainerPort))
	admin := garage.NewWithTransport(adminUrl, rawGarageToken, env.DindTransport())

	applyRawGarageLayout(t, admin)

	require.Eventually(t, func() bool {
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		return admin.Health(probe) == nil
	}, s3HttpTimeout, time.Second)

	return rawGarage{id: created.ID, name: name, admin: admin}
}

func applyRawGarageLayout(t *testing.T, admin *garage.Client) {
	t.Helper()

	ctx := t.Context()
	var nodeId string

	require.Eventually(t, func() bool {
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		status, err := admin.GetClusterStatus(probe)
		if err != nil || len(status.Nodes) == 0 {
			return false
		}

		nodeId = status.Nodes[0].Id

		return true
	}, s3HttpTimeout, time.Second)

	layout, err := admin.GetClusterLayout(ctx)
	require.NoError(t, err)

	capacity := int64(1_000_000_000)
	roles := []garage.NodeRoleAssign{{
		Id:       nodeId,
		Zone:     "dc1",
		Capacity: &capacity,
		Tags:     []string{},
	}}

	err = admin.UpdateClusterLayout(ctx, roles)
	require.NoError(t, err)

	err = admin.ApplyClusterLayout(ctx, layout.Version+1)
	require.NoError(t, err)
}

func boundGaragePort(t *testing.T, info container.InspectResponse, port nat.Port) uint32 {
	t.Helper()

	bindings := info.NetworkSettings.Ports[port]
	require.NotEmpty(t, bindings)

	value, err := strconv.ParseUint(bindings[0].HostPort, 10, 32)
	require.NoError(t, err)

	return uint32(value)
}
