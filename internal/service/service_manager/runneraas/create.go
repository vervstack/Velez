package runneraas

import (
	"context"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/service_manager/runneraas/providers"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// CreateRunner validates the request, obtains the GitLab runner authentication
// token (mints a runner from a personal access token, or verifies and adopts a
// supplied glrt- token, so the access token never reaches the persisted task
// payload), then enqueues the multi-step create_runner task (mint/store the GitHub
// registration token, deploy the runner container, wait for it, register the
// velez.runners row -
// internal/jobs/create_runner.go) and returns immediately - mirrors
// registryaas.CreateRegistryInstance: creating a runner means deploying a
// container through the ordinary (asynchronous) CreateNewDeploy/deploy
// watcher path, not something a single service-layer call can do by itself.
// Callers watch progress through TasksApi.WatchTask(req.Name,
// jobs.CreateRunnerAction) and refetch ListRunners once the task reaches
// DONE.
func (s *RunnersServiceImpl) CreateRunner(ctx context.Context, req domain.CreateRunnerReq) error {
	err := domain.ValidateInstanceName(req.Name)
	if err != nil {
		return rerrors.Wrap(err, "error validating runner name")
	}

	err = validateRunnerTarget(req.Scope, req.Target)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if req.Provider == velez_api.RunnerProvider_GITLAB {
		err = validateGitlabAccessToken(req.AccessToken)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	if req.Provider == velez_api.RunnerProvider_GITHUB {
		err = validateGithubAccessToken(req.AccessToken)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	if req.IsBuildkitEnabled {
		err = validateBuildkitRunner(req.Provider, req.DindName != "")
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	err = validateDockerSource(req.DindName, req.DockerSocketAddress)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = validateDockerSocketAddress(req.DockerSocketAddress)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if req.DindName != "" {
		err = s.ensureDindExists(ctx, req.DindName)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	isGitlab := req.Provider == velez_api.RunnerProvider_GITLAB
	instanceName := jobs.RunnerInstanceName(req.Provider, req.Name)

	var created providers.CreatedRunner

	payloadReq := req
	isAdopted := isGitlab && isGitlabRunnerAuthToken(req.AccessToken)
	adoptedToken := githubAdoptedRegistrationToken(req)

	if adoptedToken != "" {
		payloadReq.AccessToken = ""
	}

	if isGitlab {
		if isAdopted {
			created, err = s.adoptGitlabRunner(ctx, req, instanceName)
		} else {
			created, err = s.mintGitlabRunner(ctx, req, instanceName)
		}

		if err != nil {
			return rerrors.Wrap(err)
		}

		payloadReq.AccessToken = ""
	}

	initialContext := &velez_api.CreateRunnerTaskPayload{
		Request: runnerRequestToPb(payloadReq),
	}

	if isGitlab {
		initialContext.SetRegistrationToken(created.Token)
		initialContext.SetGitlabRunnerId(created.Id)
	}

	if adoptedToken != "" {
		initialContext.SetRegistrationToken(adoptedToken)
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, req.Name, jobs.CreateRunnerAction, initialContext)
	if err != nil {
		if isAdopted {
			s.deleteRunnerSecret(ctx, req, instanceName)
		} else if isGitlab {
			s.dropMintedGitlabRunner(ctx, req, instanceName, created.Token)
		}

		return rerrors.Wrap(err, "error enqueuing create runner task")
	}

	return nil
}

func (s *RunnersServiceImpl) mintGitlabRunner(
	ctx context.Context, req domain.CreateRunnerReq, instanceName string,
) (providers.CreatedRunner, error) {
	createReq := providers.CreateRunnerReq{
		BaseUrl:             req.BaseUrl,
		PersonalAccessToken: req.AccessToken,
		Scope:               req.Scope,
		Target:              req.Target,
		Description:         instanceName,
		Labels:              req.Labels,
	}

	created, err := s.gitlabSeeder.CreateRunner(ctx, createReq)
	if err != nil {
		return providers.CreatedRunner{}, rerrors.Wrap(err, "error creating gitlab runner")
	}

	err = s.secrets.Put(ctx, domain.RunnerRegistrationTokenSecretRef(instanceName), created.Token)
	if err != nil {
		s.dropMintedGitlabRunner(ctx, req, instanceName, created.Token)

		return providers.CreatedRunner{}, rerrors.Wrap(err, "error storing runner registration token")
	}

	return created, nil
}

func (s *RunnersServiceImpl) adoptGitlabRunner(
	ctx context.Context, req domain.CreateRunnerReq, instanceName string,
) (providers.CreatedRunner, error) {
	created, err := s.gitlabSeeder.VerifyRunnerToken(ctx, req.BaseUrl, req.AccessToken)
	if err != nil {
		return providers.CreatedRunner{}, rerrors.Wrap(err, "error verifying gitlab runner token")
	}

	err = s.secrets.Put(ctx, domain.RunnerRegistrationTokenSecretRef(instanceName), created.Token)
	if err != nil {
		return providers.CreatedRunner{}, rerrors.Wrap(err, "error storing runner registration token")
	}

	return created, nil
}

func (s *RunnersServiceImpl) dropMintedGitlabRunner(
	ctx context.Context, req domain.CreateRunnerReq, instanceName, runnerToken string,
) {
	err := s.gitlabSeeder.DeleteRunnerByToken(ctx, req.BaseUrl, runnerToken)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("runner", req.Name).Msg("error cleaning up minted gitlab runner")
	}

	s.deleteRunnerSecret(ctx, req, instanceName)
}

func (s *RunnersServiceImpl) deleteRunnerSecret(ctx context.Context, req domain.CreateRunnerReq, instanceName string) {
	err := s.secrets.Delete(ctx, domain.RunnerRegistrationTokenSecretRef(instanceName))
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("runner", req.Name).Msg("error cleaning up gitlab runner secret")
	}
}

func (s *RunnersServiceImpl) ensureDindExists(ctx context.Context, dindName string) error {
	_, err := s.findDindServiceId(ctx, dindName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// findDindServiceId resolves a DinD name to its service id, user_errors.ErrDindNotFound
// when no such service or no dind_instances row exists.
func (s *RunnersServiceImpl) findDindServiceId(ctx context.Context, dindName string) (int64, error) {
	svc, err := s.dataStorage.Services().GetByName(ctx, dindName)
	if err != nil {
		if rerrors.Is(err, user_errors.ErrStorageNotFound) {
			return 0, rerrors.Wrap(user_errors.ErrDindNotFound)
		}

		return 0, rerrors.Wrap(err, "error getting dind service")
	}

	_, err = s.dataStorage.DindInstances().GetDindInstanceByServiceId(ctx, svc.ID)
	if err != nil {
		if rerrors.Is(err, user_errors.ErrStorageNotFound) {
			return 0, rerrors.Wrap(user_errors.ErrDindNotFound)
		}

		return 0, rerrors.Wrap(err, "error getting dind instance")
	}

	return svc.ID, nil
}

// runnerRequestToPb converts the domain request into the wire request the
// create_runner task persists as its own context -
// internal/jobs/create_runner.go reads request fields straight off
// *velez_api.CreateRunner_Request, so the task payload carries the proto
// message rather than a second, parallel domain-shaped copy. The
// provider_config oneof is rebuilt from req.Provider/AccessToken/BaseUrl/Concurrent,
// which the transport layer already resolved out of the wire oneof once.
func runnerRequestToPb(req domain.CreateRunnerReq) *velez_api.CreateRunner_Request {
	pbReq := &velez_api.CreateRunner_Request{
		Name:   req.Name,
		Scope:  req.Scope,
		Target: req.Target,
		Labels: req.Labels,

		IsBuildkitEnabled: req.IsBuildkitEnabled,
	}

	if req.Environment != "" {
		pbReq.Environment = &req.Environment
	}

	if req.DockerSocketAddress != "" {
		pbReq.DockerSocketAddress = &req.DockerSocketAddress
	}

	if req.DindName != "" {
		pbReq.DindName = &req.DindName
	}

	switch req.Provider {
	case velez_api.RunnerProvider_GITLAB:
		pbReq.ProviderConfig = &velez_api.CreateRunner_Request_Gitlab{
			Gitlab: &velez_api.GitlabConfig{
				AccessToken: req.AccessToken,
				BaseUrl:     &req.BaseUrl,
				Concurrent:  &req.Concurrent,
			},
		}
	default:
		pbReq.ProviderConfig = &velez_api.CreateRunner_Request_Github{
			Github: &velez_api.GithubConfig{
				AccessToken: req.AccessToken,
			},
		}
	}

	return pbReq
}

// githubAdoptedRegistrationToken returns the access token when the request is
// a GitHub runner whose token is NOT PAT-shaped - practically always the
// ephemeral registration token from the "Add self-hosted runner" page - and
// therefore adopted as-is instead of minted with. The token is seeded as the
// task's registration token so mintRunnerTokenJob skips minting and stores
// it via RunnerRegistrationTokenSecretRef, exactly like a resumed task; it
// expires an hour after issue (see GithubConfig.access_token's proto
// comment). The service stores nothing here - the task does - so an enqueue
// failure needs no cleanup.
func githubAdoptedRegistrationToken(req domain.CreateRunnerReq) string {
	if req.Provider != velez_api.RunnerProvider_GITHUB || !isGithubRegistrationToken(req.AccessToken) {
		return ""
	}

	return req.AccessToken
}
