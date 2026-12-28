package velez_api_impl

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestListVolumesAgainstRealDocker(t *testing.T) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)

	defer func() {
		_ = cli.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	_, err = cli.Ping(ctx)
	if err != nil {
		t.Skipf("docker daemon not available: %v", err)
	}

	volumeName := fmt.Sprintf("velez-test-vol-%d", time.Now().UnixNano())
	createOpts := volume.CreateOptions{Name: volumeName}

	_, err = cli.VolumeCreate(ctx, createOpts)
	require.NoError(t, err)

	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()

		_ = cli.VolumeRemove(cleanCtx, volumeName, false)
	}()

	impl := &Impl{dockerAPI: cli}

	fastReq := &velez_api.ListVolumes_Request{}
	fastResp, err := impl.ListVolumes(ctx, fastReq)
	require.NoError(t, err)
	require.NotEmpty(t, fastResp.GetVolumes())
	require.Nil(t, fastResp.TotalSizeBytes)
	require.Nil(t, fastResp.GetVolumes()[0].SizeBytes)

	if os.Getenv("VELEZ_TEST_VOLUME_USAGE") != "1" {
		t.Skip("set VELEZ_TEST_VOLUME_USAGE=1 to run the slow Docker DiskUsage size scan")
	}

	fullReq := &velez_api.ListVolumes_Request{IncludeUsage: true}
	resp, err := impl.ListVolumes(ctx, fullReq)
	require.NoError(t, err)
	require.NotNil(t, resp.TotalSizeBytes)
	require.GreaterOrEqual(t, resp.GetTotalSizeBytes(), int64(0))
	require.Len(t, resp.GetVolumes(), len(fastResp.GetVolumes()))

	var (
		sum   int64
		found bool
	)

	for _, v := range resp.GetVolumes() {
		if v.SizeBytes != nil {
			sum += v.GetSizeBytes()
		}

		if v.GetName() == volumeName {
			require.NotNil(t, v.SizeBytes)

			found = true
		}
	}

	require.True(t, found)
	require.Equal(t, sum, resp.GetTotalSizeBytes())
}
