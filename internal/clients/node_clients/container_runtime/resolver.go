package container_runtime

import (
	"context"
	"io"
	"net/http"

	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/runtime_policy"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	// nestedDaemonPlaceholderHost is the host of the nested daemon's URL; the
	// exec tunnel dialer ignores it.
	nestedDaemonPlaceholderHost = "dind"
)

// EnvironmentsProvider yields the currently-live environments storage.
//
// It's the *container* rather than a snapshot on purpose: single-node Velez
// starts on local_storage and swaps to postgres once cluster mode is enabled
// (cluster_clients.ClusterStateManagerContainer.Set), and a resolver
// constructed at boot must observe that swap.
// cluster_clients.ClusterStateManagerContainer satisfies this.
type EnvironmentsProvider interface {
	Environments() storage.EnvironmentsStorage
}

// SettingsProvider yields the node-wide settings. Nil means disabled.
type SettingsProvider = runtime_policy.SettingsProvider

// SettingsStorageProvider yields the currently-live settings storage, for the
// same swap-awareness reason as EnvironmentsProvider.
type SettingsStorageProvider interface {
	Settings() storage.SettingsStorage
}

type liveSettingsProvider struct {
	provider SettingsStorageProvider
}

// NewSettingsProvider adapts a storage container to a SettingsProvider that
// re-resolves the live settings storage on every call.
func NewSettingsProvider(provider SettingsStorageProvider) SettingsProvider {
	return &liveSettingsProvider{provider: provider}
}

func (l *liveSettingsProvider) GetSettings(ctx context.Context) (domain.Settings, error) {
	settings, err := l.provider.Settings().GetSettings(ctx)
	if err != nil {
		return domain.Settings{}, rerrors.Wrap(err, "error getting settings")
	}

	return settings.SysboxSettings(), nil
}

// ResolverOption customizes NewResolver.
type ResolverOption func(*resolver)

func WithSettings(provider SettingsProvider) ResolverOption {
	return func(r *resolver) {
		r.settings = provider
	}
}

// WithAddressing sets how containers on the node's own daemon are dialed.
func WithAddressing(addressing Addressing) ResolverOption {
	return func(r *resolver) {
		r.addressing = addressing
	}
}

// resolver serves the node's local Docker daemon using its configured suffix.
type resolver struct {
	cli         client.APIClient
	bakedLabels []string
	suffix      string
	settings    SettingsProvider
	addressing  Addressing
}

func WithDefaultSuffix(suffix string) ResolverOption {
	return func(r *resolver) { r.suffix = suffix }
}

func NewResolver(
	cli client.APIClient,
	nodeHost string,
	bakedLabels []string,
	_ EnvironmentsProvider,
	opts ...ResolverOption,
) RuntimeResolver {
	r := &resolver{cli: cli, bakedLabels: bakedLabels, addressing: NewAddressing(nodeHost)}
	for _, opt := range opts {
		opt(r)
	}

	return r
}

func (r *resolver) Runtime(_ context.Context, _ string) (ContainerRuntime, error) {
	runtime := newLabelBasedRuntime(r.cli, r.suffix, r.bakedLabels)

	runtime.settings = r.settings
	runtime.addressing = r.addressing

	return runtime, nil
}

// NestedRuntime builds a client whose every connection is an exec tunnel into
// the container's own Docker daemon, and wraps it in a runtime with no name or
// label scoping - a DinD belongs to one purpose, not to the node's environments.
func (r *resolver) NestedRuntime(
	ctx context.Context, environment, containerName string,
) (ContainerRuntime, io.Closer, error) {
	outerCli, outerRuntime, err := r.outerDaemon(ctx, environment)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	info, isFound, err := outerRuntime.Inspect(ctx, containerName)
	if err != nil {
		return nil, nil, rerrors.Wrap(err, "error inspecting nested daemon container")
	}

	if !isFound {
		return nil, nil, rerrors.Wrap(user_errors.ErrDindNotFound, containerName)
	}

	dial := NewExecTunnelDialer(outerCli, info.ID)

	cli, err := client.NewClientWithOpts(
		client.WithHost("http://"+nestedDaemonPlaceholderHost),
		client.WithDialContext(dial),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, nil, rerrors.Wrap(err, "error building nested docker client")
	}

	transport, isHttpTransport := cli.HTTPClient().Transport.(*http.Transport)
	if isHttpTransport {
		transport.Proxy = nil
	}

	nested := newDirectRuntime(cli, nil)

	nested.addressing = NewAddressing(nestedDaemonPlaceholderHost)

	return nested, cli, nil
}

func (r *resolver) outerDaemon(ctx context.Context, environment string) (client.APIClient, ContainerRuntime, error) {
	runtime, err := r.Runtime(ctx, environment)
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	return r.cli, runtime, nil
}
