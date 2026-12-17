package local_storage

import (
	"context"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_CouchdbInstances_ListAndGetByServiceId(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cli := test_helper.NewRealDockerAPI(t)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := labels.CouchdbNamePrefix + test_helper.UniqueName(t, "instance")
	cfg := &container.Config{
		Image:  test_helper.HelloWorldAppImage,
		Env:    []string{"COUCHDB_USER=smoke-admin"},
		Labels: map[string]string{labels.VervServiceLabel: name, labels.CouchdbInstanceLabel: "smoke"},
	}
	created, err := cli.ContainerCreate(ctx, cfg, nil, nil, nil, name+"_suffix")
	require.NoError(t, err)

	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	docker := test_helper.NewRealDocker(t)
	svc, err := newServicesStorage(docker).GetByName(ctx, name)
	require.NoError(t, err)

	storage := newCouchdbInstancesStorage(docker)
	instances, err := storage.ListCouchdbInstances(ctx)
	require.NoError(t, err)

	instance, err := storage.GetCouchdbInstanceByServiceID(ctx, svc.ID)
	require.NoError(t, err)

	require.Equal(t, svc.ID, instance.ServiceId)
	require.Equal(t, "smoke-admin", instance.AdminUsername)
	require.Contains(t, instances, instance)
}
