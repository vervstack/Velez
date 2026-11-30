package webserveraas

import (
	"context"
	"fmt"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// ReloadInstance validates the nginx configuration inside the instance's
// container (`nginx -t`) and, only when it passes, reloads nginx in place
// (`nginx -s reload`) - the container keeps running, no downtime. The full
// validator output is returned so the caller can show it; a validation
// failure returns that same output as a user-visible error and no reload is
// attempted.
func (s *Service) ReloadInstance(ctx context.Context, name string) (string, error) {
	refs, err := s.discover(ctx, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	for _, ref := range refs {
		output, reloadErr := reloadRef(ctx, ref)
		if rerrors.Is(reloadErr, user_errors.ErrWebServerNotFound) {
			continue
		}

		if reloadErr != nil {
			return "", rerrors.Wrap(reloadErr)
		}

		return output, nil
	}

	return "", rerrors.Wrap(user_errors.ErrWebServerNotFound)
}

func reloadRef(ctx context.Context, ref instanceRef) (string, error) {
	info, found, err := ref.runtime.InspectAny(ctx, ref.containerRef)
	if err != nil {
		return "", rerrors.Wrap(err, "error inspecting WebServer container")
	}

	if !found {
		return "", rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	if info.State == nil || !info.State.Running {
		return "", rerrors.Wrap(user_errors.ErrWebServerNotRunning)
	}

	validatorOutput, err := execNginx(ctx, ref.runtime, info.ID, "-t")
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	_, err = execNginx(ctx, ref.runtime, info.ID, "-s", "reload")
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return validatorOutput, nil
}

func execNginx(ctx context.Context, runtime container_runtime.ContainerRuntime, containerID string, args ...string) (
	string, error,
) {
	execOpts := container.ExecOptions{
		Cmd:          append([]string{"nginx"}, args...),
		AttachStdout: true,
		AttachStderr: true,
	}

	output, exitCode, err := runtime.Exec(ctx, containerID, execOpts)
	if rerrors.Is(err, user_errors.ErrNoSuchContainer) {
		return "", rerrors.Wrap(user_errors.ErrWebServerNotManaged)
	}

	if err != nil {
		return "", rerrors.Wrap(err, "error executing nginx inside WebServer container")
	}

	if exitCode != 0 {
		validationErr := user_errors.NewUserError(
			fmt.Sprintf("nginx %s failed:\n%s", strings.Join(args, " "), output), codes.FailedPrecondition)

		return "", rerrors.Wrap(validationErr)
	}

	return string(output), nil
}
