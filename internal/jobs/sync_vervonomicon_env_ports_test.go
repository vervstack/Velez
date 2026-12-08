package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func Test_PlanEnvSync(t *testing.T) {
	const liveValue = "A=one"

	value := "one"
	changed := "two"
	ref := "SECRET"
	cases := []struct {
		name      string
		desired   map[string]verv.EnvEntry
		actual    []string
		variables map[string]string
		isChanged bool
		wantErr   error
	}{
		{name: "unchanged", desired: map[string]verv.EnvEntry{"A": {Value: &value}}, actual: []string{liveValue}},
		{name: "added", desired: map[string]verv.EnvEntry{"A": {Value: &value}}, isChanged: true},
		{name: "removed", desired: map[string]verv.EnvEntry{}, actual: []string{liveValue}, isChanged: true},
		{name: "changed", desired: map[string]verv.EnvEntry{"A": {Value: &changed}},
			actual: []string{liveValue}, isChanged: true},
		{name: "resolved", desired: map[string]verv.EnvEntry{"A": {VervVariable: &ref}},
			actual: []string{liveValue}, variables: map[string]string{"SECRET": "one"}},
		{name: "missing reference", desired: map[string]verv.EnvEntry{"A": {VervVariable: &ref}},
			wantErr: errVervVariableMissing},
		{name: "invalid entry", desired: map[string]verv.EnvEntry{"A": {Value: &value, VervVariable: &ref}},
			wantErr: errInvalidEnvEntry},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, isChanged, err := planEnvSync(tc.desired, tc.actual, tc.variables)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.isChanged, isChanged)
		})
	}
}

func Test_PlanPortsSync(t *testing.T) {
	a := verv.PublishedPort{Host: 8080, Container: 80, Proto: verv.ProtocolTcp}
	b := verv.PublishedPort{Host: 5353, Container: 53, Proto: verv.ProtocolUdp}
	cases := []struct {
		name            string
		desired, actual []verv.PublishedPort
		isChanged       bool
	}{
		{name: "empty"},
		{name: "same reordered", desired: []verv.PublishedPort{a, b}, actual: []verv.PublishedPort{b, a}},
		{name: "added", desired: []verv.PublishedPort{a}, isChanged: true},
		{name: "removed", actual: []verv.PublishedPort{a}, isChanged: true},
		{name: "changed", desired: []verv.PublishedPort{a}, actual: []verv.PublishedPort{b}, isChanged: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.isChanged, planPortsSync(tc.desired, tc.actual)) })
	}
}
