package jobs

import (
	"context"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
)

const (
	DiscoverOnboardingCandidatesAction = "discover_onboarding_candidates"
	OnboardingDiscoveryTimeout         = 15 * time.Second
)

type DiscoverOnboardingCandidatesPayload struct {
	NodeName   string                                  `json:"node_name"`
	Candidates []container_manager.OnboardingCandidate `json:"candidates,omitempty"`
}

type OnboardingScanner interface {
	Scan(ctx context.Context, nodeName string) ([]container_manager.OnboardingCandidate, error)
}

type discoverOnboardingCandidatesHandler struct {
	scanner OnboardingScanner
}

func NewDiscoverOnboardingCandidatesHandler(scanner OnboardingScanner) TaskHandler {
	return &discoverOnboardingCandidatesHandler{scanner: scanner}
}

func (h *discoverOnboardingCandidatesHandler) Action() string {
	return DiscoverOnboardingCandidatesAction
}

func (h *discoverOnboardingCandidatesHandler) NewContext() TaskContext {
	return &DiscoverOnboardingCandidatesPayload{}
}

func (h *discoverOnboardingCandidatesHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*DiscoverOnboardingCandidatesPayload)
	if !ok {
		panic("discover_onboarding_candidates: mismatched TaskContext")
	}

	job := &discoverOnboardingCandidatesJob{scanner: h.scanner, payload: payload}

	return []NamedJob{{Name: DiscoverOnboardingCandidatesAction, Job: job}}
}

type discoverOnboardingCandidatesJob struct {
	scanner OnboardingScanner
	payload *DiscoverOnboardingCandidatesPayload
}

func (j *discoverOnboardingCandidatesJob) Do(ctx context.Context) error {
	// Keep the worker's context alive so it can checkpoint a timed-out scan.
	scanCtx, cancel := context.WithTimeout(ctx, OnboardingDiscoveryTimeout)
	defer cancel()

	candidates, err := j.scanner.Scan(scanCtx, j.payload.NodeName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.Candidates = candidates

	return nil
}
