package runneraas

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	testRunnerRepoTarget = "owner/repo"
	testRunnerOrgTarget  = "owner"
	testDockerSocketAddr = "tcp://host:2375"
)

func Test_ValidateRunnerTarget_Scenarios(t *testing.T) {
	cases := []struct {
		name    string
		scope   velez_api.RunnerScope
		target  string
		wantErr error
	}{
		{"valid repo", velez_api.RunnerScope_REPO, testRunnerRepoTarget, nil},
		{"valid org", velez_api.RunnerScope_ORG, testRunnerOrgTarget, nil},
		{"empty target", velez_api.RunnerScope_REPO, "", user_errors.ErrRunnerTargetEmpty},
		{
			"unspecified scope",
			velez_api.RunnerScope_RUNNER_SCOPE_UNSPECIFIED,
			testRunnerRepoTarget,
			user_errors.ErrRunnerScopeUnspecified,
		},
		{"repo missing slash", velez_api.RunnerScope_REPO, testRunnerOrgTarget, user_errors.ErrRunnerTargetInvalidRepoFormat},
		{"repo empty owner", velez_api.RunnerScope_REPO, "/repo", user_errors.ErrRunnerTargetInvalidRepoFormat},
		{"repo empty name", velez_api.RunnerScope_REPO, "owner/", user_errors.ErrRunnerTargetInvalidRepoFormat},
		{"repo nested path valid (gitlab group/subgroup/project)", velez_api.RunnerScope_REPO, "owner/repo/extra", nil},
		{"org contains slash", velez_api.RunnerScope_ORG, testRunnerRepoTarget, user_errors.ErrRunnerTargetInvalidOrgFormat},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRunnerTarget(tc.scope, tc.target)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateDockerSocketAddress_Scenarios(t *testing.T) {
	cases := []struct {
		name    string
		addr    string
		wantErr error
	}{
		{"empty falls back to host socket", "", nil},
		{"valid tcp address", testDockerSocketAddr, nil},
		{"unix socket rejected", "unix:///var/run/docker.sock", user_errors.ErrRunnerDockerSocketAddressInvalid},
		{"bare path rejected", "/var/run/docker.sock", user_errors.ErrRunnerDockerSocketAddressInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDockerSocketAddress(tc.addr)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateDockerSource_Scenarios(t *testing.T) {
	cases := []struct {
		name    string
		dind    string
		socket  string
		wantErr error
	}{
		{"dind only", "dind", "", nil},
		{"socket only", "", "tcp://host:2375", nil},
		{"neither", "", "", user_errors.ErrRunnerDockerSourceRequired},
		{"both", "dind", "tcp://host:2375", user_errors.ErrRunnerDockerSourceAmbiguous},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDockerSource(tc.dind, tc.socket)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateGitlabAccessToken_Scenarios(t *testing.T) {
	cases := []struct {
		name    string
		token   string
		wantErr error
	}{
		{"personal access token", "glpat-abcdef", nil},
		{"custom prefix personal access token", "corp-abcdef", nil},
		{"empty", "", user_errors.ErrGitlabAccessTokenEmpty},
		{"legacy registration token", "GR1348941abcdef", user_errors.ErrGitlabLegacyRegistrationToken},
		{"runner authentication token", "glrt-abcdef", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateGitlabAccessToken(tc.token)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateBuildkitRunner_Scenarios(t *testing.T) {
	cases := []struct {
		name      string
		provider  velez_api.RunnerProvider
		isDindSet bool
		wantErr   error
	}{
		{"a gitlab runner with a dind is allowed", velez_api.RunnerProvider_GITLAB, true, nil},
		{"a gitlab runner without a dind is rejected", velez_api.RunnerProvider_GITLAB, false,
			user_errors.ErrRunnerBuildkitRequiresDind},
		{"a github runner is rejected", velez_api.RunnerProvider_GITHUB, true,
			user_errors.ErrRunnerBuildkitRequiresDind},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBuildkitRunner(tc.provider, tc.isDindSet)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateGithubAccessToken_Scenarios(t *testing.T) {
	cases := []struct {
		name    string
		token   string
		wantErr error
	}{
		{"a personal access token is accepted", "ghp_notARegistrationToken", nil},
		{"an ephemeral registration token shape passes the guard", "AAD2ephemeralRegistrationToken29", nil},
		{"empty token is rejected", "", user_errors.ErrGithubAccessTokenEmpty},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateGithubAccessToken(tc.token)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_ValidateRunnerCredentials_Scenarios(t *testing.T) {
	t.Parallel()

	svc := &RunnersServiceImpl{}

	cases := []struct {
		name    string
		req     domain.ValidateRunnerCredentialsReq
		wantErr error
	}{
		{
			"empty token is rejected before any network call",
			domain.ValidateRunnerCredentialsReq{
				Scope: velez_api.RunnerScope_REPO, Target: testRunnerRepoTarget,
			},
			user_errors.ErrGithubAccessTokenEmpty,
		},
		{
			"invalid target is rejected before any network call",
			domain.ValidateRunnerCredentialsReq{
				Scope: velez_api.RunnerScope_REPO, Target: "owner", AccessToken: "ghp_token",
			},
			user_errors.ErrRunnerTargetInvalidRepoFormat,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := svc.ValidateRunnerCredentials(t.Context(), tc.req)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func Test_IsGithubRegistrationToken_Scenarios(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		token string
		want  bool
	}{
		{"classic pat is not a registration token", "ghp_abcdefghijklmnop", false},
		{"fine-grained pat is not a registration token", "github_pat_11ABCDEFG0abcdEFG", false},
		{"oauth token is not a registration token", "gho_abcdefghijklmnop", false},
		{"user-to-server token is not a registration token", "ghu_abcdefghijklmnop", false},
		{"server-to-server token is not a registration token", "ghs_abcdefghijklmnop", false},
		{"refresh token is not a registration token", "ghr_abcdefghijklmnop", false},
		{"ephemeral add-runner token is a registration token", testRegistrationToken, true},
		{"empty is neither", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.want, isGithubRegistrationToken(tc.token))
		})
	}
}

func Test_ValidateRunnerCredentials_AdoptsRegistrationTokenWithoutMinting(t *testing.T) {
	t.Parallel()

	svc := &RunnersServiceImpl{}

	// A registration-shaped token passes without any network call - a mint
	// attempt would reach for api.github.com and fail this test.
	err := svc.ValidateRunnerCredentials(t.Context(), domain.ValidateRunnerCredentialsReq{
		Scope:       velez_api.RunnerScope_REPO,
		Target:      "owner/repo",
		AccessToken: testRegistrationToken,
	})
	require.NoError(t, err)
}
