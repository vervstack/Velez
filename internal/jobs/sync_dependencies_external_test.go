package jobs_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/service_manager/verv_services"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/transport/service_api_impl"
	"go.vervstack.ru/Velez/tests/test_helper"
)

type graphNodeClients struct {
	node_clients.NodeClients

	docker node_clients.Docker
}

func (n graphNodeClients) Docker() node_clients.Docker           { return n.docker }
func (n graphNodeClients) PortManager() node_clients.PortManager { return nil }

type graphEnvironmentProvider struct{ envs storage.EnvironmentsStorage }

func (p graphEnvironmentProvider) Environments() storage.EnvironmentsStorage { return p.envs }

type graphAddressBook struct{ service.AddressBook }

func (graphAddressBook) Sync(_ context.Context, _ string) error { return nil }

type graphServices struct {
	service.Services

	graph service.VervServicesService
}

func (s graphServices) VervServices() service.VervServicesService { return s.graph }
func (s graphServices) Provisioning() service.ProvisioningService { return nil }
func (s graphServices) Runners() service.RunnersService           { return nil }

func TestSyncDependenciesGraphRpc(t *testing.T) {
	t.Parallel()

	cli := test_helper.NewRealDockerAPI(t)
	docker := test_helper.NewRealDocker(t)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	provider := graphEnvironmentProvider{envs: environments.NewStatic([]string{environments.DefaultEnvironmentName}, "")}
	runtimes := container_runtime.NewResolver(cli, docker.Host(), nil, provider)
	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "syncdeps")
	create := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: &container.Config{
			Image: test_helper.HelloWorldAppImage, Labels: map[string]string{labels.VervServiceLabel: name},
		}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{}}, ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), create)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name)
		test_helper.RemoveContainer(t, cli, name+"_new")
		test_helper.RemoveContainer(t, cli, name+"_old")
	})

	err = runtime.Start(t.Context(), created.ID)
	require.NoError(t, err)

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(docker, nil, cfg))
	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		"deployment.yaml": []byte("app:\n  image: " + test_helper.HelloWorldAppImage +
			"\ndependencies:\n  - pgaas_artel\n  - haproxy_haproxy_artel\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	clients := graphNodeClients{docker: docker}
	containers := container_manager.New(clients, runtimes, nil, nil, nil, 0)
	upgrade := jobs.NewUpgradeSmerdHandler(clients, containers, nil, runtimes, graphAddressBook{})
	handler := jobs.NewSyncVervonomiconHandler(store, runtimes, upgrade)
	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &jobs.SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req},
	}

	for _, step := range handler.BuildJobs(payload) {
		require.NoError(t, step.Job.Do(t.Context()), step.Name)
	}

	graph := verv_services.New(store, containers, docker, runtimes, nil, nil, nil)
	api := service_api_impl.New(graphServices{graph: graph}, nil, nil)
	response, err := api.GetServiceGraph(context.Background(), &velez_api.GetServiceGraph_Request{ServiceName: name})
	require.NoError(t, err)

	targets := make([]string, 0, len(response.GetDependencies()))
	for _, dependency := range response.GetDependencies() {
		targets = append(targets, dependency.GetServiceName())
	}

	require.ElementsMatch(t, []string{"pgaas_artel", "haproxy_haproxy_artel"}, targets)

	files["deployment.yaml"] = []byte("app:\n  image: " + test_helper.HelloWorldAppImage +
		"\ndependencies:\n  - pgaas_artel\n")
	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	req = &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload = &jobs.SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req},
	}

	for _, step := range handler.BuildJobs(payload) {
		require.NoError(t, step.Job.Do(t.Context()), step.Name)
	}

	response, err = api.GetServiceGraph(t.Context(), &velez_api.GetServiceGraph_Request{ServiceName: name})
	require.NoError(t, err)
	require.Len(t, response.GetDependencies(), 1)
	require.Equal(t, "pgaas_artel", response.GetDependencies()[0].GetServiceName())
}
