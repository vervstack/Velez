package state

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/hardware"
	"go.vervstack.ru/Velez/internal/clients/sqldb"
	"go.vervstack.ru/Velez/internal/storage/postgres"
)

type pgState struct {
	*postgres.Storage
}

const (
	pgNameBase           = "verv-cluster-state"
	heartbeatIntervalSec = 5
)

// PgName returns the cluster-state postgres container/volume/DSN-host name,
// suffixed with containerSuffix so two Velez instances sharing one Docker
// host don't collide. Pass "" for today's historical, unsuffixed name.
func PgName(containerSuffix string) string {
	if containerSuffix == "" {
		return pgNameBase
	}

	return pgNameBase + "-" + containerSuffix
}

func NewPgStateManager(ctx context.Context, dsn string) (cluster_clients.ClusterStateManager, error) {
	conn, err := sqldb.New(dsn)
	if err != nil {
		return nil, rerrors.Wrap(err, "error connecting to database")
	}

	state := &pgState{
		Storage: postgres.New(conn, dsn),
	}

	go state.doHeartbeat(ctx)

	return state, nil
}

func (s *pgState) doHeartbeat(ctx context.Context) {
	ticker := time.NewTicker(time.Second * time.Duration(heartbeatIntervalSec))

	for {
		select {
		case <-ticker.C:
			cpuPercent, memPercent, memUsedBytes, memTotalBytes, err := hardware.New("").GetUsage(ctx)
			if err != nil {
				log.Error().
					Err(err).
					Msg("error getting this node's cpu/mem usage")

				continue
			}

			err = s.Nodes().UpdateOnline(ctx, cpuPercent, memPercent, memUsedBytes, memTotalBytes)
			if err != nil {
				log.Error().
					Err(err).
					Msg("error updating this node's last online on pg cluster")
			}
		case <-ctx.Done():
			return
		}
	}
}
