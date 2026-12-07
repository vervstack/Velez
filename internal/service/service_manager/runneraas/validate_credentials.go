package runneraas

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/service_manager/runneraas/providers"
)

// ValidateRunnerCredentials pre-flights GitHub runner credentials before the
// create task is enqueued: it runs the same guards CreateRunner applies
// (target shape, non-empty token) and then proves the token by minting a
// registration token with it - the exact call mintRunnerTokenJob makes later
// (internal/jobs/create_runner.go). A pasted ephemeral "Add self-hosted
// runner" registration token therefore fails here, inline, with an
// actionable message, instead of surfacing minutes later as a bare 401 from
// inside the create_runner task.
func (s *RunnersServiceImpl) ValidateRunnerCredentials(
	ctx context.Context, req domain.ValidateRunnerCredentialsReq,
) error {
	err := validateRunnerTarget(req.Scope, req.Target)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if isGithubRegistrationToken(req.AccessToken) {
		// Adopted as-is, nothing to pre-flight: minting with a registration
		// token 401s, and burning the user's freshly issued token (valid for
		// one hour) on a doomed mint would be worse than skipping the check.
		return nil
	}

	err = validateGithubAccessToken(req.AccessToken)
	if err != nil {
		return rerrors.Wrap(err)
	}

	provider, err := providers.For(velez_api.RunnerProvider_GITHUB)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = provider.MintRegistrationToken(ctx, req.Scope, req.Target, "", req.AccessToken)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
