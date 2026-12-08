package verv_services

import (
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain/labels"
)

func TestSelectPrimaryServiceContainer(t *testing.T) {
	t.Parallel()

	containers := []container.Summary{
		{ID: "unrelated", Names: []string{"/service-other"}, State: testStatusRunning},
		{ID: "labelled-other", Names: []string{"/service"},
			Labels: map[string]string{labels.VervServiceLabel: "another-service"}, State: testStatusRunning},
		{
			ID: "resource", Names: []string{"/service_resource"},
			Labels: map[string]string{labels.VervServiceLabel: "service"}, State: testStatusRunning,
		},
		{ID: "sidecar", Names: []string{"/service_sidecar"},
			Labels: map[string]string{labels.VervServiceLabel: "service", labels.Sidecar: strconv.FormatBool(true)},
			State:  testStatusRunning},
		{ID: "legacy", Names: []string{"/service"}, State: testStatusRunning},
	}
	for i := range containers {
		if containers[i].Labels == nil {
			containers[i].Labels = map[string]string{}
		}

		containers[i].Labels[labels.CreatedWithVelezLabel] = strconv.FormatBool(true)
	}

	selected, err := selectPrimaryServiceContainer("service", containers, true)
	require.NoError(t, err)
	require.Equal(t, "legacy", selected.ID)

	selected, err = selectPrimaryServiceContainer("service", containers[:2], true)
	require.NoError(t, err)
	require.Nil(t, selected)

	selected, err = selectPrimaryServiceContainer("service", containers[2:4], true)
	require.NoError(t, err)
	require.Equal(t, "resource", selected.ID)

	containers[4].State = "exited"
	selected, err = selectPrimaryServiceContainer("service", containers, false)
	require.NoError(t, err)
	require.Equal(t, "legacy", selected.ID)

	selected, err = selectPrimaryServiceContainer("service", containers, true)
	require.NoError(t, err)
	require.Equal(t, "resource", selected.ID)

	containers[3].Labels[labels.Sidecar] = "false"
	_, err = selectPrimaryServiceContainer("service", containers[2:4], true)
	require.Error(t, err)
}
