package service_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (impl *Impl) ListOnboardingCandidates(
	ctx context.Context, _ *velez_api.ListOnboardingCandidates_Request,
) (*velez_api.ListOnboardingCandidates_Response, error) {
	candidates, err := impl.onboarding.ListOnboardingCandidates(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &velez_api.ListOnboardingCandidates_Response{Candidates: candidates}, nil
}
