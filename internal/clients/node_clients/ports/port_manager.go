package ports

import (
	"context"
	"fmt"
	"net"
	"sort"
	"sync"

	errors "go.redsock.ru/rerrors"
)

var (
	ErrUnavailablePort   = errors.New("port is not available for velez")
	ErrPortAlreadyLocked = errors.New("port is already obtained")
	ErrNoPortsAvailable  = errors.New("no ports available")
)

// UnscopedEnvironment is the owner recorded for allocations made through the
// non-environment-scoped API (GetPort/LockPort). Every environment draws from
// the same shared pool - environments deliberately do NOT get partitioned port
// ranges, they only get collision-aware ownership tracking.
const (
	UnscopedEnvironment    = ""
	unavailablePortMessage = "port %d is not in Velez's available ports pool %v; " +
		"add it to ENVIRONMENT_AVAILABLE_PORTS on the node and restart Velez"
)

type PortManagerOption func(*portManagerImpl)

func WithOccupiedPorts(list func(context.Context, string) ([]uint32, error)) PortManagerOption {
	return func(manager *portManagerImpl) {
		manager.listOccupiedPorts = list
	}
}

type portManagerImpl struct {
	listOccupiedPorts func(context.Context, string) ([]uint32, error)
	m                 sync.Mutex
	freePorts         map[uint32]bool
	// portOwners records which environment currently holds each locked port.
	// A port is in this map only while it's locked; unlocking removes the
	// entry. Ports allocated by internal, node-wide callers are owned by
	// UnscopedEnvironment.
	portOwners   map[uint32]string
	reservations map[uint32]reservationState

	holdM       sync.Mutex
	pausedPorts map[uint32]bool
}

type reservationState struct {
	reservation Reservation
	isTaken     bool
}

func NewPortManager(availablePorts []int, usedPorts []uint32, options ...PortManagerOption) PortManager {
	pm := &portManagerImpl{
		freePorts:    make(map[uint32]bool, len(availablePorts)),
		portOwners:   make(map[uint32]string, len(availablePorts)),
		reservations: make(map[uint32]reservationState),
		pausedPorts:  make(map[uint32]bool, len(availablePorts)),
	}

	for _, p := range availablePorts {
		pm.freePorts[uint32(p)] = false
	}

	for _, p := range usedPorts {
		if _, isInPool := pm.freePorts[p]; isInPool {
			pm.freePorts[p] = true
		}

		pm.portOwners[p] = UnscopedEnvironment
	}

	for _, option := range options {
		option(pm)
	}

	return pm
}

func (p *portManagerImpl) AvailablePorts() []int {
	p.m.Lock()
	defer p.m.Unlock()

	return p.availablePortsLocked()
}

func (p *portManagerImpl) GetPort(ctx context.Context) (uint32, error) {
	return p.GetPortForEnvironment(ctx, UnscopedEnvironment)
}

// GetPortForEnvironment hands out a free port and records environment as its
// owner. The pool is shared across every environment, so a port already held
// by another environment is never handed out here.
func (p *portManagerImpl) GetPortForEnvironment(ctx context.Context, environment string) (uint32, error) {
	reservation := Reservation{Environment: environment}

	return p.allocate(ctx, reservation, 0)
}

func (p *portManagerImpl) ReservePort(ctx context.Context, reservation Reservation, port uint32) (uint32, error) {
	return p.allocate(ctx, reservation, port)
}

func (p *portManagerImpl) TakeReservedPort(reservation Reservation, port uint32) bool {
	p.m.Lock()
	defer p.m.Unlock()

	actual, exists := p.reservations[port]
	if !exists || actual.reservation != reservation || actual.isTaken {
		return false
	}

	actual.isTaken = true
	p.reservations[port] = actual

	return true
}

func (p *portManagerImpl) FinishReservedPort(reservation Reservation, port uint32, keepLocked bool) bool {
	p.m.Lock()
	defer p.m.Unlock()

	actual, exists := p.reservations[port]
	if !exists || actual.reservation != reservation || !actual.isTaken {
		return false
	}

	delete(p.reservations, port)

	if !keepLocked {
		p.unlockPort(port)
	}

	return true
}

func (p *portManagerImpl) ReleaseReservedPort(reservation Reservation, port uint32) {
	p.m.Lock()
	defer p.m.Unlock()

	if actual, exists := p.reservations[port]; exists && actual.reservation == reservation && !actual.isTaken {
		delete(p.reservations, port)
		p.unlockPort(port)
	}
}

func (p *portManagerImpl) LockPort(ports ...uint32) error {
	return p.LockPortForEnvironment(UnscopedEnvironment, ports...)
}

// LockPortForEnvironment locks ports on behalf of environment. A port already
// locked by anyone - this environment or another - is rejected with
// ErrPortAlreadyLocked; collisions are detected across the whole shared pool,
// never per environment.
func (p *portManagerImpl) LockPortForEnvironment(environment string, ports ...uint32) (err error) {
	if len(ports) == 0 {
		return nil
	}

	pL := make([]uint32, 0, len(ports))

	p.m.Lock()

	defer func() {
		if err != nil {
			p.UnlockPorts(pL)
		}
	}()
	defer p.m.Unlock()

	for _, port := range ports {
		err = p.lockConfiguredPort(environment, port)
		if err != nil {
			return errors.Wrap(err)
		}

		pL = append(pL, port)
	}

	return nil
}

func (p *portManagerImpl) LockExplicitPortForEnvironment(environment string, port uint32) error {
	p.m.Lock()
	defer p.m.Unlock()

	owner, isOwned := p.portOwners[port]
	if isOwned || p.freePorts[port] {
		return errors.Wrapf(ErrPortAlreadyLocked, "port %d is held by environment '%s'", port, owner)
	}

	if _, isInPool := p.freePorts[port]; isInPool {
		p.freePorts[port] = true
	}

	p.portOwners[port] = environment

	return nil
}

func (p *portManagerImpl) UnlockPorts(ports []uint32) {
	p.m.Lock()

	for _, item := range ports {
		if _, isReserved := p.reservations[item]; !isReserved {
			p.unlockPort(item)
		}
	}

	p.m.Unlock()
}

// PortOwner reports which environment currently holds port, and whether it's
// held at all.
func (p *portManagerImpl) PortOwner(port uint32) (string, bool) {
	p.m.Lock()
	defer p.m.Unlock()

	owner, ok := p.portOwners[port]

	return owner, ok
}

func (p *portManagerImpl) HoldPort(port uint32) bool {
	p.holdM.Lock()

	wasOnHold := p.pausedPorts[port]

	p.pausedPorts[port] = true
	p.holdM.Unlock()

	return !wasOnHold
}

func (p *portManagerImpl) UnHoldPort(port uint32) bool {
	p.holdM.Lock()

	wasOnHold := p.pausedPorts[port]

	p.pausedPorts[port] = false
	p.holdM.Unlock()

	return wasOnHold
}

func (p *portManagerImpl) allocate(ctx context.Context, reservation Reservation, requested uint32) (uint32, error) {
	if ctx.Err() != nil {
		return 0, errors.Wrap(ctx.Err())
	}

	var occupied map[uint32]struct{}

	if requested == 0 && p.listOccupiedPorts != nil {
		published, err := p.listOccupiedPorts(ctx, reservation.Environment)
		if err != nil {
			return 0, errors.Wrap(err, "error checking published Docker ports")
		}

		occupied = make(map[uint32]struct{}, len(published))
		for _, port := range published {
			occupied[port] = struct{}{}
		}
	}

	p.m.Lock()
	defer p.m.Unlock()

	if ctx.Err() != nil {
		return 0, errors.Wrap(ctx.Err())
	}

	port := requested

	var err error

	if requested == 0 {
		port, err = p.findFreePort(ctx, reservation.Environment, occupied)
	} else {
		err = p.lockConfiguredPort(reservation.Environment, requested)
	}

	if err != nil {
		return 0, errors.Wrap(err)
	}

	if reservation.DeploymentId != "" {
		p.reservations[port] = reservationState{reservation: reservation}
	}

	return port, nil
}

func (p *portManagerImpl) findFreePort(
	ctx context.Context, environment string, occupied map[uint32]struct{},
) (uint32, error) {
	listener := net.ListenConfig{}

	// Prefer never-used ports. Only reclaim a port after confirming it is no
	// longer published and that no pending deployment or other environment owns it.
	for _, isReclaiming := range []bool{false, true} {
		for port, isLocked := range p.freePorts {
			if ctx.Err() != nil {
				return 0, errors.Wrap(ctx.Err())
			}

			_, isOccupied := occupied[port]
			_, isReserved := p.reservations[port]
			owner, isOwned := p.portOwners[port]

			if isLocked != isReclaiming || isOccupied || isReserved || p.isOnHold(port) ||
				(isOwned && owner != environment) {
				continue
			}

			ln, err := listener.Listen(ctx, "tcp", fmt.Sprintf("0.0.0.0:%d", port))
			if err != nil {
				p.freePorts[port] = true

				continue
			}

			_ = ln.Close()

			p.freePorts[port] = true
			p.portOwners[port] = environment

			return port, nil
		}
	}

	if ctx.Err() != nil {
		return 0, errors.Wrap(ctx.Err())
	}

	return 0, errors.Wrap(ErrNoPortsAvailable)
}

func (p *portManagerImpl) lockConfiguredPort(environment string, port uint32) error {
	isLocked, isInPool := p.freePorts[port]
	if !isInPool {
		return errors.Wrapf(ErrUnavailablePort, unavailablePortMessage, port, p.availablePortsLocked())
	}

	if isLocked {
		owner := p.portOwners[port]

		return errors.Wrapf(ErrPortAlreadyLocked, "port %d is held by environment '%s'", port, owner)
	}

	p.freePorts[port] = true
	p.portOwners[port] = environment

	return nil
}

func (p *portManagerImpl) unlockPort(port uint32) {
	if _, isInPool := p.freePorts[port]; isInPool {
		p.freePorts[port] = false
	}

	delete(p.portOwners, port)
}

func (p *portManagerImpl) isOnHold(port uint32) bool {
	p.holdM.Lock()
	defer p.holdM.Unlock()

	return p.pausedPorts[port]
}

func (p *portManagerImpl) availablePortsLocked() []int {
	availablePorts := make([]int, 0, len(p.freePorts))
	for port := range p.freePorts {
		availablePorts = append(availablePorts, int(port))
	}

	sort.Ints(availablePorts)

	return availablePorts
}
