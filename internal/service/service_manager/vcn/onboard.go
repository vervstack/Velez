package vcn

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/lib/pq"
	"github.com/sqlc-dev/pqtype"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/cluster_clients/headscale"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/register_preview"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
)

const (
	networkOnboardedLabel = "velez.vcn.onboarded"
	onboardedKeyFile      = "/.velez-api-key"
	uniqueViolation       = "23505"
)

func (s *Service) createOnboarded(
	ctx context.Context, record domain.Network, request service.VcnOnboardSource,
) (domain.Network, error) {
	endpoint, err := normalizeHeadscaleUrl(request.Url)
	if err != nil {
		return domain.Network{}, rerrors.Wrap(err)
	}

	err = s.ensureNetworkNameAvailable(ctx, record.Name)
	if err != nil {
		return domain.Network{}, rerrors.Wrap(err)
	}

	if request.ContainerId == "" {
		return domain.Network{}, rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	runtime, err := s.runtimes.Runtime(ctx, "")
	if err != nil {
		return domain.Network{}, rerrors.Wrap(err)
	}

	scanner := container_manager.NewOnboardingScanner(s.storage, s.runtimes, s.node.Docker().Host())

	info, err := scanner.InspectLocalHeadscale(ctx, runtime, request.ContainerId)
	if err != nil {
		return domain.Network{}, rerrors.Wrap(err)
	}

	record.Source = sourceDeployed
	record.ServiceName = serviceNamePrefix + record.Name
	record.ContainerId = info.ID
	record.Url = endpoint

	overlay := register_preview.RegisteredServiceLabels(record.ServiceName)

	overlay[networkOnboardedLabel] = "true"

	stampNetworkLabels(overlay, record)

	if repo := s.storage.Networks(); repo != nil {
		err = s.bindHeadscale(ctx, repo, &record, info, overlay)
	} else {
		err = s.replaceHeadscale(ctx, runtime, &record, info, overlay)
	}

	if err != nil {
		return domain.Network{}, rerrors.Wrap(err)
	}

	record.Token = ""

	return record, nil
}

func (s *Service) replaceHeadscale(
	ctx context.Context, runtime container_runtime.ContainerRuntime, record *domain.Network,
	info container.InspectResponse, overlay map[string]string,
) error {
	replacer, ok := runtime.(container_runtime.OnboardingContainerReplacer)
	if !ok {
		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	targetLabels := make(map[string]string, len(info.Config.Labels)+len(overlay))
	maps.Copy(targetLabels, info.Config.Labels)
	maps.Copy(targetLabels, overlay)

	initialize := func(containerId string) error {
		record.ContainerId = containerId

		err := s.initializeManagement(ctx, record, true)
		if err == nil {
			err = storeOnboardedKey(ctx, runtime, *record)
		}

		if err != nil {
			s.revokeOnboardingKey(ctx, *record)

			return rerrors.Wrap(err)
		}

		return nil
	}

	err := replacer.ReplaceForOnboarding(ctx, info, targetLabels, initialize)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func storeOnboardedKey(ctx context.Context, runtime container_runtime.ContainerRuntime, record domain.Network) error {
	// Raw containers can have a read-only config mount or a read-only root.
	key := []byte(record.Token)

	err := runtime.CopyToContainer(ctx, record.ContainerId, onboardedKeyFile, key, keyMode)
	if err == nil {
		return nil
	}

	err = runtime.CopyToContainer(ctx, record.ContainerId, apiKeyFile, key, keyMode)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrVcnHeadscaleManagementInit)
	}

	return nil
}

func readManagementKey(
	ctx context.Context, runtime container_runtime.ContainerRuntime, containerId string, isAdopted bool,
) ([]byte, error) {
	if isAdopted {
		key, err := runtime.CopyFromContainer(ctx, containerId, onboardedKeyFile)
		if err == nil {
			return key, nil
		}
	}

	key, err := runtime.CopyFromContainer(ctx, containerId, apiKeyFile)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return key, nil
}

// headscaleOwnership accepts either the network label or the cluster binding for
// the exact container ID recorded at adoption.
func (s *Service) headscaleOwnership(
	ctx context.Context, record domain.Network, info container.InspectResponse,
) (isAdopted bool, err error) {
	if info.ID != record.ContainerId || info.Config == nil {
		return false, rerrors.Wrap(user_errors.ErrVcnNetworkOwnerMismatch)
	}

	if id := info.Config.Labels[networkIdLabel]; id != "" {
		if id != record.Id {
			return false, rerrors.Wrap(user_errors.ErrVcnNetworkOwnerMismatch)
		}

		return info.Config.Labels[networkOnboardedLabel] == "true", nil
	}

	if containersStorage := s.storage.Containers(); containersStorage != nil {
		list, listErr := containersStorage.ListByNode(ctx, domain.SelfNodeId, environments.DefaultEnvironmentName)
		if listErr != nil {
			return false, rerrors.Wrap(listErr)
		}

		name := strings.TrimPrefix(info.Name, "/")

		for _, row := range list {
			if row.Name == name && row.ServiceName.Valid && row.ServiceName.String == record.ServiceName {
				return true, nil
			}
		}
	}

	return false, rerrors.Wrap(user_errors.ErrVcnNetworkOwnerMismatch)
}

func (s *Service) bindHeadscale(
	ctx context.Context, repo storage.NetworksStorage, record *domain.Network,
	info container.InspectResponse, overlay map[string]string,
) error {
	var err error

	record.NodeName, err = repo.CurrentNode(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error resolving Headscale node")
	}

	spec, err := jobs.OnboardingContainerSpec(info, environments.DefaultEnvironmentName, record.ServiceName, overlay)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = s.storage.TxManager().Execute(func(tx *sql.Tx) error {
		serviceQuerier := services_queries.New(tx)
		serviceParams := services_queries.CreateAdoptedServiceParams{
			Name: record.ServiceName, DisplayName: record.Name,
		}

		serviceId, txErr := serviceQuerier.CreateAdoptedService(ctx, serviceParams)
		if txErr != nil {
			return onboardingConflict(txErr, user_errors.ErrVcnNetworkExists)
		}

		deploymentId, txErr := jobs.CreateBoundDeployment(
			ctx, s.storage.Deployments().WithTx(tx), spec, serviceId, domain.SelfNodeId, spec.GetName(),
		)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		nodeId, txErr := s.storage.Nodes().GetOwnNodeId(ctx)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		containersStorage := s.storage.Containers().WithTx(tx)
		runtimeSnapshot := struct {
			Env       []string                             `json:"env"`
			Labels    map[string]string                    `json:"labels"`
			CreatedAt string                               `json:"created_at"`
			Ports     []container.Port                     `json:"ports"`
			Networks  map[string]*network.EndpointSettings `json:"networks"`
			Mounts    []container.MountPoint               `json:"mounts"`
		}{Env: info.Config.Env, Labels: info.Config.Labels, CreatedAt: info.Created, Mounts: info.Mounts}

		if info.NetworkSettings != nil {
			runtimeSnapshot.Networks = info.NetworkSettings.Networks
		}

		runtimeData, txErr := json.Marshal(runtimeSnapshot)
		if txErr != nil {
			return rerrors.Wrap(txErr, "error marshaling onboarded container runtime data")
		}

		containerParams := containers_queries.InsertObservedContainerParams{
			Runtime: pqtype.NullRawMessage{RawMessage: runtimeData, Valid: true},
			NodeID:  nodeId, DockerID: info.ID, Name: spec.GetName(), Image: info.Config.Image,
			Status: info.State.Status, Environment: environments.DefaultEnvironmentName,
		}

		txErr = containersStorage.InsertObservedContainer(ctx, containerParams)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		linkParams := containers_queries.SetContainerDeploymentParams{
			NodeID: nodeId, DockerID: info.ID, DeploymentID: sql.NullInt64{Int64: deploymentId, Valid: true},
		}

		txErr = containersStorage.SetContainerDeployment(ctx, linkParams)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		txErr = s.initializeManagement(ctx, record, false)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		_, txErr = persist(ctx, repo.WithTx(tx), *record)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		return nil
	})
	if err != nil {
		s.revokeOnboardingKey(ctx, *record)

		return rerrors.Wrap(err)
	}

	return nil
}

func onboardingConflict(err, conflict error) error {
	var pgErr *pq.Error

	if rerrors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return rerrors.Wrap(conflict)
	}

	return rerrors.Wrap(err)
}

func (s *Service) initializeManagement(ctx context.Context, record *domain.Network, wasRecreated bool) error {
	token, err := s.issueManagementKey(ctx, record.ContainerId, wasRecreated)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrVcnHeadscaleManagementInit)
	}

	record.Token = token

	ctx, cancel := context.WithTimeout(ctx, headscaleProbeTimeout)
	defer cancel()

	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()

	for {
		err = probeHeadscale(ctx, record.Url, record.Token)
		if err == nil {
			return nil
		}

		if !wasRecreated || !rerrors.Is(err, user_errors.ErrVcnHeadscaleUnreachable) {
			return rerrors.Wrap(err)
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(err)
		case <-ticker.C:
		}
	}
}

func (s *Service) issueManagementKey(ctx context.Context, containerId string, wasRecreated bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, headscaleProbeTimeout)
	defer cancel()

	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()

	for {
		key, err := headscale.IssueContainerApiKey(ctx, s.node.Docker(), containerId)
		if err == nil {
			return key, nil
		}

		// The CLI can exit before the replacement has started listening on its
		// Unix socket. Retry completed commands that reported a failure.
		if !wasRecreated || !rerrors.Is(err, user_errors.ErrHeadscaleUnexpectedStatus) {
			return "", rerrors.Wrap(err)
		}

		select {
		case <-ctx.Done():
			return "", rerrors.Wrap(ctx.Err())
		case <-ticker.C:
		}
	}
}

func (s *Service) revokeOnboardingKey(ctx context.Context, record domain.Network) {
	prefix, _, found := strings.Cut(record.Token, ".")
	if !found || prefix == "" {
		return
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()

	err := headscale.DeleteContainerApiKey(cleanupCtx, s.node.Docker(), record.ContainerId, prefix)
	logCleanupError(err, record.Id)
}
