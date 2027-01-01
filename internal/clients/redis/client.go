// Package redis runs redis-cli commands inside Redis containers via container exec.
package redis

import (
	"context"
	"net"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	redisCliAuthEnv   = "REDISCLI_AUTH"
	redisCliBin       = "redis-cli"
	redisCliFixedArgs = 2
)

// Exec runs redis-cli with REDISCLI_AUTH in exec env so the password is not in argv.
func Exec(
	ctx context.Context,
	rt container_runtime.ContainerRuntime,
	containerID string,
	password string,
	args ...string,
) ([]byte, int, error) {
	cmd := make([]string, 0, redisCliFixedArgs+len(args))

	cmd = append(cmd, redisCliBin, "--no-auth-warning")
	cmd = append(cmd, args...)

	cfg := container.ExecOptions{
		Cmd:          cmd,
		AttachStdout: true,
		AttachStderr: true,
	}
	if password != "" {
		cfg.Env = []string{redisCliAuthEnv + "=" + password}
	}

	out, exitCode, err := rt.Exec(ctx, containerID, cfg)
	if err != nil {
		return nil, 0, rerrors.Wrap(err)
	}

	return out, exitCode, nil
}

// ExecInspected runs redis-cli inside a container that may not carry Velez labels yet.
func ExecInspected(
	ctx context.Context,
	rt container_runtime.ContainerRuntime,
	containerID string,
	password string,
	args ...string,
) ([]byte, int, error) {
	cmd := make([]string, 0, redisCliFixedArgs+len(args))

	cmd = append(cmd, redisCliBin, "--no-auth-warning")
	cmd = append(cmd, args...)

	cfg := container.ExecOptions{
		Cmd:          cmd,
		AttachStdout: true,
		AttachStderr: true,
	}
	if password != "" {
		cfg.Env = []string{redisCliAuthEnv + "=" + password}
	}

	out, exitCode, err := container_runtime.ExecInspectedContainer(ctx, rt, containerID, cfg)
	if err != nil {
		return nil, 0, rerrors.Wrap(err)
	}

	return out, exitCode, nil
}

func Ping(ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string) (bool, error) {
	out, exitCode, err := Exec(ctx, rt, containerID, password, "PING")
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return exitCode == 0 && strings.TrimSpace(string(out)) == "PONG", nil
}

func PingInspected(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string,
) (bool, error) {
	out, exitCode, err := ExecInspected(ctx, rt, containerID, password, "PING")
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return exitCode == 0 && strings.TrimSpace(string(out)) == "PONG", nil
}

func SentinelMasterEndpoint(
	ctx context.Context, rt container_runtime.ContainerRuntime, sentinelID, password string,
) (string, error) {
	out, exitCode, err := Exec(
		ctx, rt, sentinelID, password,
		"-p", strconv.Itoa(domain.RedisSentinelPort),
		"SENTINEL", "get-master-addr-by-name", domain.RedisSentinelMasterName,
	)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if exitCode != 0 {
		return "", rerrors.Wrap(user_errors.ErrRedisMasterUnreachable)
	}

	host, port, err := domain.ParseRedisSentinelMaster(string(out))
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return net.JoinHostPort(host, strconv.Itoa(int(port))), nil
}
