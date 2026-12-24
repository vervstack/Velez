package webserveraas

import (
	"context"
	"regexp"
	"sync"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

var webServerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,31}$`)

type Service struct {
	dataStorage  storage.Storage
	cronService  service.CronJobsService
	dnsInstances DnsInstanceLookup
	jobsEngine   jobs.Engine
	runtimes     container_runtime.RuntimeResolver
	adoptionMu   sync.Mutex
	pending      map[string]*velez_api.OnboardWebServerTaskPayload
}

func New(
	dataStorage storage.Storage, jobsEngine jobs.Engine, runtimes container_runtime.RuntimeResolver,
	cronService service.CronJobsService,
) *Service {
	return &Service{
		dataStorage: dataStorage, jobsEngine: jobsEngine, runtimes: runtimes, cronService: cronService,
		pending: make(map[string]*velez_api.OnboardWebServerTaskPayload),
	}
}

func (s *Service) CreateInstance(ctx context.Context, req *velez_api.CreateWebServer_Request) error {
	name := req.GetName()
	if !webServerNamePattern.MatchString(name) {
		return rerrors.Wrap(user_errors.ErrWebServerInvalidName)
	}

	httpPort := uint32(domain.WebServerHTTPPort)
	if req.HttpPort != nil {
		httpPort = req.GetHttpPort()
	}

	httpsPort := uint32(domain.WebServerHTTPSPort)
	if req.HttpsPort != nil {
		httpsPort = req.GetHttpsPort()
	}

	if httpPort == 0 || httpPort > domain.WebServerMaxPort ||
		httpsPort == 0 || httpsPort > domain.WebServerMaxPort || httpPort == httpsPort {
		return rerrors.Wrap(user_errors.ErrWebServerInvalidPort)
	}

	_, err := s.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving WebServer environment")
	}

	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	if s.pending[name] != nil {
		return rerrors.Wrap(user_errors.ErrWebServerExists)
	}

	err = s.checkNameAvailable(ctx, name, jobs.OnboardWebServerAction)
	if err != nil {
		return rerrors.Wrap(err)
	}

	payload := &velez_api.CreateWebServerTaskPayload{Request: req}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, name, jobs.CreateWebServerAction, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing WebServer create task")
	}

	return nil
}

func (s *Service) DropInstance(ctx context.Context, name string) (bool, error) {
	instance, err := s.GetInstance(ctx, name)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if instance.IsAdoptionPending {
		if s.cancelPending(instance) {
			return false, nil
		}

		return false, rerrors.Wrap(user_errors.ErrWebServerAdoptionNotPending)
	}

	payload := &velez_api.DropWebServerTaskPayload{
		Name: name, Environment: instance.Environment, IsBound: instance.IsBound,
	}
	if instance.IsAdopted {
		payload.AdoptedContainerId = instance.ContainerId
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, name, jobs.DropWebServerAction, payload)
	if err != nil {
		return false, rerrors.Wrap(err, "error enqueuing WebServer drop task")
	}

	return true, nil
}
