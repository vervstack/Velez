package observability

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
)

func Test_AlloyHTTPBaseURLs_PublishedLoopbackThenVervThenOtherIPs(t *testing.T) {
	ns := &container.NetworkSettings{
		Networks: map[string]*network.EndpointSettings{
			"bridge":        {IPAddress: "172.17.0.5"},
			env.VervNetwork: {IPAddress: "10.0.0.7"},
			"other":         {IPAddress: "10.0.1.3"},
			"empty":         {IPAddress: ""},
		},
	}

	ns.Ports = nat.PortMap{
		nat.Port("12345/tcp"): {{HostIP: localhostIP, HostPort: "49123"}},
	}

	info := container.InspectResponse{NetworkSettings: ns}
	portStr := strconv.Itoa(domain.AlloyHttpPort)

	urls := alloyHTTPBaseURLs(info)
	require.Equal(t, []string{
		"http://127.0.0.1:49123",
		"http://10.0.0.7:" + portStr,
		"http://172.17.0.5:" + portStr,
		"http://10.0.1.3:" + portStr,
	}, urls)
}

func Test_AlloyHTTPBaseURLs_NoPublishedPortStillUsesContainerIP(t *testing.T) {
	info := container.InspectResponse{
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				env.VervNetwork: {IPAddress: "10.0.0.9"},
			},
		},
	}

	require.Equal(t, []string{"http://10.0.0.9:12345"}, alloyHTTPBaseURLs(info))
}

func Test_AlloyHTTPCheckers_HandleOKRejectionAndUnreachable(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okSrv.Close()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)

		_, _ = w.Write([]byte("syntax error in river"))
	}))
	defer badSrv.Close()

	ctx := t.Context()

	ok, err := getAlloyHealthyOnce(ctx, okSrv.URL+"/-/healthy")
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = getAlloyHealthyOnce(ctx, badSrv.URL+"/-/healthy")
	require.NoError(t, err)
	require.False(t, ok)

	ok, err = postAlloyReloadOnce(ctx, okSrv.URL+"/-/reload")
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = postAlloyReloadOnce(ctx, badSrv.URL+"/-/reload")
	require.Error(t, err)
	require.False(t, ok)
	require.Contains(t, err.Error(), "syntax error in river")

	unreachableURL := "http://" + badSrv.Listener.Addr().String()
	badSrv.Close()

	ok, err = getAlloyHealthyOnce(ctx, unreachableURL+"/-/healthy")
	require.NoError(t, err)
	require.False(t, ok)

	ok, err = postAlloyReloadOnce(ctx, unreachableURL+"/-/reload")
	require.NoError(t, err)
	require.False(t, ok)
}
