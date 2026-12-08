package jobs

import (
	"context"
	"slices"
	"sort"
	"strings"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
)

type dependencyStorageProvider interface {
	IsStatefull() bool
	ServiceDependencies() storage.ServiceDependenciesStorage
}

type dependencySyncPlan struct{ toAdd, toRemove []string }

func normalizedDependencies(names []string) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(result, name) {
			result = append(result, name)
		}
	}

	sort.Strings(result)

	return result
}

func planDependencySync(desired, actual []string) dependencySyncPlan {
	desired = normalizedDependencies(desired)
	actual = normalizedDependencies(actual)

	var plan dependencySyncPlan

	for _, name := range desired {
		if !slices.Contains(actual, name) {
			plan.toAdd = append(plan.toAdd, name)
		}
	}

	for _, name := range actual {
		if !slices.Contains(desired, name) {
			plan.toRemove = append(plan.toRemove, name)
		}
	}

	return plan
}

type syncDependenciesJob struct {
	storage VervonomiconProvider
	payload *SyncVervonomiconPayload
}

func (j *syncDependenciesJob) Do(ctx context.Context) error {
	provider, ok := j.storage.(dependencyStorageProvider)
	if !ok || !provider.IsStatefull() {
		return nil
	}

	files, err := j.storage.Vervonomicons().Get(ctx, j.payload.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return rerrors.Wrap(errVervonomiconMissing)
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, j.payload.Upgrade.GetUpgradeRequest().GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	store := provider.ServiceDependencies()

	actual, err := store.GetDependencies(ctx, j.payload.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading service dependencies")
	}

	names := make([]string, 0, len(actual))
	protocols := make(map[string]string, len(actual))

	for _, dependency := range actual {
		names = append(names, dependency.TargetService)
		protocols[dependency.TargetService] = dependency.Proto
	}

	desired := normalizedDependencies(descriptor.Deployment.Dependencies)
	plan := planDependencySync(desired, names)

	for _, name := range plan.toRemove {
		err = store.DeleteDependency(ctx, j.payload.ServiceName, name)
		if err != nil {
			return rerrors.Wrap(err, "error deleting service dependency")
		}
	}

	for _, name := range plan.toAdd {
		protocol := protocols[name]
		if protocol == "" {
			protocol = j.payload.DependencyProtocols[name]
		}

		err = store.UpsertDependency(ctx, j.payload.ServiceName, name, protocol)
		if err != nil {
			return rerrors.Wrap(err, "error writing service dependency")
		}
	}

	return nil
}
