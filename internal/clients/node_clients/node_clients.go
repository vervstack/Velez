package node_clients

import (
	"context"
	"runtime"

	"github.com/docker/docker/api/types"
	"github.com/rs/zerolog/log"
	errors "go.redsock.ru/rerrors"
	"go.redsock.ru/toolbox/closer"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker"
	"go.vervstack.ru/Velez/internal/clients/node_clients/hardware"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/clients/node_clients/transfer_io"
	"go.vervstack.ru/Velez/internal/cluster/env/containerinfo"
	"go.vervstack.ru/Velez/internal/config"
)

// NodeClients - container for node level clients.
type NodeClients interface {
	// Docker - returns basic DockerEngine API
	Docker() Docker

	PortManager() PortManager
	PortManagerContainer() *ports.Container
	LocalStateManager() StateManager

	HardwareManager() HardwareManager

	// TransferIO - docker image and volume streaming for container transfers
	TransferIO() transfer_io.TransferIO
}

type nodeClients struct {
	docker *docker.Docker

	portManager     *ports.Container
	hardwareManager HardwareManager
	transferIO      transfer_io.TransferIO

	securityManager StateManager
}

func NewNodeClients(ctx context.Context, cfg config.Config) (NodeClients, error) {
	var err error

	cls := &nodeClients{}

	// Docker engine
	{
		log.Debug().Msg("Initializing docker client")

		cls.docker, err = docker.NewClient(cfg.Environment.CustomLabels)
		if err != nil {
			return nil, errors.Wrap(err, "error getting docker api client")
		}

		var pong types.Ping

		pong, err = cls.docker.Client().Ping(ctx)
		if err != nil {
			hint := dockerPingHint(runtime.GOOS, cls.docker.Host(), containerinfo.IsInContainer())

			return nil, errors.Wrap(err, hint)
		}

		_ = pong
	}

	checkStateMount(ctx, cls.docker.Client(), cfg.Environment.LocalStatePath)

	// Security access layer
	{
		if !cfg.Environment.DisableAPISecurity {
			log.Debug().Msg("Initializing security manager")

			cls.securityManager = local_state.NewSecurityManager(cfg)

			err = cls.securityManager.Start()
			if err != nil {
				return nil, errors.Wrap(err, "error starting security manager")
			}

			closer.Add(cls.securityManager.Stop)
		} else {
			log.Fatal().Msg("Security manager disabled")
		}
	}

	// Port manager. Not seeded with occupied ports here: that needs
	// ContainerRuntime.ListOccupiedPorts, which requires a RuntimeResolver that
	// doesn't exist until after NewNodeClients returns (Custom.Init builds it
	// from this very client) - see docs/ports_management. Custom.Init reseeds
	// cls.portManager via PortManagerContainer().Set once the resolver exists.
	{
		log.Debug().Msg("Initializing port manager")

		portManager := ports.NewPortManager(cfg.Environment.AvailablePorts, nil)

		cls.portManager = ports.NewContainer(portManager)
	}

	// Hardware
	{
		log.Debug().Msg("Initializing hardware manager")

		cls.hardwareManager = hardware.New(cfg.Environment.NodeRegion)
	}

	// Transfer IO
	{
		cls.transferIO = transfer_io.New(cls.docker)
	}

	return cls, nil
}

func (c *nodeClients) Docker() Docker {
	return c.docker
}

func (c *nodeClients) PortManager() PortManager {
	return c.portManager
}

func (c *nodeClients) PortManagerContainer() *ports.Container {
	return c.portManager
}

func (c *nodeClients) HardwareManager() HardwareManager {
	return c.hardwareManager
}

func (c *nodeClients) TransferIO() transfer_io.TransferIO {
	return c.transferIO
}

func (c *nodeClients) LocalStateManager() StateManager {
	return c.securityManager
}
