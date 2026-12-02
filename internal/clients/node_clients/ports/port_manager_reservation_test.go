package ports

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"
)

const (
	testStageEnvironment = "stage"
	testDeploymentId     = "deploy-a"
)

type occupiedPortsProbe struct {
	ports       []uint32
	environment chan string
	entered     chan struct{}
	isBlocking  bool
}

func (p *occupiedPortsProbe) List(ctx context.Context, environment string) ([]uint32, error) {
	if p.environment != nil {
		p.environment <- environment
	}

	if p.entered != nil {
		close(p.entered)
	}

	if p.isBlocking {
		<-ctx.Done()

		return nil, rerrors.Wrap(ctx.Err())
	}

	return p.ports, nil
}

func freePortForTest(t *testing.T) uint32 {
	t.Helper()

	listenConfig := net.ListenConfig{}

	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address, isTcp := listener.Addr().(*net.TCPAddr)
	require.True(t, isTcp)

	port := address.Port

	require.NoError(t, listener.Close())

	return uint32(port) //nolint:gosec
}

func Test_ReservedPortCannotBeConsumedByAnotherDeployment(t *testing.T) {
	t.Parallel()

	port := freePortForTest(t)
	manager := NewPortManager([]int{int(port)}, nil)
	reservation := Reservation{Environment: "prod", ServiceName: "registry", DeploymentId: testDeploymentId}

	reserved, err := manager.ReservePort(t.Context(), reservation, port)
	require.NoError(t, err)
	require.Equal(t, port, reserved)
	require.False(t, manager.UnHoldPort(port))

	otherService := reservation

	otherService.ServiceName = "other"
	require.False(t, manager.TakeReservedPort(otherService, port))

	otherEnvironment := reservation

	otherEnvironment.Environment = testStageEnvironment
	require.False(t, manager.TakeReservedPort(otherEnvironment, port))

	otherDeployment := reservation

	otherDeployment.DeploymentId = "deploy-b"
	require.False(t, manager.TakeReservedPort(otherDeployment, port))

	_, err = manager.GetPortForEnvironment(t.Context(), testStageEnvironment)
	require.ErrorIs(t, err, ErrNoPortsAvailable)

	err = manager.LockPortForEnvironment(testStageEnvironment, port)
	require.ErrorIs(t, err, ErrPortAlreadyLocked)

	require.True(t, manager.TakeReservedPort(reservation, port))
	require.False(t, manager.TakeReservedPort(reservation, port))
	require.True(t, manager.FinishReservedPort(reservation, port, true))

	owner, isHeld := manager.PortOwner(port)
	require.True(t, isHeld)
	require.Equal(t, reservation.Environment, owner)
}

func Test_PortAllocationDoesNotHoldMutexDuringOccupancyLookupAndCancels(t *testing.T) {
	t.Parallel()

	first := freePortForTest(t)
	second := freePortForTest(t)
	probe := &occupiedPortsProbe{
		environment: make(chan string, 1),
		entered:     make(chan struct{}),
		isBlocking:  true,
	}
	manager := NewPortManager([]int{int(first), int(second)}, nil, WithOccupiedPorts(probe.List))
	reservation := Reservation{Environment: testStageEnvironment, ServiceName: "postgres", DeploymentId: testDeploymentId}
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)

	go func() {
		_, err := manager.ReservePort(ctx, reservation, 0)
		result <- err
	}()

	<-probe.entered
	require.Equal(t, reservation.Environment, <-probe.environment)

	err := manager.LockPortForEnvironment("other", second)
	require.NoError(t, err, "occupancy lookup must run outside the port mutex")

	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
}

func Test_PortAllocationChecksOccupancyForRequestedEnvironment(t *testing.T) {
	t.Parallel()

	port := freePortForTest(t)
	probe := &occupiedPortsProbe{
		ports:       []uint32{port},
		environment: make(chan string, 1),
	}
	manager := NewPortManager([]int{int(port)}, nil, WithOccupiedPorts(probe.List))
	reservation := Reservation{Environment: testStageEnvironment, ServiceName: "postgres", DeploymentId: testDeploymentId}

	_, err := manager.ReservePort(t.Context(), reservation, 0)
	require.ErrorIs(t, err, ErrNoPortsAvailable)
	require.Equal(t, reservation.Environment, <-probe.environment)
}
