package container_runtime

import (
	"context"
	"maps"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/tests/test_helper"
)

// Test_ReplaceForOnboarding_StampsSharersWithEnvironmentSuffix covers the
// onboarding regression where a network sharer was recreated with its source
// labels copied verbatim: a source container predating environment scoping
// (no VELEZ_SUFFIX label) produced a replacement that was invisible to the
// environment's label-scoped listing.
func Test_ReplaceForOnboarding_StampsSharersWithEnvironmentSuffix(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := test_helper.NewRealDockerAPI(t)
	runtime := newLabelRuntime(api, "", nil)

	rootName := test_helper.UniqueName(t, "onboard-root")
	sharerName := test_helper.UniqueName(t, "onboard-sharer")

	test_helper.EnsurePulled(t, api, test_helper.HelloWorldAppImage)

	rawLabels := map[string]string{"raw.label": "raw-value"}

	rootConfig := &container.Config{Image: test_helper.HelloWorldAppImage, Labels: maps.Clone(rawLabels)}

	rootCreated, err := api.ContainerCreate(ctx, rootConfig, &container.HostConfig{}, nil, nil, rootName)
	require.NoError(t, err)

	sharerConfig := &container.Config{Image: test_helper.HelloWorldAppImage, Labels: maps.Clone(rawLabels)}
	sharerHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + rootCreated.ID)}

	_, err = api.ContainerCreate(ctx, sharerConfig, sharerHost, nil, nil, sharerName)
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		for _, name := range []string{rootName, sharerName} {
			info, inspectErr := api.ContainerInspect(cleanupCtx, name)
			if inspectErr != nil {
				continue
			}

			test_helper.RemoveContainer(t, api, info.ID)

			snapshot := info.Config.Labels[OnboardingSnapshotLabel]
			if snapshot != "" {
				_, _ = api.ImageRemove(cleanupCtx, snapshot, image.RemoveOptions{})
			}
		}
	})

	rootInfo, err := api.ContainerInspect(ctx, rootCreated.ID)
	require.NoError(t, err)

	targetLabels := maps.Clone(rawLabels)

	targetLabels[labels.VervServiceLabel] = "onboarded-service"

	err = runtime.ReplaceForOnboarding(ctx, rootInfo, targetLabels, func(string) error { return nil })
	require.NoError(t, err)

	replacedRoot, err := api.ContainerInspect(ctx, rootName)
	require.NoError(t, err)
	require.Equal(t, labelValueTrue, replacedRoot.Config.Labels[labels.CreatedWithVelezLabel])

	rootSuffix, hasRootSuffix := replacedRoot.Config.Labels[labels.SuffixLabel]
	require.True(t, hasRootSuffix, "root replacement must carry the suffix label")
	require.Empty(t, rootSuffix)

	replacedSharer, err := api.ContainerInspect(ctx, sharerName)
	require.NoError(t, err)
	require.Equal(t, labelValueTrue, replacedSharer.Config.Labels[labels.CreatedWithVelezLabel])

	sharerSuffix, hasSharerSuffix := replacedSharer.Config.Labels[labels.SuffixLabel]
	require.True(t, hasSharerSuffix, "sharer replacement must be stamped, not copied verbatim")
	require.Empty(t, sharerSuffix)

	require.Equal(t, container.NetworkMode("container:"+replacedRoot.ID), replacedSharer.HostConfig.NetworkMode)
}
