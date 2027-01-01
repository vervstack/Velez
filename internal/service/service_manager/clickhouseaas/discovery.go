package clickhouseaas

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

type nodeRef struct {
	serviceName string
	environment string
	summary     container.Summary
	runtime     container_runtime.ContainerRuntime
	user        string
}

func (s *Service) discoverNodes(ctx context.Context) ([]nodeRef, error) {
	list, err := s.vervServices.List(ctx, domain.ListServicesReq{
		IncludeInternal: true,
		Paging:          domain.Paging{Limit: maxServices},
	})
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing services for clickhouse discovery")
	}

	envSet := map[string]bool{environments.DefaultEnvironmentName: true}

	for _, svc := range list.Services {
		if svc.Env != "" && (strings.HasPrefix(svc.Name, labels.ClickhouseNamePrefix) ||
			slices.Contains(svc.Labels, domain.LabelServiceClickhouse)) {
			envSet[svc.Env] = true
		}
	}

	envNames := make([]string, 0, len(envSet))
	for name := range envSet {
		envNames = append(envNames, name)
	}

	sort.Strings(envNames)

	byService := make(map[string]nodeRef)

	for _, envName := range envNames {
		rt, rtErr := s.runtimes.Runtime(ctx, envName)
		if rtErr != nil {
			continue
		}

		listReq := &velez_api.ListSmerds_Request{Environment: envName}

		containers, listErr := rt.ListContainers(ctx, listReq)
		if listErr != nil {
			continue
		}

		for _, summary := range containers {
			ref, ok := s.refFromSummary(ctx, rt, envName, summary)
			if !ok {
				continue
			}

			existing, exists := byService[ref.serviceName]
			if !exists || (existing.summary.State != clickhouseRunningState && ref.summary.State == clickhouseRunningState) {
				byService[ref.serviceName] = ref
			}
		}
	}

	out := make([]nodeRef, 0, len(byService))
	for _, ref := range byService {
		out = append(out, ref)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].serviceName < out[j].serviceName })

	return out, nil
}

func (s *Service) refFromSummary(
	ctx context.Context, rt container_runtime.ContainerRuntime, envName string, summary container.Summary,
) (nodeRef, bool) {
	lbl := summary.Labels
	serviceName := lbl[labels.VervServiceLabel]

	if serviceName == "" || !strings.HasPrefix(serviceName, labels.ClickhouseNamePrefix) {
		return nodeRef{}, false
	}

	if lbl[labels.ClickhouseInstanceLabel] != serviceName || !domain.IsClickhouseContainer(lbl, serviceName) {
		return nodeRef{}, false
	}

	user := s.adminUserOfContainer(ctx, rt, summary)

	return nodeRef{
		serviceName: serviceName,
		environment: envName,
		summary:     summary,
		runtime:     rt,
		user:        user,
	}, true
}

func (s *Service) adminUserOfContainer(
	ctx context.Context, rt container_runtime.ContainerRuntime, summary container.Summary,
) string {
	info, found, err := rt.Inspect(ctx, summary.ID)
	if err == nil && found && info.Config != nil {
		envMap := parser.ToDockerEnv(info.Config.Env)
		user := strings.TrimSpace(envMap[domain.ClickhouseEnvUser])

		if user != "" {
			return user
		}
	}

	return domain.ClickhouseAdminUserDefault
}

func (s *Service) servicesByName(ctx context.Context) (map[string]domain.ServiceBaseInfo, error) {
	list, err := s.vervServices.List(ctx, domain.ListServicesReq{
		IncludeInternal: true,
		Paging:          domain.Paging{Limit: maxServices},
	})
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing services")
	}

	out := make(map[string]domain.ServiceBaseInfo, len(list.Services))
	for _, svc := range list.Services {
		out[svc.Name] = svc
	}

	return out, nil
}

func (s *Service) describeInstance(ref nodeRef, svc domain.ServiceBaseInfo) *velez_api.ClickhouseInstance {
	bare := strings.TrimPrefix(ref.serviceName, labels.ClickhouseNamePrefix)
	displayName := ref.summary.Labels[labels.DisplayNameLabel]

	if displayName == "" {
		displayName = bare
	}

	environment := svc.Env
	if environment == "" {
		environment = ref.environment
	}

	status := svc.Status
	if status == "" {
		status = ref.summary.State
	}

	inst := &velez_api.ClickhouseInstance{
		Name:          ref.serviceName,
		Port:          domain.ClickhouseHTTPPort,
		AdminUsername: ref.user,
		Environment:   environment,
		Status:        status,
		DisplayName:   displayName,
		Group:         domain.ClickhouseGroupFromLabels(ref.summary.Labels),
		Shard:         domain.ClickhouseShardFromLabels(ref.summary.Labels),
		Replica:       replicaLabelOf(ref.summary.Labels, ref.serviceName),
	}

	if publicPort, ok := publicHostPortOf(ref.summary, domain.ClickhouseHTTPPort); ok {
		inst.ExposedPort = &publicPort
	}

	if ref.summary.Created > 0 {
		inst.CreatedAt = timestamppb.New(time.Unix(ref.summary.Created, 0))
	} else if svc.LastDeployedAt != nil {
		inst.CreatedAt = timestamppb.New(*svc.LastDeployedAt)
	}

	return inst
}

func (s *Service) findNode(ctx context.Context, name string) (nodeRef, error) {
	_, serviceName, err := domain.NormalizeClickhouseName(name)
	if err != nil {
		return nodeRef{}, rerrors.Wrap(err)
	}

	refs, err := s.discoverNodes(ctx)
	if err != nil {
		return nodeRef{}, rerrors.Wrap(err)
	}

	for _, ref := range refs {
		if ref.serviceName == serviceName {
			return ref, nil
		}
	}

	return nodeRef{}, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound)
}

func publicHostPortOf(summary container.Summary, privatePort uint32) (uint32, bool) {
	for _, port := range summary.Ports {
		if port.PrivatePort == uint16(privatePort) && port.PublicPort != 0 && port.Type == "tcp" {
			return uint32(port.PublicPort), true
		}
	}

	return 0, false
}

func replicaLabelOf(lbl map[string]string, serviceName string) string {
	replica := lbl[labels.ClickhouseReplicaLabel]
	if replica != "" {
		return replica
	}

	return serviceName
}
