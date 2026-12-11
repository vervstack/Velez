package autoupgrade

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"golang.org/x/sync/errgroup"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	maxTimerPeriodSeconds = math.MaxInt64 / int64(time.Second)
	listTagsTimeout       = time.Second * 30

	// taskWatchTimeout bounds how long one auto-upgrade blocks waiting for its
	// upgrade_smerd task to reach a terminal status - same safety-net role and
	// same size as velez_api_impl's upgradeSmerdWatchTimeout.
	taskWatchTimeout = time.Second * 120
)

// taskRunner is the slice of jobs.Engine this worker needs: enqueue a task
// and follow it to a terminal status.
type taskRunner interface {
	Enqueue(ctx context.Context, entityID, action string, initialContext any) (tasks_queries.VelezTask, error)
	Watch(ctx context.Context, entityID, action string) <-chan tasks_queries.VelezTask
}

type AutoUpgrade struct {
	dockerAPI client.APIClient

	mu     sync.Mutex
	cancel context.CancelFunc
	done   <-chan struct{}

	checkPeriod   atomic.Int64
	periodChanged chan struct{}

	selfUpgradeSettings SettingsReader
	apiPort             string

	// jobsEngine replaces the deleted internal/pipelines.Pipeliner: each
	// upgrade is enqueued as a durable upgrade_smerd task and awaited
	// synchronously, mirroring velez_api_impl/smerd_upgrade.go's facade.
	jobsEngine taskRunner
	storage    jobs.VervonomiconProvider
	runtimes   container_runtime.RuntimeResolver
}

func New(
	api client.APIClient, jobsEngine jobs.Engine, storage jobs.VervonomiconProvider,
	runtimes container_runtime.RuntimeResolver,
) *AutoUpgrade {
	au := &AutoUpgrade{
		dockerAPI:     api,
		jobsEngine:    jobsEngine,
		storage:       storage,
		runtimes:      runtimes,
		periodChanged: make(chan struct{}, 1),
	}
	au.checkPeriod.Store(1)

	return au
}

func (au *AutoUpgrade) SetPeriod(seconds int64) {
	period := max(1, seconds)
	if au.checkPeriod.Swap(period) == period {
		return
	}

	select {
	case au.periodChanged <- struct{}{}:
	default:
	}
}

func (au *AutoUpgrade) Start(ctx context.Context) error {
	au.mu.Lock()
	defer au.mu.Unlock()

	if au.done != nil {
		select {
		case <-au.done:
			au.cancel()
		default:
			return nil
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	au.cancel = cancel
	au.done = done

	go au.run(runCtx, done)

	return nil
}

func (au *AutoUpgrade) Stop() error {
	au.mu.Lock()
	defer au.mu.Unlock()

	if au.done != nil {
		au.cancel()
		<-au.done

		au.done = nil
		au.cancel = nil
	}

	return nil
}

func (au *AutoUpgrade) run(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	au.tick(ctx)

	timer := time.NewTimer(au.period())
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-au.periodChanged:
		case <-timer.C:
			au.tick(ctx)
		}

		timer.Reset(au.period())
	}
}

func (au *AutoUpgrade) period() time.Duration {
	return time.Duration(min(au.checkPeriod.Load(), maxTimerPeriodSeconds)) * time.Second
}

func (au *AutoUpgrade) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	err := au.do(ctx)
	if err != nil && ctx.Err() == nil {
		log.Ctx(ctx).Error().Err(err).Msg("auto-update check failed")
	}
}

func (au *AutoUpgrade) do(ctx context.Context) error {
	selfId := env.GetContainerId()

	smerds, err := au.getAutoUpdateSmerds(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error getting smerds to upgrade")
	}

	eg := errgroup.Group{}

	for _, smerd := range smerds {
		if selfId != nil && strings.HasPrefix(smerd.ID, *selfId) {
			continue
		}

		var newImage *string

		newImage, err = au.getNewImageVersion(ctx, smerd.Image, domain.BumpLevelFromLabels(smerd.Labels))
		if err != nil {
			log.Err(err).
				Str("image", smerd.Image).
				Msg("error getting new image version")

			continue
		}

		if newImage == nil {
			continue
		}

		// Environment is deliberately left empty, which resolves to the
		// default (PROD) environment.
		//
		// KNOWN LIMITATION, carried over unchanged from the pipeliner this
		// replaced: auto-upgrade has never been environment-aware. The
		// container.Summary rows it works from carry no environment name, so
		// a smerd running in a non-default environment is looked up - and
		// upgraded - as if it lived in the default one. Teaching this worker
		// to reverse-resolve an environment from labels.SuffixLabel is a
		// separate feature, out of scope for deleting internal/pipelines.
		upgradeReq := &velez_api.UpgradeSmerd_Request{
			Name:  smerd.Names[0][1:],
			Image: *newImage,
		}

		eg.Go(func() error {
			upgradeErr := au.upgrade(ctx, upgradeReq)
			if upgradeErr != nil {
				return rerrors.Wrapf(upgradeErr, "error upgrading smerd %s", upgradeReq.GetName())
			}

			return nil
		})
	}

	err = eg.Wait()

	selfUpgradeErr := au.checkSelfUpgrade(ctx, selfId)

	if err != nil || selfUpgradeErr != nil {
		return rerrors.Wrap(errors.Join(err, selfUpgradeErr), "error checking upgrades")
	}

	return nil
}

// upgrade enqueues an upgrade_smerd task and blocks until it reaches a
// terminal status.
func (au *AutoUpgrade) upgrade(ctx context.Context, req *velez_api.UpgradeSmerd_Request) error {
	initialContext := &velez_api.UpgradeSmerdTaskPayload{
		UpgradeRequest: req,
	}

	action := jobs.UpgradeSmerdAction

	var taskContext jobs.TaskContext = initialContext

	if au.storage != nil && au.runtimes != nil {
		syncPayload, prepareErr := jobs.PrepareVervonomiconSync(ctx, au.storage, au.runtimes, initialContext, false, true)
		if prepareErr != nil {
			return rerrors.Wrap(prepareErr)
		}

		if syncPayload != nil {
			action = jobs.SyncVervonomiconAction
			taskContext = syncPayload
		}
	}

	_, err := au.jobsEngine.Enqueue(ctx, req.GetName(), action, taskContext)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing upgrade_smerd task")
	}

	watchCtx, cancel := context.WithTimeout(ctx, taskWatchTimeout)
	defer cancel()

	var finalTask tasks_queries.VelezTask

	for task := range au.jobsEngine.Watch(watchCtx, req.GetName(), action) {
		finalTask = task
	}

	isDone := finalTask.Status == tasks_queries.VelezTaskStatusDONE
	isFailed := finalTask.Status == tasks_queries.VelezTaskStatusFAILED

	if !isDone && !isFailed && watchCtx.Err() != nil {
		return rerrors.Wrapf(
			watchCtx.Err(),
			"timed out waiting for upgrade_smerd task, last status: %q",
			finalTask.Status,
		)
	}

	if isFailed {
		return rerrors.Wrap(user_errors.ErrTaskFailed, finalTask.Error.String)
	}

	return nil
}

func (au *AutoUpgrade) getAutoUpdateSmerds(ctx context.Context) ([]container.Summary, error) {
	listReq := &velez_api.ListSmerds_Request{
		Label: map[string]string{
			labels.AutoUpgrade: "true",
		},
	}

	conts, err := dockerutils.ListContainers(ctx, au.dockerAPI, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	return conts, nil
}

func (au *AutoUpgrade) getNewImageVersion(
	ctx context.Context, imageName string, level velez_api.AutoUpdateBumpLevel,
) (*string, error) {
	image := splitImage(imageName)

	tags, err := listImageTags(ctx, image.Repo)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	newTag, isMove := pickTag(image.Tag, tags, level)
	if !isMove {
		return nil, nil
	}

	newImage := image.Repo + ":" + newTag

	return &newImage, nil
}

func listImageTags(ctx context.Context, repository string) ([]string, error) {
	repo, err := name.NewRepository(repository)
	if err != nil {
		return nil, rerrors.Wrap(err, "error getting image base repo")
	}

	ctx, cancel := context.WithTimeout(ctx, listTagsTimeout)
	defer cancel()

	tags, err := remote.List(repo,
		remote.WithContext(ctx),
		remote.WithAuthFromKeychain(authn.DefaultKeychain),
	)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing tags")
	}

	return tags, nil
}
