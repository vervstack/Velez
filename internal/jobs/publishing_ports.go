package jobs

import (
	"context"

	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
)

type deployPortHolds struct {
	manager ports.PortManager
}

func newPortReservation(environment, serviceName, deploymentId string) ports.Reservation {
	return ports.Reservation{
		Environment:  environment,
		ServiceName:  serviceName,
		DeploymentId: deploymentId,
	}
}

func (p deployPortHolds) hold(ctx context.Context, reservation ports.Reservation, requested uint32) (uint32, error) {
	port, err := p.manager.ReservePort(ctx, reservation, requested)
	if err != nil {
		return 0, portSelectionError(err, requested)
	}

	return port, nil
}

func (p deployPortHolds) release(reservation ports.Reservation, ports ...uint32) {
	for _, port := range ports {
		p.manager.ReleaseReservedPort(reservation, port)
	}
}
