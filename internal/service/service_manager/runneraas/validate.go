package runneraas

import (
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// validateRunnerTarget is a pure, table-tested check of the RunnerScope/
// target combination the request carries - REPO requires at least one "/"
// with a non-empty segment on both sides ("owner/repo" for GitHub, and a
// GitLab nested "group/subgroup/project" path is equally valid), ORG
// requires a bare name with no slash. ORG doesn't allow a nested path today
// (a GitLab nested group as an ORG target) - out of scope for now.
func validateRunnerTarget(scope velez_api.RunnerScope, target string) error {
	if target == "" {
		return rerrors.Wrap(user_errors.ErrRunnerTargetEmpty)
	}

	switch scope {
	case velez_api.RunnerScope_REPO:
		owner, repo, found := strings.Cut(target, "/")
		if !found || owner == "" || repo == "" {
			return rerrors.Wrap(user_errors.ErrRunnerTargetInvalidRepoFormat)
		}

		return nil
	case velez_api.RunnerScope_ORG:
		if strings.Contains(target, "/") {
			return rerrors.Wrap(user_errors.ErrRunnerTargetInvalidOrgFormat)
		}

		return nil
	case velez_api.RunnerScope_RUNNER_SCOPE_UNSPECIFIED:
		return rerrors.Wrap(user_errors.ErrRunnerScopeUnspecified)
	default:
		return rerrors.Wrap(user_errors.ErrRunnerScopeUnspecified)
	}
}

const (
	gitlabLegacyRegistrationTokenPrefix = "GR1348941"
	gitlabRunnerAuthTokenPrefix         = "glrt-"
)

// validateGitlabAccessToken rejects a legacy runner registration token. A
// personal access token and a runner authentication token (glrt-) are both
// accepted - self-managed instances may use custom personal access token
// prefixes.
func validateGitlabAccessToken(token string) error {
	if token == "" {
		return rerrors.Wrap(user_errors.ErrGitlabAccessTokenEmpty)
	}

	if strings.HasPrefix(token, gitlabLegacyRegistrationTokenPrefix) {
		return rerrors.Wrap(user_errors.ErrGitlabLegacyRegistrationToken)
	}

	return nil
}

func isGitlabRunnerAuthToken(token string) bool {
	return strings.HasPrefix(token, gitlabRunnerAuthTokenPrefix)
}

// githubPatPrefixes are the token shapes GitHub issues for personal access
// (classic ghp_, fine-grained github_pat_) and OAuth apps (gho_/ghu_/ghs_/
// ghr_, also valid for minting). Anything else pasted into access_token -
// practically always the 29-char uppercase ephemeral registration token from
// the "Add self-hosted runner" page (AAD2...) - is treated as a registration
// token and adopted as-is, never minted with.
var githubPatPrefixes = []string{"ghp_", "github_pat_", "gho_", "ghu_", "ghs_", "ghr_"}

// isGithubRegistrationToken reports whether token is NOT PAT-shaped and
// therefore is adopted as an ephemeral runner registration token.
func isGithubRegistrationToken(token string) bool {
	if token == "" {
		return false
	}

	for _, prefix := range githubPatPrefixes {
		if strings.HasPrefix(token, prefix) {
			return false
		}
	}

	return true
}

// validateGithubAccessToken rejects an empty GitHub access token. A non-empty
// token is either PAT-shaped - proven by minting a registration token with
// it, see RunnersServiceImpl.ValidateRunnerCredentials - or registration-
// token-shaped and adopted as-is, see isGithubRegistrationToken.
func validateGithubAccessToken(token string) error {
	if token == "" {
		return rerrors.Wrap(user_errors.ErrGithubAccessTokenEmpty)
	}

	return nil
}

// validateDockerSocketAddress checks a request's docker_socket_address.
// Empty is fine - it means fallback to the default host socket grant. A
// non-empty value must be tcp:// - unix:// and bare filesystem paths are
// rejected so a caller can never hand Velez a bind-mount source that could
// be pointed at Velez's own host socket.
func validateDockerSocketAddress(addr string) error {
	if addr == "" {
		return nil
	}

	if !strings.HasPrefix(addr, "tcp://") {
		return rerrors.Wrap(user_errors.ErrRunnerDockerSocketAddressInvalid)
	}

	return nil
}

// validateBuildkitRunner rejects a runner BuildKit cannot serve: buildkitd runs
// inside the runner's DinD daemon, so the runner has to be a GitLab runner with a
// DinD (not the host socket, not a remote docker_socket_address).
func validateBuildkitRunner(provider velez_api.RunnerProvider, isDindSet bool) error {
	if provider != velez_api.RunnerProvider_GITLAB || !isDindSet {
		return rerrors.Wrap(user_errors.ErrRunnerBuildkitRequiresDind)
	}

	return nil
}

// validateDockerSource enforces that exactly one of dindName and
// dockerSocketAddress is set.
func validateDockerSource(dindName, dockerSocketAddress string) error {
	isDindSet := dindName != ""
	isSocketSet := dockerSocketAddress != ""

	if isDindSet && isSocketSet {
		return rerrors.Wrap(user_errors.ErrRunnerDockerSourceAmbiguous)
	}

	if !isDindSet && !isSocketSet {
		return rerrors.Wrap(user_errors.ErrRunnerDockerSourceRequired)
	}

	return nil
}
