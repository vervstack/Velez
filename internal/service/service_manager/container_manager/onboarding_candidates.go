package container_manager

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	onboardingDaemonTimeout = 10 * time.Second
	webServerServiceType    = "webserver"
)

// OnboardingCandidate carries daemon identity through the task checkpoint.
type OnboardingCandidate struct {
	Daemon    string                         `json:"daemon"`
	Container *velez_api.OnboardingCandidate `json:"container"`
}

type OnboardingScanner struct {
	storage        OnboardingStorage
	runtimes       container_runtime.RuntimeResolver
	nodeDockerHost string
}

type OnboardingStorage interface {
	Environments() storage.EnvironmentsStorage
	ContainerBindings() storage.ContainerBindingsStorage
}

func NewOnboardingScanner(
	dataStorage OnboardingStorage, runtimes container_runtime.RuntimeResolver, nodeDockerHost string,
) *OnboardingScanner {
	return &OnboardingScanner{storage: dataStorage, runtimes: runtimes, nodeDockerHost: nodeDockerHost}
}

func (s *OnboardingScanner) Scan(ctx context.Context, nodeName string) ([]OnboardingCandidate, error) {
	envs, err := s.storage.Environments().ListEnvironments(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing environments for onboarding")
	}

	results := s.scanDaemons(ctx, nodeName, s.groupEnvironments(envs, nodeName))

	err = ctx.Err()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return collectOnboardingCandidates(results)
}

type onboardingDaemonResult struct {
	candidates []OnboardingCandidate
	err        error
}

func (s *OnboardingScanner) scanDaemons(
	ctx context.Context, nodeName string, daemons []onboardingDaemon,
) []onboardingDaemonResult {
	var scans sync.WaitGroup

	results := make([]onboardingDaemonResult, len(daemons))

	for index, daemon := range daemons {
		scans.Add(1)

		go func() {
			defer scans.Done()

			daemonCtx, cancel := context.WithTimeout(ctx, onboardingDaemonTimeout)
			defer cancel()

			results[index].candidates, results[index].err = s.scanDaemon(daemonCtx, nodeName, daemon)
		}()
	}

	scans.Wait()

	return results
}

func collectOnboardingCandidates(results []onboardingDaemonResult) ([]OnboardingCandidate, error) {
	var (
		candidates       []OnboardingCandidate
		scanErr          error
		hasScannedDaemon bool
	)

	seen := make(map[string]bool)

	for _, result := range results {
		if result.err != nil {
			scanErr = rerrors.Join(scanErr, result.err)

			continue
		}

		hasScannedDaemon = true

		for _, candidate := range result.candidates {
			id := candidate.Container.GetContainerId()
			if seen[id] {
				continue
			}

			seen[id] = true

			candidates = append(candidates, candidate)
		}
	}

	if !hasScannedDaemon && scanErr != nil {
		return nil, rerrors.Wrap(scanErr)
	}

	return candidates, nil
}

type onboardingDaemon struct {
	identity     string
	environments []domain.Environment
}

func (s *OnboardingScanner) groupEnvironments(envs []domain.Environment, nodeName string) []onboardingDaemon {
	slices.SortFunc(envs, func(a, b domain.Environment) int {
		return strings.Compare(a.Name, b.Name)
	})

	var daemons []onboardingDaemon

	byHost := make(map[string]int)

	for _, env := range envs {
		host := env.DockerHost
		if host == "" {
			host = s.nodeDockerHost
		}

		index, exists := byHost[host]
		if !exists {
			index = len(daemons)
			byHost[host] = index

			daemon := onboardingDaemon{identity: nodeDaemonIdentity(nodeName, host)}

			daemons = append(daemons, daemon)
		}

		if env.DockerHost != "" {
			daemons[index].identity = daemonIdentity(nodeName, host)
		}

		daemons[index].environments = append(daemons[index].environments, env)
	}

	return daemons
}

func daemonIdentity(nodeName, host string) string {
	endpoint, err := url.Parse(host)
	if err == nil && endpoint.Hostname() != "" {
		hostname := endpoint.Hostname()
		if hostname != "localhost" && !net.ParseIP(hostname).IsLoopback() {
			return host
		}
	}

	return nodeDaemonIdentity(nodeName, host)
}

func nodeDaemonIdentity(nodeName, host string) string {
	return "node:" + nodeName + ":" + host
}

func (s *OnboardingScanner) scanDaemon(
	ctx context.Context, nodeName string, daemon onboardingDaemon,
) ([]OnboardingCandidate, error) {
	runtime, err := s.runtimes.Runtime(ctx, daemon.environments[0].Name)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving onboarding runtime")
	}

	containers, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing onboarding containers")
	}

	boundNames, err := onboardingBindings(ctx, s.storage.ContainerBindings(), daemon.environments)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var out []OnboardingCandidate

	for _, info := range containers {
		name := onboardingContainerName(info)

		serviceType := onboardingServiceType(info, boundNames[name])
		if name == "" || serviceType == "" {
			continue
		}

		candidate := OnboardingCandidate{
			Daemon: daemon.identity,
			Container: &velez_api.OnboardingCandidate{
				ContainerId:   info.ID,
				ContainerName: name,
				Image:         info.Image,
				NodeName:      nodeName,
				Environment:   candidateEnvironment(daemon.environments, info.Labels),
				ServiceType:   serviceType,
			},
		}

		out = append(out, candidate)
	}

	return out, nil
}

func onboardingBindings(
	ctx context.Context, bindings storage.ContainerBindingsStorage, envs []domain.Environment,
) (map[string]bool, error) {
	boundNames := make(map[string]bool)
	if bindings == nil {
		return boundNames, nil
	}

	for _, env := range envs {
		list, err := bindings.ListByNode(ctx, domain.SelfNodeId, env.Name)
		if err != nil {
			return nil, rerrors.Wrap(err, "error listing onboarding bindings")
		}

		for _, binding := range list {
			boundNames[binding.ContainerName] = true
		}
	}

	return boundNames, nil
}

func candidateEnvironment(envs []domain.Environment, containerLabels map[string]string) string {
	if suffix, exists := containerLabels[labels.SuffixLabel]; exists {
		for _, env := range envs {
			if env.Suffix == suffix {
				return env.Name
			}
		}
	}

	for _, env := range envs {
		if env.Name == environments.DefaultEnvironmentName {
			return env.Name
		}
	}

	return envs[0].Name
}

func onboardingContainerName(info container.Summary) string {
	if len(info.Names) == 0 {
		return ""
	}

	return strings.TrimPrefix(info.Names[0], "/")
}

func onboardingServiceType(info container.Summary, isBound bool) string {
	_, isLinked := info.Labels[labels.VervServiceLabel]
	if info.State != container.StateRunning || info.Labels[labels.CreatedWithVelezLabel] == labelTrue ||
		isLinked || isBound {
		return ""
	}

	serviceType := registerPatternDescriptors[suggestedPattern(info.Image)]
	if serviceType != "" {
		return serviceType
	}

	if IsWebServerImage(info.Image) && HasWebServerConfigMount(info.Mounts) {
		return webServerServiceType
	}

	return ""
}

func IsWebServerImage(image string) bool {
	repository := imageRepositoryName(strings.TrimSpace(image))

	return strings.Contains(repository, "nginx") || strings.Contains(repository, "angie")
}

func HasWebServerConfigMount(mounts []container.MountPoint) bool {
	for _, point := range mounts {
		isConfigMount := point.Type == mount.TypeBind || point.Type == mount.TypeVolume
		if point.Destination == domain.WebServerConfigDir && isConfigMount {
			return true
		}
	}

	return false
}
