package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrRedisEndpointInvalid = rerrors.New(
		"redis endpoint must be host:port with a valid port", codes.InvalidArgument,
	)
	ErrRedisMasterOutputInvalid = rerrors.New(
		"sentinel master response must contain address and port", codes.FailedPrecondition,
	)
	ErrRedisRequestRequired = rerrors.NewUserError(
		"Redis request and instance name are required", codes.InvalidArgument,
	)
	ErrRedisInstanceNotFound = rerrors.NewUserError(
		"Redis instance not found", codes.NotFound,
	)
	ErrRedisInstanceAlreadyExists = rerrors.NewUserError(
		"Redis instance already exists", codes.AlreadyExists,
	)
	ErrRedisSourceRequired = rerrors.NewUserError(
		"target_name or source_master_endpoint is required to add a Redis node", codes.InvalidArgument,
	)
	ErrRedisSameNode = rerrors.NewUserError(
		"new Redis node name must differ from the target instance", codes.InvalidArgument,
	)
	ErrRedisMasterUnreachable = rerrors.NewUserError(
		"source Redis master is unreachable or rejected credentials from the new node", codes.FailedPrecondition,
	)
	ErrRedisLoginFailed = rerrors.NewUserError(
		"Redis rejected the supplied credentials — check the password before onboarding", codes.PermissionDenied,
	)
	ErrRedisPasswordNotFound = rerrors.NewUserError(
		"Redis admin password is not available in secrets storage or container env", codes.FailedPrecondition,
	)
	ErrRedisMasterPasswordRequired = rerrors.NewUserError(
		"source Redis master password is required to attach a replica", codes.InvalidArgument,
	)
	ErrRedisSentinelQuorum = rerrors.NewUserError(
		"Redis Sentinels did not reach quorum before timeout", codes.DeadlineExceeded,
	)
	ErrRedisOnboardAofFailed = rerrors.NewUserError(
		"could not enable Redis AOF before recreating the container — data is unchanged", codes.FailedPrecondition,
	)
	ErrRedisNotReady = rerrors.NewUserError(
		"Redis instance did not become ready before timeout", codes.DeadlineExceeded,
	)
)
