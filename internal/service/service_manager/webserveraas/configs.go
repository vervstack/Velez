package webserveraas

import (
	"context"
	"errors"
	"path"
	"regexp"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const webServerConfigFileMode = 0o644

var webServerConfigNamePattern = regexp.MustCompile(`^[a-z0-9_-]+\.conf$`)

// ListConfigs returns the instance's nginx config files: the base nginx.conf
// (read-only) first, then every site file in conf.d. A disabled site's name
// is reported without the on-disk ".disabled" suffix.
func (s *Service) ListConfigs(ctx context.Context, name string) ([]domain.WebServerConfigEntry, error) {
	ref, containerID, err := s.runningRef(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	files := make([]domain.WebServerConfigEntry, 0)

	_, err = ref.runtime.CopyFromContainer(ctx, containerID, domain.WebServerConfigPath)
	if err == nil {
		files = append(files, domain.WebServerConfigEntry{
			FileName: domain.WebServerBaseConfigName, IsEnabled: true, IsBase: true,
		})
	} else if !errdefs.IsNotFound(err) {
		return nil, rerrors.Wrap(err, "error checking WebServer base config")
	}

	listing, err := execShell(ctx, ref.runtime, containerID, "ls -1 "+domain.WebServerConfigDir)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer configs")
	}

	for _, entry := range strings.Fields(listing) {
		switch {
		case strings.HasSuffix(entry, ".conf"):
			files = append(files, domain.WebServerConfigEntry{FileName: entry, IsEnabled: true})
		case strings.HasSuffix(entry, ".conf"+domain.WebServerDisabledFileMark):
			siteName := strings.TrimSuffix(entry, domain.WebServerDisabledFileMark)
			files = append(files, domain.WebServerConfigEntry{FileName: siteName})
		}
	}

	return files, nil
}

// GetConfig reads one config file. The base nginx.conf is addressed by its
// canonical name; a site is read from whichever of its enabled/disabled
// on-disk forms exists.
func (s *Service) GetConfig(ctx context.Context, name, fileName string) (string, error) {
	ref, containerID, err := s.runningRef(ctx, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if fileName == domain.WebServerBaseConfigName {
		content, copyErr := ref.runtime.CopyFromContainer(ctx, containerID, domain.WebServerConfigPath)
		if copyErr != nil {
			return "", rerrors.Wrap(copyErr, "error reading WebServer base config")
		}

		return string(content), nil
	}

	err = checkWebServerSiteName(fileName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	_, content, err := readWebServerSite(ctx, ref.runtime, containerID, fileName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return string(content), nil
}

// PutConfig writes new content to a site file. The write is always validated
// with `nginx -t` before it is allowed to stay: on a validation failure the
// previous content (or the file's absence) is restored, so a failed save
// never leaves a broken config on disk. With save_mode VALIDATE the previous
// state is restored even on success - the live file is never touched.
func (s *Service) PutConfig(
	ctx context.Context, name, fileName, content string, saveMode velez_api.WebServerConfigSaveMode,
) (string, error) {
	if saveMode != velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE &&
		saveMode != velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_APPLY {
		return "", rerrors.Wrap(user_errors.ErrWebServerInvalidSaveMode)
	}

	err := checkWebServerSiteName(fileName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	ref, containerID, err := s.runningRef(ctx, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	onDisk, previous, err := readWebServerSite(ctx, ref.runtime, containerID, fileName)
	if rerrors.Is(err, user_errors.ErrWebServerConfigNotFound) {
		onDisk = path.Join(domain.WebServerConfigDir, fileName)
		previous = nil
	} else if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = ref.runtime.CopyToContainer(ctx, containerID, onDisk, []byte(content), webServerConfigFileMode)
	if err != nil {
		return "", rerrors.Wrap(err, "error writing WebServer config")
	}

	validatorOutput, err := execNginx(ctx, ref.runtime, containerID, "-t")
	if err != nil {
		restoreErr := restoreWebServerSite(ctx, ref.runtime, containerID, onDisk, previous)
		if restoreErr != nil {
			err = errors.Join(err, restoreErr)
		}

		return "", rerrors.Wrap(err)
	}

	if saveMode == velez_api.WebServerConfigSaveMode_WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE {
		err = restoreWebServerSite(ctx, ref.runtime, containerID, onDisk, previous)
		if err != nil {
			return "", rerrors.Wrap(err)
		}
	}

	return validatorOutput, nil
}

// CreateSite writes a new site config into conf.d, disabled by default - the
// file lands as <fileName>.disabled and is only served after
// SetSiteEnabled turns it on.
func (s *Service) CreateSite(ctx context.Context, name, fileName, content string) error {
	err := checkWebServerSiteName(fileName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	ref, containerID, err := s.runningRef(ctx, name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, _, err = readWebServerSite(ctx, ref.runtime, containerID, fileName)
	if err == nil {
		return rerrors.Wrap(user_errors.ErrWebServerConfigExists)
	}

	if !rerrors.Is(err, user_errors.ErrWebServerConfigNotFound) {
		return rerrors.Wrap(err)
	}

	disabledPath := path.Join(domain.WebServerConfigDir, fileName+domain.WebServerDisabledFileMark)

	err = ref.runtime.CopyToContainer(ctx, containerID, disabledPath, []byte(content), webServerConfigFileMode)
	if err != nil {
		return rerrors.Wrap(err, "error creating WebServer site config")
	}

	return nil
}

// SetSiteEnabled renames a site file between its ".conf" and
// ".conf.disabled" forms - the suffix convention the base config's
// `include /etc/nginx/conf.d/*.conf` relies on.
func (s *Service) SetSiteEnabled(ctx context.Context, name, fileName string, isEnabled bool) error {
	err := checkWebServerSiteName(fileName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	ref, containerID, err := s.runningRef(ctx, name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	onDisk, _, err := readWebServerSite(ctx, ref.runtime, containerID, fileName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	enabledPath := path.Join(domain.WebServerConfigDir, fileName)
	target := enabledPath + domain.WebServerDisabledFileMark
	if isEnabled {
		target = enabledPath
	}

	if target == onDisk {
		return nil
	}

	_, err = execShell(ctx, ref.runtime, containerID, "mv "+onDisk+" "+target)
	if err != nil {
		return rerrors.Wrap(err, "error toggling WebServer site config")
	}

	return nil
}

func checkWebServerSiteName(fileName string) error {
	if fileName == domain.WebServerBaseConfigName {
		return rerrors.Wrap(user_errors.ErrWebServerBaseConfigReadOnly)
	}

	if !webServerConfigNamePattern.MatchString(fileName) {
		return rerrors.Wrap(user_errors.ErrWebServerConfigInvalidName)
	}

	return nil
}

// readWebServerSite reads a site file, preferring the enabled on-disk form.
// The returned path is the form actually found.
func readWebServerSite(
	ctx context.Context, runtime container_runtime.ContainerRuntime, containerID, fileName string,
) (string, []byte, error) {
	enabledPath := path.Join(domain.WebServerConfigDir, fileName)

	content, err := runtime.CopyFromContainer(ctx, containerID, enabledPath)
	if err == nil {
		return enabledPath, content, nil
	}

	if !errdefs.IsNotFound(err) {
		return "", nil, rerrors.Wrap(err, "error reading WebServer config")
	}

	disabledPath := enabledPath + domain.WebServerDisabledFileMark

	content, err = runtime.CopyFromContainer(ctx, containerID, disabledPath)
	if errdefs.IsNotFound(err) {
		return "", nil, rerrors.Wrap(user_errors.ErrWebServerConfigNotFound)
	}

	if err != nil {
		return "", nil, rerrors.Wrap(err, "error reading WebServer config")
	}

	return disabledPath, content, nil
}

func restoreWebServerSite(
	ctx context.Context, runtime container_runtime.ContainerRuntime, containerID, filePath string, previous []byte,
) error {
	if previous == nil {
		_, err := execShell(ctx, runtime, containerID, "rm -f "+filePath)
		if err != nil {
			return rerrors.Wrap(err, "error removing rejected WebServer config")
		}

		return nil
	}

	err := runtime.CopyToContainer(ctx, containerID, filePath, previous, webServerConfigFileMode)
	if err != nil {
		return rerrors.Wrap(err, "error restoring WebServer config")
	}

	return nil
}

func (s *Service) runningRef(ctx context.Context, name string) (instanceRef, string, error) {
	refs, err := s.discover(ctx, name)
	if err != nil {
		return instanceRef{}, "", rerrors.Wrap(err)
	}

	for _, ref := range refs {
		info, found, inspectErr := ref.runtime.InspectAny(ctx, ref.containerRef)
		if inspectErr != nil {
			return instanceRef{}, "", rerrors.Wrap(inspectErr, "error inspecting WebServer container")
		}

		if !found {
			continue
		}

		if info.State == nil || !info.State.Running {
			return instanceRef{}, "", rerrors.Wrap(user_errors.ErrWebServerNotRunning)
		}

		return ref, info.ID, nil
	}

	return instanceRef{}, "", rerrors.Wrap(user_errors.ErrWebServerNotFound)
}

func execShell(
	ctx context.Context, runtime container_runtime.ContainerRuntime, containerID, script string,
) (string, error) {
	execOpts := container.ExecOptions{
		Cmd:          []string{"sh", "-c", script},
		AttachStdout: true,
		AttachStderr: true,
	}

	output, exitCode, err := runtime.Exec(ctx, containerID, execOpts)
	if rerrors.Is(err, user_errors.ErrNoSuchContainer) {
		return "", rerrors.Wrap(user_errors.ErrWebServerNotManaged)
	}

	if err != nil {
		return "", rerrors.Wrap(err, "error executing command inside WebServer container")
	}

	if exitCode != 0 {
		return "", rerrors.Wrap(user_errors.NewUserError(
			"command failed inside WebServer container:\n"+string(output), codes.Internal))
	}

	return string(output), nil
}
