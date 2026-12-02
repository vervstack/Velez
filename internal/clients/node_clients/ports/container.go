package ports

import (
	"context"
	"sync/atomic"

	"go.redsock.ru/rerrors"
)

type Container struct {
	impl atomic.Pointer[PortManager]
}

func NewContainer(initial PortManager) *Container {
	c := &Container{}
	c.Set(initial)

	return c
}

func (c *Container) Set(impl PortManager) {
	c.impl.Store(&impl)
}

func (c *Container) AvailablePorts() []int {
	return (*c.impl.Load()).AvailablePorts()
}

func (c *Container) GetPort(ctx context.Context) (uint32, error) {
	port, err := (*c.impl.Load()).GetPort(ctx)
	if err != nil {
		return 0, rerrors.Wrap(err, "error getting port")
	}

	return port, nil
}

func (c *Container) GetPortForEnvironment(ctx context.Context, environment string) (uint32, error) {
	port, err := (*c.impl.Load()).GetPortForEnvironment(ctx, environment)
	if err != nil {
		return 0, rerrors.Wrap(err, "error getting port for environment")
	}

	return port, nil
}

func (c *Container) ReservePort(ctx context.Context, reservation Reservation, port uint32) (uint32, error) {
	reserved, err := (*c.impl.Load()).ReservePort(ctx, reservation, port)
	if err != nil {
		return 0, rerrors.Wrap(err)
	}

	return reserved, nil
}

func (c *Container) TakeReservedPort(reservation Reservation, port uint32) bool {
	return (*c.impl.Load()).TakeReservedPort(reservation, port)
}

func (c *Container) FinishReservedPort(reservation Reservation, port uint32, keepLocked bool) bool {
	return (*c.impl.Load()).FinishReservedPort(reservation, port, keepLocked)
}

func (c *Container) ReleaseReservedPort(reservation Reservation, port uint32) {
	(*c.impl.Load()).ReleaseReservedPort(reservation, port)
}

func (c *Container) LockPortForEnvironment(environment string, p ...uint32) error {
	err := (*c.impl.Load()).LockPortForEnvironment(environment, p...)
	if err != nil {
		return rerrors.Wrap(err, "error locking port for environment")
	}

	return nil
}

func (c *Container) LockExplicitPortForEnvironment(environment string, port uint32) error {
	err := (*c.impl.Load()).LockExplicitPortForEnvironment(environment, port)
	if err != nil {
		return rerrors.Wrap(err, "error locking explicit port for environment")
	}

	return nil
}

func (c *Container) PortOwner(p uint32) (string, bool) {
	return (*c.impl.Load()).PortOwner(p)
}

func (c *Container) LockPort(p ...uint32) error {
	err := (*c.impl.Load()).LockPort(p...)
	if err != nil {
		return rerrors.Wrap(err, "error locking port")
	}

	return nil
}

func (c *Container) UnlockPorts(p []uint32) {
	(*c.impl.Load()).UnlockPorts(p)
}

func (c *Container) HoldPort(p uint32) bool {
	return (*c.impl.Load()).HoldPort(p)
}

func (c *Container) UnHoldPort(p uint32) bool {
	return (*c.impl.Load()).UnHoldPort(p)
}
