// Package github implements runneraas.Provider for GitHub Actions
// self-hosted runners - the first RunnerProvider. Ported from the
// now-superseded internal/jobs/enable_github_runner.go, which PR3 deletes
// once transport is recut onto RunnersAPI.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/utils/common"
)

const (
	githubApiBaseUrl = "https://api.github.com"

	descriptorName = "github_runner"

	// dataPath must match builtin/github_runner/deployment.yaml's volume
	// mount - the runner's persistent work/registration directory, so a
	// restart reuses cached registration instead of re-registering.
	dataPath = "/home/runner"

	envRunnerRepoUrl = "RUNNER_REPO_URL"
	envRunnerOrgUrl  = "RUNNER_ORG_URL"
	envRunnerToken   = "RUNNER_TOKEN"
	envRunnerName    = "RUNNER_NAME"
	envRunnerLabels  = "RUNNER_LABELS"
)

// Provider implements runneraas.Provider for GitHub Actions.
type Provider struct{}

// New builds a Provider.
func New() *Provider {
	return &Provider{}
}

func (p *Provider) DescriptorName() string {
	return descriptorName
}

func (p *Provider) DataPath() string {
	return dataPath
}

// MintRegistrationToken calls GitHub's REST API for a short-lived runner
// registration token, per
// https://docs.github.com/en/rest/actions/self-hosted-runners.
// MintRegistrationToken ignores baseUrl - GitHub has a single fixed API
// host (githubApiBaseUrl); the parameter only exists to satisfy
// runneraas.Provider for providers like GitLab that don't.
func (p *Provider) MintRegistrationToken(
	ctx context.Context, scope velez_api.RunnerScope, target, _, accessToken string,
) (string, error) {
	endpoint, err := registrationTokenEndpoint(scope, target)
	if err != nil {
		return "", rerrors.Wrap(err, "error building github registration token endpoint")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return "", rerrors.Wrap(err, "error building github registration token request")
	}

	httpReq.Header.Set("Authorization", "token "+accessToken)
	httpReq.Header.Set("Accept", "application/vnd.github+json")

	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", rerrors.Wrap(err, "error calling github registration token endpoint")
	}
	defer common.CloseWithLog(resp.Body.Close, "github registration token response body")

	if resp.StatusCode != http.StatusCreated {
		return "", registrationTokenMintError(resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", rerrors.Wrap(err, "error reading github registration token response")
	}

	token, err := parseRegistrationTokenResponse(body)
	if err != nil {
		return "", rerrors.Wrap(err, "error parsing github registration token response")
	}

	return token, nil
}

// registrationTokenMintError maps a non-201 mint response onto an
// actionable user error: 401/403 means the submitted token was rejected
// (almost always the ephemeral registration token from GitHub's "Add
// self-hosted runner" page pasted where a PAT belongs), 404 means the
// target is gone or invisible to the token.
func registrationTokenMintError(statusCode int) error {
	switch statusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return rerrors.Wrap(user_errors.ErrGithubAccessTokenRejected)
	case http.StatusNotFound:
		return rerrors.Wrap(user_errors.ErrGithubTargetNotFound)
	default:
		return rerrors.Wrap(user_errors.ErrGithubRegistrationTokenRequestFailed, fmt.Sprintf("status: %d", statusCode))
	}
}

// RegistrationEnv sets the actions-runner image's registration env vars -
// builtin/github_runner/deployment.yaml deliberately carries them all empty
// (no descriptor file ever contains a credential), so the caller overlays
// them at deploy time instead. baseUrl is ignored for the same reason as
// MintRegistrationToken.
func (p *Provider) RegistrationEnv(
	scope velez_api.RunnerScope, target, _, runnerName, registrationToken string, labels []string,
) map[string]string {
	env := make(map[string]string, 5) //nolint:mnd

	switch scope {
	case velez_api.RunnerScope_REPO:
		env[envRunnerRepoUrl] = "https://github.com/" + target
	case velez_api.RunnerScope_ORG:
		env[envRunnerOrgUrl] = "https://github.com/" + target
	case velez_api.RunnerScope_RUNNER_SCOPE_UNSPECIFIED:
	default:
	}

	env[envRunnerToken] = registrationToken
	env[envRunnerName] = runnerName
	env[envRunnerLabels] = strings.Join(labels, ",")

	return env
}

// Register is a no-op - actions-runner self-registers from RegistrationEnv's
// env vars at container boot, there is no separate registration step.
func (p *Provider) Register(
	_ context.Context, _ container_runtime.ContainerRuntime, _, _, _, _, _ string, _ int32,
) error {
	return nil
}

// ApplyConcurrent is a no-op - actions-runner has no global job-concurrency
// setting.
func (p *Provider) ApplyConcurrent(_ context.Context, _ container_runtime.ContainerRuntime, _ string, _ int32) error {
	return nil
}

// ReadSettings returns the zero value - actions-runner has no config-file
// backed settings.
func (p *Provider) ReadSettings(
	_ context.Context, _ container_runtime.ContainerRuntime, _ string,
) (domain.GitlabRunnerSettings, error) {
	return domain.GitlabRunnerSettings{}, nil
}

// ApplySettings is a no-op - see ReadSettings.
func (p *Provider) ApplySettings(
	_ context.Context, _ container_runtime.ContainerRuntime, _ string, _ domain.GitlabRunnerSettings,
) error {
	return nil
}

// ApplyNetworkMode is a no-op - actions-runner runs jobs inside the container
// itself, so there are no job containers to put on a network.
func (p *Provider) ApplyNetworkMode(
	_ context.Context, _ container_runtime.ContainerRuntime, _, _ string,
) error {
	return nil
}

// SyncProxy is a no-op - actions-runner runs jobs inside the container itself,
// so they already inherit its proxy env.
func (p *Provider) SyncProxy(_ context.Context, _ container_runtime.ContainerRuntime, _ string) error {
	return nil
}

// Unregister is a no-op - actions-runner has no separate registration step
// to undo (see Register).
func (p *Provider) Unregister(_ context.Context, _ container_runtime.ContainerRuntime, _ string) error {
	return nil
}

// registrationTokenEndpoint builds the GitHub REST endpoint that mints a
// short-lived runner registration token.
func registrationTokenEndpoint(scope velez_api.RunnerScope, target string) (string, error) {
	switch scope {
	case velez_api.RunnerScope_REPO:
		return githubApiBaseUrl + "/repos/" + target + "/actions/runners/registration-token", nil
	case velez_api.RunnerScope_ORG:
		return githubApiBaseUrl + "/orgs/" + target + "/actions/runners/registration-token", nil
	case velez_api.RunnerScope_RUNNER_SCOPE_UNSPECIFIED:
		return "", rerrors.Wrap(user_errors.ErrRunnerScopeUnspecified)
	default:
		return "", rerrors.Wrap(user_errors.ErrRunnerScopeUnspecified)
	}
}

type registrationTokenResponse struct {
	Token string `json:"token"`
}

// parseRegistrationTokenResponse decodes GitHub's registration-token
// response body. Never called with an unbounded/untrusted-size body folded
// into an error message - a decode failure or a missing token only ever
// surfaces a sentinel, never the body content.
func parseRegistrationTokenResponse(body []byte) (string, error) {
	var parsed registrationTokenResponse

	err := json.Unmarshal(body, &parsed)
	if err != nil {
		return "", rerrors.Wrap(err, "error decoding github registration token response")
	}

	if parsed.Token == "" {
		return "", rerrors.Wrap(user_errors.ErrGithubRegistrationTokenMissing)
	}

	return parsed.Token, nil
}
