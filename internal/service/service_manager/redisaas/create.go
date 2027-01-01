package redisaas

import (
	"context"
	"strings"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *Service) CreateInstance(
	ctx context.Context, req *velez_api.CreateRedisInstance_Request,
) (*velez_api.CreateRedisInstance_Response, error) {
	serviceName, err := s.enqueueCreate(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.CreateRedisInstance_Response{
		EntityId: serviceName,
		Action:   jobs.CreateRedisInstanceAction,
	}

	return resp, nil
}

func (s *Service) EnsureInstance(
	ctx context.Context, req *velez_api.CreateRedisInstance_Request,
) (*velez_api.CreateRedisInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	serviceName, err := domain.RedisServiceName(req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	existing, findErr := s.findInstance(ctx, serviceName)
	if findErr == nil && existing.name == serviceName {
		resp := &velez_api.CreateRedisInstance_Response{
			EntityId: serviceName,
			Action:   jobs.CreateRedisInstanceAction,
		}

		return resp, nil
	}

	resp, createErr := s.CreateInstance(ctx, req)
	if createErr != nil {
		return nil, rerrors.Wrap(createErr)
	}

	return resp, nil
}

func (s *Service) enqueueCreate(
	ctx context.Context, req *velez_api.CreateRedisInstance_Request,
) (string, error) {
	if req == nil {
		return "", rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	bare, err := domain.RedisBareName(req.GetName())
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = user_errors.ValidatePublishedPort(req.IsPortPublished, req.Port)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	serviceName := labels.RedisNamePrefix + bare

	err = s.ensureNameFree(ctx, serviceName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	envName := req.GetEnvironment()
	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	reqCopy, ok := proto.Clone(req).(*velez_api.CreateRedisInstance_Request)
	if !ok {
		return "", rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	reqCopy.Name = bare
	reqCopy.Environment = &envName

	payload := &velez_api.CreateRedisInstanceTaskPayload{Request: reqCopy}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, jobs.CreateRedisInstanceAction, payload)
	if err != nil {
		return "", rerrors.Wrap(err, "error enqueuing create redis instance task")
	}

	return serviceName, nil
}

func (s *Service) AddNode(
	ctx context.Context, req *velez_api.AddRedisNode_Request,
) (*velez_api.AddRedisNode_Response, error) {
	newBare, group, envName, targetBare, err := s.validateAddNode(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	newServiceName := labels.RedisNamePrefix + newBare

	err = s.ensureNameFree(ctx, newServiceName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	pendingOwner, err := s.storePendingSourcePassword(ctx, req, targetBare, newBare)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	payload, payloadErr := buildAddRedisNodePayload(req, newBare, envName, targetBare, group, pendingOwner)
	if payloadErr != nil {
		return nil, rerrors.Wrap(payloadErr)
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, newServiceName, jobs.AddRedisNodeAction, payload)
	if err != nil {
		s.deletePendingSourceQuietly(ctx, pendingOwner)

		return nil, rerrors.Wrap(err, "error enqueuing add redis node task")
	}

	resp := &velez_api.AddRedisNode_Response{
		EntityId: newServiceName,
		Action:   jobs.AddRedisNodeAction,
	}

	return resp, nil
}

func (s *Service) DropInstance(ctx context.Context, name string) (*velez_api.DropRedisInstance_Response, error) {
	if strings.TrimSpace(name) == "" {
		return nil, rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	serviceName, err := domain.RedisServiceName(name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	_, envName, findErr := s.findNodeService(ctx, serviceName)
	if findErr != nil {
		return nil, rerrors.Wrap(findErr)
	}

	payload := &velez_api.DropRedisInstanceTaskPayload{
		Name:        serviceName,
		Environment: envName,
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, serviceName, jobs.DropRedisInstanceAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueuing drop redis instance task")
	}

	resp := &velez_api.DropRedisInstance_Response{
		EntityId: serviceName,
		Action:   jobs.DropRedisInstanceAction,
	}

	return resp, nil
}

func (s *Service) validateAddNode(
	ctx context.Context, req *velez_api.AddRedisNode_Request,
) (newBare, group, envName, targetBare string, err error) {
	if req == nil {
		return "", "", "", "", rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	newBare, err = domain.RedisBareName(req.GetName())
	if err != nil {
		return "", "", "", "", rerrors.Wrap(err)
	}

	err = user_errors.ValidatePublishedPort(req.IsPortPublished, req.Port)
	if err != nil {
		return "", "", "", "", rerrors.Wrap(err)
	}

	targetRaw := strings.TrimSpace(req.GetTargetName())
	sourceEndpoint := strings.TrimSpace(req.GetSourceMasterEndpoint())

	if targetRaw == "" && sourceEndpoint == "" {
		return "", "", "", "", rerrors.Wrap(user_errors.ErrRedisSourceRequired)
	}

	if sourceEndpoint != "" {
		_, _, parseErr := domain.ParseRedisHostPort(sourceEndpoint)
		if parseErr != nil {
			return "", "", "", "", rerrors.Wrap(parseErr)
		}
	}

	envName = req.GetEnvironment()

	if targetRaw != "" {
		targetBare, err = domain.RedisBareName(targetRaw)
		if err != nil {
			return "", "", "", "", rerrors.Wrap(err)
		}

		if targetBare == newBare {
			return "", "", "", "", rerrors.Wrap(user_errors.ErrRedisSameNode)
		}

		targetRef, findErr := s.findInstance(ctx, targetBare)
		if findErr != nil {
			return "", "", "", "", rerrors.Wrap(user_errors.ErrRedisInstanceNotFound)
		}

		group = targetRef.group
		if envName == "" {
			envName = targetRef.environment
		}
	}

	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	return newBare, group, envName, targetBare, nil
}

func (s *Service) storePendingSourcePassword(
	ctx context.Context, req *velez_api.AddRedisNode_Request, targetBare, newBare string,
) (string, error) {
	if req.GetSourcePassword() == "" {
		return "", nil
	}

	pendingOwner := targetBare
	if pendingOwner == "" {
		pendingOwner = newBare
	}

	err := s.secrets.Put(ctx, domain.RedisPendingPasswordSecretRef(pendingOwner), req.GetSourcePassword())
	if err != nil {
		return "", rerrors.Wrap(err, "error storing pending redis source password")
	}

	return pendingOwner, nil
}

func (s *Service) deletePendingSourceQuietly(ctx context.Context, pendingOwner string) {
	if pendingOwner == "" {
		return
	}

	delErr := s.secrets.Delete(ctx, domain.RedisPendingPasswordSecretRef(pendingOwner))
	if delErr != nil && !rerrors.Is(delErr, user_errors.ErrSecretNotFound) {
		log.Ctx(ctx).Warn().Err(delErr).Msg("error cleaning pending redis source password after enqueue failure")
	}
}

func (s *Service) ensureNameFree(ctx context.Context, serviceName string) error {
	refs, discErr := s.discoverInstances(ctx)
	if discErr != nil {
		return rerrors.Wrap(discErr)
	}

	for _, ref := range refs {
		if ref.name == serviceName {
			return rerrors.Wrap(user_errors.ErrRedisInstanceAlreadyExists)
		}
	}

	return nil
}

func buildAddRedisNodePayload(
	req *velez_api.AddRedisNode_Request,
	newBare, envName, targetBare, group, pendingOwner string,
) (*velez_api.AddRedisNodeTaskPayload, error) {
	reqCopy, ok := proto.Clone(req).(*velez_api.AddRedisNode_Request)
	if !ok {
		return nil, rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	// SourcePassword is already stored in secrets.Store under PendingSecretOwner; never persist it in task JSON.
	reqCopy.SourcePassword = nil
	reqCopy.Name = newBare
	reqCopy.Environment = &envName

	if targetBare != "" {
		reqCopy.TargetName = &targetBare
	}

	return &velez_api.AddRedisNodeTaskPayload{
		Request:            reqCopy,
		Group:              group,
		PendingSecretOwner: pendingOwner,
		Environment:        envName,
	}, nil
}
