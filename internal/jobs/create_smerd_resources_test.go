package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"
	protobuf "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage/resource_boxes"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_CreateSmerd_ResourceLimits(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		resources   verv.Sizing
		wantNanoCpu int64
		wantMemory  int64
	}{
		{
			name:        "medium_box",
			wantNanoCpu: 1_000_000_000,
			wantMemory:  1_073_741_824,
		},
		{
			name:        "exact_overrides_box",
			resources:   verv.Sizing{Cpu: 0.75, RamMb: 384},
			wantNanoCpu: 750_000_000,
			wantMemory:  402_653_184,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			realDocker := test_helper.NewRealDocker(t)
			cli := realDocker.Client()
			test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

			name := test_helper.UniqueName(t, "sizing")
			resolver := vervonomicon.NewBoxResolver(resource_boxes.NewStatic())
			descriptor := newResourceLimitDescriptor(name, tc.resources)
			request, err := resolver.ResolveRequest(ctx, descriptor, "", "")
			require.NoError(t, err)

			hardware := request.GetHardware()
			require.NotNil(t, hardware)

			originalHardware := protobuf.Clone(hardware)
			payload := &velez_api.CreateSmerdTaskPayload{Request: request}
			job := &createContainerJob{
				nodeClients: dockerOnlyNodeClients{docker: realDocker},
				req:         payload,
				ctx:         payload,
				runtimes:    container_runtime.NewResolver(cli, realDocker.Host(), nil, nil),
			}

			t.Cleanup(func() {
				test_helper.RemoveContainer(t, cli, payload.GetContainerId())
			})

			err = job.Do(ctx)
			require.NoError(t, err)

			info, err := cli.ContainerInspect(ctx, payload.GetContainerId())
			require.NoError(t, err)
			require.NotNil(t, info.HostConfig)
			require.Equal(t, tc.wantNanoCpu, info.HostConfig.NanoCPUs)
			require.Equal(t, tc.wantMemory, info.HostConfig.Memory)
			require.Same(t, hardware, request.GetHardware())
			require.True(t, protobuf.Equal(originalHardware, hardware), "create changed the request hardware")
		})
	}
}

func newResourceLimitDescriptor(name string, resources verv.Sizing) verv.Descriptor {
	return verv.Descriptor{
		Index: verv.Index{Service: verv.Service{Name: name}},
		Deployment: verv.Deployment{
			App: verv.App{
				Image:     test_helper.HelloWorldAppImage,
				Box:       "medium",
				Resources: resources,
			},
		},
	}
}
