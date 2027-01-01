package user_errors

import (
	"strconv"

	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrClickhouseRequestRequired = rerrors.NewUserError(
		"ClickHouse request and instance name are required", codes.InvalidArgument,
	)
	ErrClickhouseNameInvalid = rerrors.NewUserError(
		"ClickHouse name must match ^[a-z0-9][a-z0-9_-]{1,31}$ after removing clickhouse_ prefix",
		codes.InvalidArgument,
	)
	ErrClickhouseAdminUserInvalid = rerrors.NewUserError(
		"ClickHouse admin username must start with a letter or underscore and contain only letters, digits, underscores",
		codes.InvalidArgument,
	)
	ErrClickhouseDatabaseInvalid = rerrors.NewUserError(
		"ClickHouse database name must contain only letters, digits and underscores", codes.InvalidArgument,
	)
	ErrClickhouseDatabaseSystem = rerrors.NewUserError(
		"cannot create or drop a system ClickHouse database", codes.InvalidArgument,
	)
	ErrClickhouseInstanceNotFound = rerrors.NewUserError(
		"ClickHouse instance not found", codes.NotFound,
	)
	ErrClickhouseCredentialsNotFound = rerrors.NewUserError(
		"ClickHouse admin password not found for this instance", codes.NotFound,
	)
	ErrClickhouseCredentialsInvalid = rerrors.NewUserError(
		"ClickHouse rejected the provided admin username or password", codes.PermissionDenied,
	)
	ErrClickhouseCredentialsRequired = rerrors.NewUserError(
		"ClickHouse admin password is required for this container and could not be prefilled from env", codes.InvalidArgument,
	)
	ErrClickhouseRoleInvalid = rerrors.NewUserError(
		"ClickHouse node role must be replica or shard", codes.InvalidArgument,
	)
	ErrClickhouseTargetRequired = rerrors.NewUserError(
		"ClickHouse target_name or source_http_url is required to add a node", codes.InvalidArgument,
	)
	ErrClickhouseSourceURLInvalid = rerrors.NewUserError(
		"source_http_url must be a valid http(s) URL without embedded username or password", codes.InvalidArgument,
	)
	ErrClickhouseSourcePasswordRequired = rerrors.NewUserError(
		"source_admin_password is required when source_http_url is set without a stored instance secret",
		codes.InvalidArgument,
	)
	ErrClickhouseSameNode = rerrors.NewUserError(
		"new ClickHouse node name must differ from the target node", codes.InvalidArgument,
	)
	ErrClickhouseQueryFailed = rerrors.NewUserError(
		"ClickHouse command failed", codes.FailedPrecondition,
	)
	ErrClickhouseDDLUnsupported = rerrors.NewUserError(
		"unsupported ClickHouse DDL statement for replication sync", codes.FailedPrecondition,
	)
	ErrClickhouseKeeperUnavailable = rerrors.NewUserError(
		"ClickHouse Keeper leader is not available in this group", codes.FailedPrecondition,
	)
	ErrClickhouseRemoteMemberUnreachable = rerrors.NewUserError(
		"existing ClickHouse group member is not reachable from local Docker runtime for live config reload",
		codes.FailedPrecondition,
	)
)

func ClickhouseExitError(exitCode int) error {
	return rerrors.Wrap(ErrClickhouseQueryFailed, "exited with code "+strconv.Itoa(exitCode))
}
