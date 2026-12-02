package jobs

import (
	"fmt"
	"regexp"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
)

var (
	dockerBindAddress = regexp.MustCompile(
		`(?:[Bb]ind for |failed to bind host port (?:for )?|listen tcp[46]? )` +
			`(?:\[[^\]]+\]|(?:[0-9]{1,3}\.){3}[0-9]{1,3}|::):(\d{1,5})(?:[/\s:]|->|$)`,
	)
	portInUseMessage = regexp.MustCompile(`Port [0-9]+ is already in use`)
)

func portSelectionError(err error, port uint32) error {
	switch {
	case rerrors.Is(err, ports.ErrPortAlreadyLocked):
		return rerrors.Wrapf(err, "Port %d is already in use", port)
	case rerrors.Is(err, ports.ErrUnavailablePort):
		return rerrors.Wrapf(err, "Port %d is outside the configured port pool", port)
	case rerrors.Is(err, ports.ErrNoPortsAvailable):
		return rerrors.Wrap(err, "No ports are available for automatic selection")
	default:
		return rerrors.Wrap(err, "error locking host port")
	}
}

func dockerPublishError(err error) error {
	message := err.Error()
	if !strings.Contains(message, "port is already allocated") && !strings.Contains(message, "address already in use") {
		return rerrors.Wrap(err)
	}

	port := dockerBindAddress.FindStringSubmatch(message)
	if len(port) == 0 {
		return rerrors.Wrap(err)
	}

	return rerrors.Wrap(err, fmt.Sprintf("Port %s is already in use", port[1]))
}
