package verv_services

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	testHost     = "a.local"
	testDindName = "arteldind"
)

func Test_WithoutDindHost_Scenarios(t *testing.T) {
	cases := []struct {
		name     string
		hosts    []string
		dindName string
		want     []string
	}{
		{"dind host is removed", []string{testHost, testDindName}, testDindName, []string{testHost}},
		{"empty dind name keeps everything", []string{testHost, testDindName}, "", []string{testHost, testDindName}},
		{"absent dind host keeps everything", []string{testHost}, testDindName, []string{testHost}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, withoutDindHost(tc.hosts, tc.dindName))
		})
	}
}

func Test_classifySmerdLabels(t *testing.T) {
	const enabled = "true"

	cases := []struct {
		name string
		lbl  map[string]string
		want []string
	}{
		{"custom-named dind", map[string]string{labels.DindInstanceLabel: enabled}, []string{domain.LabelServiceDind}},
		{"pgaas", map[string]string{labels.PgaasInstanceLabel: enabled}, []string{domain.LabelServicePgaas}},
		{"s3", map[string]string{labels.S3InstanceLabel: "bare-name"}, []string{domain.LabelServiceS3}},
		{"couchdb", map[string]string{labels.CouchdbInstanceLabel: enabled}, []string{domain.LabelServiceCouchdb}},
		{"registry", map[string]string{labels.RegistryaasInstanceLabel: enabled}, []string{domain.LabelServiceRegistry}},
		{
			"haproxy",
			map[string]string{labels.HaproxyInstanceLabel: "haproxy_lb"},
			[]string{domain.LabelServiceHaproxy},
		},
		{
			"gitlab runner",
			map[string]string{labels.RunnerInstanceLabel: enabled, labels.RunnerProviderLabel: "GITLAB"},
			[]string{domain.LabelServiceRunnerGitlab},
		},
		{
			"github runner",
			map[string]string{labels.RunnerInstanceLabel: enabled, labels.RunnerProviderLabel: "GITHUB"},
			[]string{domain.LabelServiceRunnerGithub},
		},
		{
			"webserver wins",
			map[string]string{labels.WebServerInstanceLabel: "web", labels.DindInstanceLabel: enabled},
			[]string{domain.LabelServiceWebServer},
		},
		{"plain app", map[string]string{}, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, classifySmerdLabels("web", tc.lbl))
		})
	}
}
