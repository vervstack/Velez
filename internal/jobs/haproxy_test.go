package jobs

import (
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	testHaproxyName           = "database"
	testWrongReservationOwner = "other"
)

func TestHaproxyConfigRender(t *testing.T) {
	t.Parallel()

	const (
		master   = "pgaas_primary"
		user     = "primary_user"
		port     = 15432
		expected = `defaults
    mode tcp
    timeout connect 5s
    timeout client 0
    timeout server 0

listen pg
    bind *:15432
    option pgsql-check user primary_user
    server pgaas_primary pgaas_primary:5432 check
`
	)

	config, err := renderHaproxyConfig(port, master, user)
	require.NoError(t, err)
	require.Equal(t, expected, string(config))

	_, err = renderHaproxyConfig(port, "pgaas_primary\nserver other", user)
	require.Error(t, err)

	_, err = renderHaproxyConfig(port, master, "bad user\n")
	require.Error(t, err)

	_, err = renderHaproxyConfig(0, master, user)
	require.Error(t, err)

	_, err = renderHaproxyConfig(domain.HaproxyMaxPort+1, master, user)
	require.Error(t, err)
}

func TestHaproxyDescriptorUsesCustomPortAndVolume(t *testing.T) {
	t.Parallel()

	const port = 15432

	request := &velez_api.CreateHaproxyInstance_Request{Name: testHaproxyName}
	descriptor, err := haproxyDescriptor(request, port)
	require.NoError(t, err)

	app := descriptor.Deployment.App
	require.Equal(t, "haproxy:lts", app.Image)
	require.Len(t, app.Ports, 1)
	require.Equal(t, port, app.Ports[0].Port)
	require.Equal(t, port, app.Ports[0].ExposeTo)
	require.Len(t, app.Volumes, 1)
	require.Equal(t, domain.HaproxyConfigVolumeName(request.GetName()), app.Volumes[0].Name)
}

func TestHaproxyTaskPreservesTargetAndUnpublishedPort(t *testing.T) {
	t.Parallel()

	const (
		master = "pgaas_primary"
		user   = "primary_user"
		port   = domain.HaproxyDefaultPort
	)

	publishPort := false
	request := &velez_api.CreateHaproxyInstance_Request{
		Name:             testHaproxyName,
		MasterPgInstance: master,
		PublishPort:      &publishPort,
		ConnectionTarget: &velez_api.HaproxyConnectionTarget{
			PublicEndpoint: &velez_api.HaproxyConnectionTarget_Endpoint{Host: "db.example.com", Port: 15432},
		},
	}
	payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: request}

	data, err := protojson.Marshal(payload)
	require.NoError(t, err)

	var restored velez_api.CreateHaproxyInstanceTaskPayload

	err = protojson.Unmarshal(data, &restored)
	require.NoError(t, err)

	address, err := haproxyEndpointAddress(restored.GetRequest().GetConnectionTarget())
	require.NoError(t, err)
	require.Equal(t, "db.example.com:15432", address)

	config, err := renderHaproxyConfigForTarget(port, master, user, address)
	require.NoError(t, err)
	require.Contains(t, string(config), "server pgaas_primary db.example.com:15432 check")

	descriptor, err := haproxyDescriptor(restored.GetRequest(), port)
	require.NoError(t, err)
	require.Empty(t, descriptor.Deployment.App.Ports)
}

func TestHaproxySelectMasterSkipsCompletedSteps(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	taskStorage := local_storage.NewTasksStorage()
	jobStorage := local_storage.NewJobsStorage()

	createTask := tasks_queries.CreateTaskParams{EntityID: testHaproxyName, Action: SelectHaproxyMasterAction}
	task, err := taskStorage.CreateTask(ctx, createTask)
	require.NoError(t, err)

	request := &velez_api.SelectHaproxyMaster_Request{Name: testHaproxyName, MasterPgInstance: "pgaas_primary"}
	payload := &velez_api.SelectHaproxyMasterTaskPayload{Request: request}
	handler := NewSelectHaproxyMasterHandler(nil, nil, nil)
	steps := handler.BuildJobs(payload)

	require.Len(t, steps, 5)
	require.Equal(t, stepValidateHaproxyMaster, steps[0].Name)
	require.Equal(t, stepStageHaproxyConfig, steps[1].Name)
	require.Equal(t, stepCheckHaproxyConfig, steps[2].Name)
	require.Equal(t, stepReloadHaproxy, steps[3].Name)
	require.Equal(t, stepAwaitHaproxyStable, steps[4].Name)

	// None of these steps can run without its dependencies. A resumed task must
	// skip them once checkpointed, especially after its reload was signalled.
	for _, step := range steps {
		createJob := jobs_queries.CreateRunningJobParams{TaskID: task.ID, JobName: step.Name}

		_, err = jobStorage.CreateRunningJob(ctx, createJob)
		require.NoError(t, err)

		finishJob := jobs_queries.FinishJobParams{
			TaskID: task.ID, JobName: step.Name, Status: jobs_queries.VelezJobStatusDONE,
		}

		err = jobStorage.FinishJob(ctx, finishJob)
		require.NoError(t, err)

		job := Checkpoint(jobStorage, taskStorage, task.ID, step.Name, payload, step.Job)

		err = job.Do(ctx)
		require.NoError(t, err)
	}
}

func TestHaproxyStabilityCheck(t *testing.T) {
	t.Parallel()

	newInspect := func(state *container.State, restartCount int) container.InspectResponse {
		base := &container.ContainerJSONBase{State: state, RestartCount: restartCount}

		return container.InspectResponse{ContainerJSONBase: base}
	}

	tests := []struct {
		name       string
		info       container.InspectResponse
		wantStable bool
		wantReason string
	}{
		{
			name:       "running cleanly is stable",
			info:       newInspect(&container.State{Running: true}, 0),
			wantStable: true,
		},
		{
			name:       "missing state is a failure",
			info:       container.InspectResponse{},
			wantReason: "container state is unknown",
		},
		{
			name:       "restarting is a failure",
			info:       newInspect(&container.State{Running: true, Restarting: true}, 1),
			wantReason: "container is restarting (restart count 1)",
		},
		{
			name:       "non-zero restart count is a failure even while running",
			info:       newInspect(&container.State{Running: true}, 3),
			wantReason: "container restarted 3 time(s)",
		},
		{
			name:       "exited is a failure with the exit code",
			info:       newInspect(&container.State{Running: false, ExitCode: 1}, 0),
			wantReason: "container exited with code 1",
		},
		{
			name: "exited with a daemon error includes it",
			info: newInspect(
				&container.State{Running: false, ExitCode: 1, Error: "port already in use"}, 0),
			wantReason: "container exited with code 1: port already in use",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			isStable, reason := haproxyStabilityCheck(tt.info)
			require.Equal(t, tt.wantStable, isStable)
			require.Equal(t, tt.wantReason, reason)
		})
	}
}

func TestHaproxyDescriptorUsesSelectedBox(t *testing.T) {
	t.Parallel()

	request := &velez_api.CreateHaproxyInstance_Request{Name: testHaproxyName, Box: goproto.String("medium")}
	descriptor, err := haproxyDescriptor(request, domain.HaproxyDefaultPort)
	require.NoError(t, err)
	require.Equal(t, "medium", descriptor.Deployment.App.Box)
}

func TestHaproxyDirectPublishing(t *testing.T) {
	t.Parallel()

	t.Run("automatic", func(t *testing.T) {
		t.Parallel()

		available := publishingPortsForTest(t, 1)
		pool := ports.NewPortManager(available, nil)
		request := &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, Environment: goproto.String(testDropEnvironment), PublishPort: goproto.Bool(true),
		}
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: request}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.NoError(t, err)
		require.EqualValues(t, available[0], payload.GetExposedPort())
		require.NotEmpty(t, payload.GetPortReservationId())

		reservation := job.reservation()
		wrongEnvironment := reservation

		wrongEnvironment.Environment = testWrongReservationOwner
		require.False(t, pool.TakeReservedPort(wrongEnvironment, payload.GetExposedPort()))

		wrongService := reservation

		wrongService.ServiceName = testWrongReservationOwner
		require.False(t, pool.TakeReservedPort(wrongService, payload.GetExposedPort()))

		wrongDeployment := reservation

		wrongDeployment.DeploymentId = testWrongReservationOwner
		require.False(t, pool.TakeReservedPort(wrongDeployment, payload.GetExposedPort()))

		require.True(t, pool.TakeReservedPort(reservation, payload.GetExposedPort()))
		require.True(t, pool.FinishReservedPort(reservation, payload.GetExposedPort(), false))
	})

	t.Run("explicit", func(t *testing.T) {
		t.Parallel()

		available := publishingPortsForTest(t, 1)
		requested := uint32(available[0]) //nolint:gosec
		pool := ports.NewPortManager(available, nil)
		request := &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, PublishPort: goproto.Bool(true), Port: &requested,
		}
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: request}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.NoError(t, err)
		require.Equal(t, requested, payload.GetExposedPort())
	})

	t.Run("off and legacy keep their listener behavior", func(t *testing.T) {
		t.Parallel()

		for _, request := range []*velez_api.CreateHaproxyInstance_Request{
			{Name: testHaproxyName, PublishPort: goproto.Bool(false)},
			{Name: testHaproxyName},
		} {
			pool := ports.NewPortManager(publishingPortsForTest(t, 1), nil)
			payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: request}
			job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

			err := job.Do(t.Context())
			require.NoError(t, err)
			require.Nil(t, payload.ExposedPort)
			require.Empty(t, payload.GetPortReservationId())

			descriptor, err := haproxyDescriptor(request, domain.HaproxyDefaultPort)
			require.NoError(t, err)

			if request.PublishPort == nil {
				require.Len(t, descriptor.Deployment.App.Ports, 1)
			} else {
				require.Empty(t, descriptor.Deployment.App.Ports)
			}
		}
	})
}

func TestHaproxyPublishingErrorsAndCleanup(t *testing.T) {
	t.Parallel()

	available := publishingPortsForTest(t, 1)
	requested := uint32(available[0]) //nolint:gosec

	t.Run("occupied", func(t *testing.T) {
		t.Parallel()

		pool := ports.NewPortManager(available, []uint32{requested})
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, PublishPort: goproto.Bool(true), Port: &requested,
		}}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.ErrorContains(t, err, "Port "+strconv.Itoa(available[0])+" is already in use")
	})

	t.Run("outside pool", func(t *testing.T) {
		t.Parallel()

		pool := ports.NewPortManager(available, nil)
		outside := requested + 1
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, PublishPort: goproto.Bool(true), Port: &outside,
		}}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.ErrorContains(t, err, "outside the configured port pool")
	})

	t.Run("exhausted", func(t *testing.T) {
		t.Parallel()

		pool := ports.NewPortManager(available, []uint32{requested})
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, Environment: goproto.String(testDropEnvironment), PublishPort: goproto.Bool(true),
		}}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.ErrorContains(t, err, "No ports are available for automatic selection")
	})

	t.Run("rollback releases only the matching reservation", func(t *testing.T) {
		t.Parallel()

		pool := ports.NewPortManager(available, nil)
		payload := &velez_api.CreateHaproxyInstanceTaskPayload{Request: &velez_api.CreateHaproxyInstance_Request{
			Name: testHaproxyName, PublishPort: goproto.Bool(true),
		}}
		job := &resolveHaproxyPortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

		err := job.Do(t.Context())
		require.NoError(t, err)
		require.True(t, pool.TakeReservedPort(job.reservation(), payload.GetExposedPort()))
		require.True(t, pool.FinishReservedPort(job.reservation(), payload.GetExposedPort(), true))

		err = job.Rollback(t.Context())
		require.NoError(t, err)
		require.False(t, pool.TakeReservedPort(job.reservation(), payload.GetExposedPort()))

		err = pool.LockPort(payload.GetExposedPort())
		require.NoError(t, err)
	})
}

func TestVcnSidecarPublishingUsesAssignedPort(t *testing.T) {
	t.Parallel()

	for _, isAutomatic := range []bool{true, false} {
		t.Run(strconv.FormatBool(isAutomatic), func(t *testing.T) {
			t.Parallel()

			available := publishingPortsForTest(t, 1)
			pool := ports.NewPortManager(available, nil)
			port := &velez_api.Port{Protocol: velez_api.Port_tcp}
			requested := uint32(available[0]) //nolint:gosec

			if !isAutomatic {
				port.ServicePortNumber = requested
				port.ExposedTo = &requested
			}

			request := &velez_api.BootstrapVcnSidecar_Request{Name: testHaproxyName, Ports: []*velez_api.Port{port}}
			payload := &velez_api.BootstrapVcnSidecarTaskPayload{Request: request}
			launch := &container.CreateRequest{Config: &container.Config{}, HostConfig: &container.HostConfig{}}
			job := &resolveVcnSidecarPortsJob{
				ports: deployPortHolds{manager: pool}, payload: payload, launch: launch,
			}

			err := job.Do(t.Context())
			require.NoError(t, err)
			require.EqualValues(t, available[0], payload.GetPublishedPort())
			require.Len(t, payload.GetResolvedPorts(), 1)

			resolved := payload.GetResolvedPorts()[0]
			require.Equal(t, payload.GetPublishedPort(), resolved.GetServicePortNumber())
			require.Equal(t, payload.GetPublishedPort(), resolved.GetExposedTo())

			if isAutomatic {
				require.Nil(t, port.ExposedTo)
				require.Zero(t, port.GetServicePortNumber())
			} else {
				require.Equal(t, requested, port.GetExposedTo())
			}

			key := nat.Port(strconv.Itoa(available[0]) + "/tcp")
			bindings := launch.HostConfig.PortBindings[key]
			require.Len(t, bindings, 1)
			require.Equal(t, strconv.Itoa(available[0]), bindings[0].HostPort)
			require.Contains(t, launch.ExposedPorts, key)

			err = job.Rollback(t.Context())
			require.NoError(t, err)

			err = pool.LockPort(payload.GetPublishedPort())
			require.NoError(t, err)
		})
	}
}

func TestHaproxySidecarPublishedPort(t *testing.T) {
	t.Parallel()

	port := publishingPortsForTest(t, 1)[0]
	key := nat.Port(strconv.Itoa(port) + "/tcp")
	sidecar := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			HostConfig: &container.HostConfig{PortBindings: nat.PortMap{
				key: []nat.PortBinding{{HostPort: strconv.Itoa(port)}},
			}},
		},
	}

	published, err := haproxySidecarPublishedPort(sidecar)
	require.NoError(t, err)
	require.EqualValues(t, port, published)
}

func TestReleaseHaproxyPort(t *testing.T) {
	t.Parallel()

	t.Run("scoped reservation", func(t *testing.T) {
		t.Parallel()

		available := publishingPortsForTest(t, 1)
		port := uint32(available[0]) //nolint:gosec
		pool := ports.NewPortManager(available, nil)
		reservation := newPortReservation(testDropEnvironment, domain.HaproxyServiceName(testHaproxyName), "deployment")

		reserved, err := pool.ReservePort(t.Context(), reservation, port)
		require.NoError(t, err)
		require.Equal(t, port, reserved)
		require.True(t, pool.TakeReservedPort(reservation, port))
		require.True(t, pool.FinishReservedPort(reservation, port, true))

		payload := &velez_api.DropHaproxyInstanceTaskPayload{
			Name: testHaproxyName, Environment: testDropEnvironment, Port: port, PortReservationId: "deployment",
		}
		job := &releaseHaproxyPortJob{portManager: pool, payload: payload}

		err = job.Do(t.Context())
		require.NoError(t, err)

		err = pool.LockPort(port)
		require.NoError(t, err)
	})

	t.Run("legacy instance without reservation", func(t *testing.T) {
		t.Parallel()

		available := publishingPortsForTest(t, 1)
		port := uint32(available[0]) //nolint:gosec
		pool := ports.NewPortManager(available, nil)

		err := pool.LockPortForEnvironment(testDropEnvironment, port)
		require.NoError(t, err)

		payload := &velez_api.DropHaproxyInstanceTaskPayload{
			Name: testHaproxyName, Environment: testDropEnvironment, Port: port,
		}
		job := &releaseHaproxyPortJob{portManager: pool, payload: payload}

		err = job.Do(t.Context())
		require.NoError(t, err)

		err = pool.LockPort(port)
		require.NoError(t, err)
	})
}

func TestLegacyHaproxyPortCanUseDefaultOutsidePool(t *testing.T) {
	t.Parallel()

	pool := ports.NewPortManager(publishingPortsForTest(t, 1), nil)
	request := &velez_api.CreateSmerd_Request{
		Name: domain.HaproxyServiceName(testHaproxyName),
		Labels: map[string]string{
			labels.HaproxyInstanceLabel: testHaproxyName,
		},
	}

	err := lockSmerdExplicitPort(pool, request, domain.HaproxyDefaultPort)
	require.NoError(t, err)

	pool.UnlockPorts([]uint32{domain.HaproxyDefaultPort})

	request.Labels[labels.HaproxyPortReservationLabel] = "deployment"
	err = lockSmerdExplicitPort(pool, request, domain.HaproxyDefaultPort)
	require.ErrorContains(t, err, "not in Velez's available ports pool")
}
