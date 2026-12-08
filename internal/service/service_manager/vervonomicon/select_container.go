package vervonomicon

import (
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain/labels"
)

func SelectPrimaryServiceContainer(
	serviceName string, containers []container.Summary, isRunningRequired bool,
) (*container.Summary, error) {
	var (
		selected    *container.Summary
		isAmbiguous bool
	)

	for i := range containers {
		candidate := &containers[i]
		if candidate.Labels[labels.CreatedWithVelezLabel] != strconv.FormatBool(true) ||
			labels.ServiceName(candidate.Labels, candidate.Names) != serviceName ||
			candidate.Labels[labels.Sidecar] == strconv.FormatBool(true) ||
			(isRunningRequired && candidate.State != container.StateRunning) {
			continue
		}

		if len(candidate.Names) > 0 && strings.TrimPrefix(candidate.Names[0], "/") == serviceName {
			return candidate, nil
		}

		if selected != nil {
			isAmbiguous = true
		}

		selected = candidate
	}

	if isAmbiguous {
		return nil, rerrors.New("service %q has multiple containers without a matching primary", serviceName)
	}

	return selected, nil
}
