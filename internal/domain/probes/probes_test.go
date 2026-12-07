package probes

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestProbeLabelAndJobRoundTrip(t *testing.T) {
	probe := &velez_api.Probe{
		Type:           velez_api.Probe_HTTP,
		Target:         &velez_api.Probe_HttpTarget_{HttpTarget: &velez_api.Probe_HttpTarget{Path: "/", ExpectedStatus: 200}},
		IntervalSecond: 5, TimeoutSecond: 3, Retries: 12,
	}
	labels := map[string]string{}
	err := Pack(labels, nil, probe)
	require.NoError(t, err)

	got, err := Unpack(labels, ReadinessLabel)
	require.NoError(t, err)
	require.True(t, proto.Equal(probe, got))

	payload := &velez_api.OnboardWebServerTaskPayload{ReadinessProbe: probe}
	data, err := json.Marshal(payload)
	require.NoError(t, err)

	var restored velez_api.OnboardWebServerTaskPayload

	err = json.Unmarshal(data, &restored)
	require.NoError(t, err)
	require.True(t, proto.Equal(probe, restored.GetReadinessProbe()))
}
