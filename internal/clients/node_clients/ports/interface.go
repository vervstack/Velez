package ports

import (
	"context"
)

type Reservation struct {
	Environment  string
	ServiceName  string
	DeploymentId string
}

//nolint:interfacebloat // Port reservation and ownership are one atomic allocation contract.
type PortManager interface {
	AvailablePorts() []int

	// GetPort is GetPortForEnvironment(UnscopedEnvironment).
	GetPort(ctx context.Context) (uint32, error)
	// GetPortForEnvironment hands out a free port from the single shared pool
	// and records environment as its owner, so the same port can never be
	// handed to two environments at once.
	GetPortForEnvironment(ctx context.Context, environment string) (uint32, error)

	// ReservePort locks a configured port for a specific child deployment.
	ReservePort(ctx context.Context, reservation Reservation, port uint32) (uint32, error)
	TakeReservedPort(reservation Reservation, port uint32) bool
	FinishReservedPort(reservation Reservation, port uint32, keepLocked bool) bool
	ReleaseReservedPort(reservation Reservation, port uint32)

	// LockPort is LockPortForEnvironment(UnscopedEnvironment, ports...).
	LockPort(ports ...uint32) error
	// LockPortForEnvironment locks ports on behalf of environment. A port
	// already held by a different environment fails with ErrPortAlreadyLocked
	// naming the current owner.
	LockPortForEnvironment(environment string, ports ...uint32) error

	// LockExplicitPortForEnvironment also accepts a caller-specified port
	// outside the range used for automatic allocation.
	LockExplicitPortForEnvironment(environment string, port uint32) error

	UnlockPorts(ports []uint32)

	// PortOwner returns the environment currently holding port and whether
	// it's held at all.
	PortOwner(port uint32) (string, bool)

	// HoldPort returns true if port was not on hold (you set it on hold)
	// returns false if port is already on hold
	HoldPort(port uint32) bool
	// UnHoldPort return true if port was on hold (you take it)
	// returns false if port is not on hold
	UnHoldPort(port uint32) bool
}
