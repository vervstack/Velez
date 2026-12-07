package webserveraas

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

func (s *Service) OnboardInstance(
	ctx context.Context, req *velez_api.OnboardWebServer_Request,
) (*velez_api.OnboardWebServer_Response, error) {
	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	err := probes.Validate(req.GetLivenessProbe())
	if err != nil {
		return nil, rerrors.Wrap(user_errors.New(err.Error()))
	}

	err = probes.Validate(req.GetReadinessProbe())
	if err != nil {
		return nil, rerrors.Wrap(user_errors.New(err.Error()))
	}

	containerName := req.GetContainerName()
	name := req.GetName()

	if name == "" {
		name = containerName
	}

	if !webServerNamePattern.MatchString(name) {
		return nil, rerrors.Wrap(user_errors.ErrWebServerInvalidName)
	}

	environment, err := environments.Resolve(ctx, s.dataStorage.Environments(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving WebServer environment")
	}

	runtime, err := s.runtimes.Runtime(ctx, environment.Name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	info, found, err := runtime.InspectAny(ctx, containerName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !found || strings.TrimPrefix(info.Name, "/") != containerName {
		return nil, rerrors.Wrap(user_errors.ErrRegisterContainerNotFound, containerName)
	}

	err = jobs.ValidateWebServerSource(info)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = s.checkNameAvailable(ctx, name, jobs.CreateWebServerAction, jobs.OnboardWebServerAction)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	// The map only holds requests waiting for the user to authorize a restart.
	for pendingName, pending := range s.pending {
		if pendingName == name || (pending.GetContainerId() == info.ID && pending.GetEnvironment() == environment.Name) {
			return nil, rerrors.Wrap(user_errors.ErrWebServerExists)
		}
	}

	payload := &velez_api.OnboardWebServerTaskPayload{
		Name: name, ContainerName: containerName, ContainerId: info.ID, Environment: environment.Name,
		LivenessProbe: req.GetLivenessProbe(), ReadinessProbe: req.GetReadinessProbe(),
	}

	response := &velez_api.OnboardWebServer_Response{Name: name}
	if !req.GetRestartNow() && !s.dataStorage.IsStatefull() {
		s.pending[name] = payload

		return response, nil
	}

	err = s.enqueueAdoption(ctx, payload)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response.EntityId = name
	response.Action = jobs.OnboardWebServerAction

	return response, nil
}

func (s *Service) ApplyOnboarding(ctx context.Context, name string) error {
	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	payload, found := s.pending[name]
	if !found {
		return rerrors.Wrap(user_errors.ErrWebServerAdoptionNotPending)
	}

	err := s.checkNameAvailable(ctx, name, jobs.CreateWebServerAction, jobs.OnboardWebServerAction)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = s.enqueueAdoption(ctx, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	delete(s.pending, name)

	return nil
}

func (s *Service) enqueueAdoption(ctx context.Context, payload *velez_api.OnboardWebServerTaskPayload) error {
	_, err := s.jobsEngine.EnqueueReplacing(ctx, payload.GetName(), jobs.OnboardWebServerAction, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing WebServer adoption")
	}

	return nil
}

func (s *Service) checkNameAvailable(ctx context.Context, name string, actions ...string) error {
	_, err := s.dataStorage.Services().GetByName(ctx, name)
	if err == nil {
		return rerrors.Wrap(user_errors.ErrWebServerExists)
	}

	if !rerrors.Is(err, user_errors.ErrStorageNotFound) {
		return rerrors.Wrap(err, "error checking WebServer service name")
	}

	for _, action := range actions {
		task, taskErr := s.jobsEngine.Latest(ctx, name, action)
		if taskErr != nil {
			return rerrors.Wrap(taskErr)
		}

		isInFlight := task.V.Status == tasks_queries.VelezTaskStatusPENDING ||
			task.V.Status == tasks_queries.VelezTaskStatusRUNNING
		if task.Valid && isInFlight {
			return rerrors.Wrap(user_errors.ErrWebServerExists)
		}
	}

	return nil
}

func (s *Service) pendingRefs(ctx context.Context, name string) ([]instanceRef, error) {
	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	var refs []instanceRef

	for pendingName, pending := range s.pending {
		if name != "" && name != pendingName {
			continue
		}

		runtime, err := s.runtimes.Runtime(ctx, pending.GetEnvironment())
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		refs = append(refs, instanceRef{
			name: pendingName, environment: pending.GetEnvironment(), containerRef: pending.GetContainerId(),
			runtime: runtime, isPending: true,
		})
	}

	return refs, nil
}

func (s *Service) cancelPending(instance domain.WebServer) bool {
	s.adoptionMu.Lock()
	defer s.adoptionMu.Unlock()

	if !instance.IsAdoptionPending || s.pending[instance.Name] == nil {
		return false
	}

	delete(s.pending, instance.Name)

	return true
}
