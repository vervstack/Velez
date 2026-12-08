package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
)

func TestPlanDependencySync(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                         string
		desired, actual, add, remove []string
	}{
		{name: "add", desired: []string{"a", "b"}, actual: []string{"a"}, add: []string{"b"}},
		{name: "remove", desired: []string{"b"}, actual: []string{"a", "b"}, remove: []string{"a"}},
		{name: "no-op", desired: []string{"b", "a", "a"}, actual: []string{"a", "b"}},
		{name: "remove all", actual: []string{"a"}, remove: []string{"a"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			plan := planDependencySync(test.desired, test.actual)
			require.Equal(t, test.add, plan.toAdd)
			require.Equal(t, test.remove, plan.toRemove)
		})
	}
}

func TestStoreRegistryDependency(t *testing.T) {
	t.Parallel()

	store := newSyncNetworksTestStorage(t)
	job := &deployRegistryInstanceJob{dataStorage: store, instanceName: "registry"}
	names, isStored, err := job.storeRegistryDependency(t.Context(), "", "s3_new")
	require.NoError(t, err)
	require.False(t, isStored)
	require.Nil(t, names)

	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: registry\n"),
		"deployment.yaml":   []byte("app:\n  image: registry:2\ndependencies:\n  - existing\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), "registry", files)
	require.NoError(t, err)

	names, isStored, err = job.storeRegistryDependency(t.Context(), "", "s3_new")
	require.NoError(t, err)
	require.True(t, isStored)
	require.Equal(t, []string{"existing", "s3_new"}, names)

	stored, err := store.Vervonomicons().Get(t.Context(), "registry")
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(stored, "")
	require.NoError(t, err)
	require.Equal(t, names, descriptor.Deployment.Dependencies)
}
