package register_preview

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	clickhousePreviewID = "ch-cid-1"
)

func Test_ClickhouseRegisteredLabelsAndPreview(t *testing.T) {
	t.Parallel()

	lbls := RegisteredLabels("clickhouse_metrics", velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE)
	require.Equal(t, "clickhouse_metrics", lbls[labels.VervServiceLabel])
	require.Equal(t, "metrics", lbls[labels.DisplayNameLabel])
	require.Equal(t, "clickhouse_metrics", lbls[labels.ClickhouseInstanceLabel])
	require.Equal(t, "metrics", lbls[labels.ClickhouseGroupLabel])
	require.Equal(t, "1", lbls[labels.ClickhouseShardLabel])
	require.Equal(t, "clickhouse_metrics", lbls[labels.ClickhouseReplicaLabel])
	require.Equal(t, "1", lbls[labels.ClickhouseKeeperIdLabel])

	member := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{ID: clickhousePreviewID, Name: "/ch-app"},
		Config:            &container.Config{Image: "clickhouse/clickhouse-server:25.3", Labels: map[string]string{}},
	}
	input := RegisterPreviewInput{
		Members:     []container.InspectResponse{member},
		ServiceName: "clickhouse_metrics",
		RootId:      clickhousePreviewID,
		ServiceId:   clickhousePreviewID,
		Pattern:     velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE,
	}

	previews, err := BuildRegisterPreview(input)
	require.NoError(t, err)
	require.Len(t, previews, 1)

	foundMarker := false

	for _, v := range previews[0].GetLabels() {
		if v.GetKey() == labels.ClickhouseInstanceLabel {
			foundMarker = v.GetValue() == "clickhouse_metrics" && v.GetOrigin() == velez_api.ValueOrigin_ADDED
		}
	}

	require.True(t, foundMarker)
}
