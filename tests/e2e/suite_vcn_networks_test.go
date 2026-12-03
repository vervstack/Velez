//go:build e2e_full

package e2e

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/utils/common"
)

const (
	vcnNetworksSuffix          = "e2e-vcn-networks"
	vcnNetworkLifecycleTimeout = 3 * time.Minute
	vcnNetworkRequestTimeout   = 10 * time.Second
	vcnLegacyHeadscalePort     = dindClusterPgPoolStart + dindClusterPgPoolSize
	vcnRawSingleHeadscalePort  = vcnLegacyHeadscalePort + 1
	vcnRawClusterHeadscalePort = vcnRawSingleHeadscalePort + 1
)

func Test_VcnNetworks(t *testing.T) {
	t.Parallel()

	hs := getSharedHeadscale(t)
	legacyHs, err := startHeadscaleFixture(t.Context(), vcnNetworksSuffix+"-legacy-headscale", vcnLegacyHeadscalePort)
	require.NoError(t, err)
	t.Cleanup(legacyHs.stop)

	legacyState := WithState(t, WithStateVcnEnabled(legacyHs.apiURL, legacyHs.apiKey, legacyHs.loginURL))
	env, _ := newStatefullEnvironment(t, Planes[1], vcnNetworksSuffix, legacyState)
	vpn := env.VpnClient()

	t.Run("external requires cluster", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkRequestTimeout)
		defer cancel()

		req := newExternalVcnNetworkRequest("single-external", hs.apiURL, hs.apiKey)
		_, err := vpn.CreateNetwork(ctx, req)
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
		require.Equal(t, "external networks require cluster mode", status.Convert(err).Message())
	})

	t.Run("onboard single-node", func(t *testing.T) {
		testRawVcnOnboarding(t, env, false)
	})

	enableStatefullPg(t, env)

	t.Run("onboard cluster", func(t *testing.T) {
		testRawVcnOnboarding(t, env, true)
	})

	t.Run("external rejects bad token", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkRequestTimeout)
		defer cancel()

		req := newExternalVcnNetworkRequest("cluster-external", hs.apiURL, "invalid.vcn-e2e-token")
		_, err := vpn.CreateNetwork(ctx, req)
		require.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
		require.Equal(t, "Headscale rejected this API key", status.Convert(err).Message())

		require.Empty(t, listVcnNetworks(ctx, t, vpn))
	})

	t.Run("external rejects unreachable URL", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkRequestTimeout)
		defer cancel()

		req := newExternalVcnNetworkRequest("cluster-external", "http://127.0.0.1:1", hs.apiKey)
		_, err := vpn.CreateNetwork(ctx, req)
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
		require.Equal(t, "Cannot connect to Headscale at this URL", status.Convert(err).Message())

		require.Empty(t, listVcnNetworks(ctx, t, vpn))
	})

	t.Run("external attach and manage", func(t *testing.T) {
		testExternalVcnNetwork(t, vpn, hs)
	})

	t.Run("lifecycle", func(t *testing.T) {
		testVcnNetworkLifecycle(t, env)
	})
}

func testRawVcnOnboarding(t *testing.T, env *TestEnvironment, isCluster bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkLifecycleTimeout)
	defer cancel()

	name := "raw-vcn-single"
	port := vcnRawSingleHeadscalePort
	if isCluster {
		name = "raw-vcn-cluster"
		port = vcnRawClusterHeadscalePort
	}

	name += "-" + uuid.NewString()[:8]

	vpn := env.VpnClient()

	stale := newOnboardVcnRequest(name, "bogus-container-id", "http://127.0.0.1:1")
	_, err := vpn.CreateNetwork(ctx, stale)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Equal(t, "This container is no longer eligible for onboarding", status.Convert(err).Message())

	fixture, err := startHeadscaleFixture(ctx, name, port)
	require.NoError(t, err)

	api := env.DockerClient()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cleanupCancel()

		options := container.RemoveOptions{Force: true, RemoveVolumes: true}

		removeErr := api.ContainerRemove(cleanupCtx, name, options)
		if !errdefs.IsNotFound(removeErr) {
			require.NoError(t, removeErr)
		}
	})

	user, keyId := seedRawVcnHeadscale(ctx, t, fixture)

	require.Contains(t, rawHeadscaleCandidateIds(t, env), fixture.containerID)

	if !isCluster {
		request := newOnboardVcnRequest(name, fixture.containerID, "http://127.0.0.1:1")

		_, err = vpn.CreateNetwork(ctx, request)
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		require.Equal(t, "Cannot connect to Headscale at this URL", status.Convert(err).Message())
		require.Contains(t, rawHeadscaleCandidateIds(t, env), fixture.containerID)
		require.Empty(t, listVcnNetworks(ctx, t, vpn))
	}

	request := newOnboardVcnRequest(name, fixture.containerID, fixture.apiURL)
	response, err := vpn.CreateNetwork(ctx, request)
	require.NoError(t, err)

	record := response.GetNetwork()
	require.NotEmpty(t, record.GetId())
	require.Equal(t, "deployed", record.GetSource())
	require.NotContains(t, rawHeadscaleCandidateIds(t, env), fixture.containerID)

	dropRequest := &velez_api.DropVcnNetwork_Request{Id: record.GetId()}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cleanupCancel()

		_, dropErr := vpn.DropNetwork(cleanupCtx, dropRequest)
		if status.Code(dropErr) != codes.NotFound {
			require.NoError(t, dropErr)
		}
	})

	current, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)

	if isCluster {
		require.Equal(t, fixture.containerID, current.ID)
	} else {
		require.NotEqual(t, fixture.containerID, current.ID)

		_, inspectErr := api.ContainerInspect(ctx, fixture.containerID)
		require.True(t, errdefs.IsNotFound(inspectErr), "the onboarding backup must be removed, got %v", inspectErr)
	}

	require.NotContains(t, rawHeadscaleCandidateIds(t, env), current.ID)

	_, err = vpn.CreateNetwork(ctx, request)
	require.Equal(t, codes.AlreadyExists, status.Code(err))

	networks := listVcnNetworks(ctx, t, vpn)
	require.Len(t, networks, 1)
	requireVcnNetworkDetails(t, record, networks[0])

	verifyRawVcnData(ctx, t, vpn, record.GetId(), user, keyId)

	var users struct {
		Users []domain.VcnNamespace `json:"users"`
	}
	// The original Headscale API key must still work after onboarding.
	requestRawVcnHeadscale(ctx, t, fixture, http.MethodGet, "/api/v1/user", nil, &users)

	_, err = vpn.DropNetwork(ctx, dropRequest)
	require.NoError(t, err)

	_, err = api.ContainerInspect(ctx, current.ID)
	require.True(t, errdefs.IsNotFound(err), "the adopted container must be removed, got %v", err)
	require.Empty(t, listVcnNetworks(ctx, t, vpn))
}

func seedRawVcnHeadscale(ctx context.Context, t *testing.T, fixture *sharedHeadscaleInstance) (domain.VcnNamespace, string) {
	t.Helper()

	var createdUser struct {
		User domain.VcnNamespace `json:"user"`
	}
	userBody := strings.NewReader(`{"name":"before-onboarding"}`)
	requestRawVcnHeadscale(ctx, t, fixture, http.MethodPost, "/api/v1/user", userBody, &createdUser)

	keyRequest := struct {
		User       string    `json:"user"`
		Reusable   bool      `json:"reusable"`
		Expiration time.Time `json:"expiration"`
	}{
		User:       createdUser.User.Id,
		Reusable:   true,
		Expiration: time.Now().UTC().Add(time.Hour),
	}
	encodedKeyRequest, err := json.Marshal(keyRequest)
	require.NoError(t, err)

	var createdKey struct {
		PreauthKey struct {
			Id  json.Number `json:"id"`
			Key string      `json:"key"`
		} `json:"preAuthKey"`
	}
	keyBody := strings.NewReader(string(encodedKeyRequest))
	requestRawVcnHeadscale(ctx, t, fixture, http.MethodPost, "/api/v1/preauthkey", keyBody, &createdKey)
	require.NotEmpty(t, createdKey.PreauthKey.Key)
	require.NotEmpty(t, createdKey.PreauthKey.Id)

	return createdUser.User, createdKey.PreauthKey.Id.String()
}

func requestRawVcnHeadscale[Response any](
	ctx context.Context, t *testing.T, fixture *sharedHeadscaleInstance, method, path string, body io.Reader, result *Response,
) {
	t.Helper()

	req, err := http.NewRequestWithContext(ctx, method, fixture.apiURL+path, body)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+fixture.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := dindHttpClient().Do(req)
	require.NoError(t, err)
	defer common.CloseWithLog(resp.Body.Close, "raw Headscale setup response")
	require.Equal(t, http.StatusOK, resp.StatusCode, "Headscale %s %s", method, path)

	err = json.NewDecoder(resp.Body).Decode(result)
	require.NoError(t, err)
}

func rawHeadscaleCandidateIds(t *testing.T, env *TestEnvironment) []string {
	t.Helper()

	var ids []string

	for _, candidate := range listOnboardingCandidates(t, env) {
		if candidate.GetServiceType() == vcnStorageProvider {
			ids = append(ids, candidate.GetContainerId())
		}
	}

	return ids
}

func verifyRawVcnData(
	ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient, networkId string,
	user domain.VcnNamespace, keyId string,
) {
	t.Helper()

	usersRequest := &velez_api.ListVcnNetworkUsers_Request{NetworkId: networkId}
	users, err := vpn.ListVcnNetworkUsers(ctx, usersRequest)
	require.NoError(t, err)
	require.Len(t, users.GetUsers(), 1)
	require.Equal(t, user.Id, users.GetUsers()[0].GetId())
	require.Equal(t, user.Name, users.GetUsers()[0].GetName())

	keysRequest := &velez_api.ListVcnPreauthKeys_Request{NetworkId: networkId, NamespaceId: user.Id}
	keys, err := vpn.ListVcnPreauthKeys(ctx, keysRequest)
	require.NoError(t, err)
	require.Len(t, keys.GetKeys(), 1)
	require.Equal(t, keyId, keys.GetKeys()[0].GetId())

	routesRequest := &velez_api.ListVcnRoutes_Request{NetworkId: networkId}

	_, err = vpn.ListVcnRoutes(ctx, routesRequest)
	require.NoError(t, err)
}

func newOnboardVcnRequest(name, containerId, url string) *velez_api.CreateVcnNetwork_Request {
	return &velez_api.CreateVcnNetwork_Request{
		Name: name,
		Source: &velez_api.CreateVcnNetwork_Request_Onboard{
			Onboard: &velez_api.CreateVcnNetwork_Onboard{ContainerId: containerId, Url: url},
		},
	}
}

func testExternalVcnNetwork(t *testing.T, vpn velez_api.VcnApiClient, hs *sharedHeadscaleInstance) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkLifecycleTimeout)
	defer cancel()

	req := newExternalVcnNetworkRequest("cluster-external", hs.apiURL, hs.apiKey)
	created, err := vpn.CreateNetwork(ctx, req)
	require.NoError(t, err)
	network := created.GetNetwork()
	require.NotEmpty(t, network.GetId())

	dropReq := &velez_api.DropVcnNetwork_Request{Id: network.GetId()}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cleanupCancel()

		_, dropErr := vpn.DropNetwork(cleanupCtx, dropReq)
		if status.Code(dropErr) != codes.NotFound {
			require.NoError(t, dropErr)
		}
	})

	getReq := &velez_api.GetVcnNetwork_Request{Id: network.GetId()}
	t.Run("attach", func(t *testing.T) {
		details, getErr := vpn.GetNetwork(ctx, getReq)
		require.NoError(t, getErr)
		require.Equal(t, "external", details.GetNetwork().GetSource())
		requireVcnNetworkDetails(t, network, details.GetNetwork())
	})

	t.Run("users and preauth keys", func(t *testing.T) {
		verifyExternalVcnUsers(ctx, t, vpn, network.GetId())
	})

	t.Run("routes", func(t *testing.T) {
		listReq := &velez_api.ListVcnRoutes_Request{NetworkId: network.GetId()}
		_, listErr := vpn.ListVcnRoutes(ctx, listReq)
		require.NoError(t, listErr)
	})

	t.Run("drop detaches", func(t *testing.T) {
		_, dropErr := vpn.DropNetwork(ctx, dropReq)
		require.NoError(t, dropErr)

		_, getErr := vpn.GetNetwork(ctx, getReq)
		require.Equal(t, codes.NotFound, status.Code(getErr), "%v", getErr)

		info, inspectErr := hs.docker.Client().ContainerInspect(ctx, hs.containerID)
		require.NoError(t, inspectErr)
		require.NotNil(t, info.State)
		require.True(t, info.State.Running)
		require.Equal(t, http.StatusOK, vcnHeadscaleAuthStatus(ctx, t, hs.apiURL, hs.apiKey))
	})
}

func verifyExternalVcnUsers(ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient, networkId string) {
	t.Helper()

	suffix := uuid.NewString()[:8]
	legacyUser := createLegacyVcnUser(ctx, t, vpn, "vcn-legacy-"+suffix)
	name := "vcn-preauth-" + suffix
	createReq := &velez_api.CreateVcnNetworkUser_Request{NetworkId: networkId, Name: name}
	created, err := vpn.CreateVcnNetworkUser(ctx, createReq)
	require.NoError(t, err)

	user := created.GetUser()
	require.NotEmpty(t, user.GetId())
	require.Equal(t, name, user.GetName())

	deleteReq := &velez_api.DeleteVcnNetworkUser_Request{NetworkId: networkId, UserId: user.GetId()}
	var isDeleted bool
	t.Cleanup(func() {
		if isDeleted {
			return
		}

		cleanupCtx, cancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cancel()

		_, deleteErr := vpn.DeleteVcnNetworkUser(cleanupCtx, deleteReq)
		require.NoError(t, deleteErr)
	})

	listReq := &velez_api.ListVcnNetworkUsers_Request{NetworkId: networkId}
	listed, err := vpn.ListVcnNetworkUsers(ctx, listReq)
	require.NoError(t, err)
	require.Equal(t, user.GetId(), findVcnUserByName(listed.GetUsers(), name).GetId())
	require.Nil(t, findVcnUserByName(listed.GetUsers(), legacyUser.GetName()))

	legacyListReq := &velez_api.ListVcnNamespaces_Request{}
	legacyListed, err := vpn.ListNamespaces(ctx, legacyListReq)
	require.NoError(t, err)
	require.Nil(t, findVcnUserByName(legacyListed.GetNamespaces(), name))

	verifyExternalVcnPreauthKeys(ctx, t, vpn, networkId, user.GetId())

	_, err = vpn.DeleteVcnNetworkUser(ctx, deleteReq)
	require.NoError(t, err)
	isDeleted = true

	listed, err = vpn.ListVcnNetworkUsers(ctx, listReq)
	require.NoError(t, err)
	require.Nil(t, findVcnUserByName(listed.GetUsers(), name))

	legacyListed, err = vpn.ListNamespaces(ctx, legacyListReq)
	require.NoError(t, err)
	require.Equal(t, legacyUser.GetId(), findVcnUserByName(legacyListed.GetNamespaces(), legacyUser.GetName()).GetId())
	require.Nil(t, findVcnUserByName(legacyListed.GetNamespaces(), name))
}

func createLegacyVcnUser(ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient, name string) *velez_api.Namespace {
	t.Helper()

	req := &velez_api.CreateVcnNamespace_Request{Name: name}
	created, err := vpn.CreateNamespace(ctx, req)
	require.NoError(t, err)
	user := created.GetNamespace()
	require.NotEmpty(t, user.GetId())
	require.Equal(t, name, user.GetName())

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cancel()

		deleteReq := &velez_api.DeleteVcnNamespace_Request{Id: user.GetId()}
		_, deleteErr := vpn.DeleteNamespace(cleanupCtx, deleteReq)
		require.NoError(t, deleteErr)
	})

	return user
}

func findVcnUserByName(users []*velez_api.Namespace, name string) *velez_api.Namespace {
	for _, user := range users {
		if user.GetName() == name {
			return user
		}
	}

	return nil
}

func verifyExternalVcnPreauthKeys(
	ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient, networkId, namespaceId string,
) {
	t.Helper()

	const lifetimeSeconds uint32 = 3600
	expiration := lifetimeSeconds
	createReq := &velez_api.CreateVcnPreauthKey_Request{
		NetworkId: networkId, NamespaceId: namespaceId,
		Reusable: true, Ephemeral: true, ExpirationSeconds: &expiration,
	}

	created, err := vpn.CreateVcnPreauthKey(ctx, createReq)
	require.NoError(t, err)
	key := created.GetKey()
	require.NotEmpty(t, key.GetId())
	require.NotEmpty(t, key.GetKey())
	require.Equal(t, namespaceId, key.GetNamespaceId())
	require.True(t, key.GetReusable())
	require.True(t, key.GetEphemeral())
	require.NotNil(t, key.GetExpiration())
	require.True(t, key.GetExpiration().AsTime().After(time.Now()))

	listReq := &velez_api.ListVcnPreauthKeys_Request{NetworkId: networkId, NamespaceId: namespaceId}
	listed, err := vpn.ListVcnPreauthKeys(ctx, listReq)
	require.NoError(t, err)
	require.Len(t, listed.GetKeys(), 1)
	require.Equal(t, key.GetId(), listed.GetKeys()[0].GetId())
	require.Equal(t, "***", listed.GetKeys()[0].GetKey())

	expireReq := &velez_api.ExpireVcnPreauthKey_Request{
		NetworkId: networkId, NamespaceId: namespaceId, Key: key.GetKey(),
	}

	_, err = vpn.ExpireVcnPreauthKey(ctx, expireReq)
	require.NoError(t, err)

	listed, err = vpn.ListVcnPreauthKeys(ctx, listReq)
	require.NoError(t, err)
	require.Len(t, listed.GetKeys(), 1)
	require.NotNil(t, listed.GetKeys()[0].GetExpiration())
	require.False(t, listed.GetKeys()[0].GetExpiration().AsTime().After(time.Now()))
}

func testVcnNetworkLifecycle(t *testing.T, env *TestEnvironment) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), vcnNetworkLifecycleTimeout)
	defer cancel()

	db := env.clusterDb(t)
	vpn := env.VpnClient()
	dockerClient := env.DockerClient()
	name := GetServiceName(t)
	created := deployVcnNetwork(ctx, t, vpn, name)
	getReq := &velez_api.GetVcnNetwork_Request{Id: created.GetId()}
	dropReq := &velez_api.DropVcnNetwork_Request{Id: created.GetId()}

	var isDropped bool
	t.Cleanup(func() {
		if isDropped {
			return
		}

		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cleanupCancel()

		_, err := vpn.DropNetwork(cleanupCtx, dropReq)
		if status.Code(err) != codes.NotFound {
			require.NoError(t, err)
		}
	})

	const storedContainerQuery = `SELECT container_id FROM velez.networks WHERE id = $1`

	var containerId string
	err := db.QueryRowContext(ctx, storedContainerQuery, created.GetId()).Scan(&containerId)
	require.NoError(t, err, "the deployed network must be stored in cluster Postgres")
	require.NotEmpty(t, containerId)

	inspected, err := dockerClient.ContainerInspect(ctx, containerId)
	require.NoError(t, err)
	require.NotNil(t, inspected.State)
	require.True(t, inspected.State.Running, "the deployed Headscale container must be running")

	listed := listVcnNetworks(ctx, t, vpn)
	require.Len(t, listed, 1)
	requireVcnNetworkDetails(t, created, listed[0])

	details, err := vpn.GetNetwork(ctx, getReq)
	require.NoError(t, err)
	requireVcnNetworkDetails(t, created, details.GetNetwork())
	require.Empty(t, details.GetPeers())

	verifyVcnNetworkKeyLifecycle(ctx, t, vpn, created, getReq)
	connectAndVerifyVcnNetworkPeer(ctx, t, env, created, getReq, name+"-app")

	_, err = vpn.DropNetwork(ctx, dropReq)
	require.NoError(t, err)
	isDropped = true

	_, err = dockerClient.ContainerInspect(ctx, containerId)
	require.True(t, errdefs.IsNotFound(err), "the Headscale container must be removed, got %v", err)

	err = db.QueryRowContext(ctx, storedContainerQuery, created.GetId()).Scan(&containerId)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.Empty(t, listVcnNetworks(ctx, t, vpn))
}

func newExternalVcnNetworkRequest(name, url, token string) *velez_api.CreateVcnNetwork_Request {
	return &velez_api.CreateVcnNetwork_Request{
		Name: name,
		Source: &velez_api.CreateVcnNetwork_Request_External{
			External: &velez_api.CreateVcnNetwork_External{Url: url, Token: token},
		},
	}
}

func newDeployedVcnNetworkRequest(name string) *velez_api.CreateVcnNetwork_Request {
	return &velez_api.CreateVcnNetwork_Request{
		Name: name,
		Source: &velez_api.CreateVcnNetwork_Request_Deploy{
			Deploy: &velez_api.CreateVcnNetwork_Deploy{},
		},
	}
}

func deployVcnNetwork(
	ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient, name string,
) *velez_api.VcnNetwork {
	t.Helper()

	gateway, err := dindGateway()
	require.NoError(t, err)

	// The default gRPC authority is the Velez container, while Headscale's
	// published port is reachable through the Docker host's gateway.
	deployCtx := metadata.AppendToOutgoingContext(ctx, "x-forwarded-host", gateway)
	req := newDeployedVcnNetworkRequest(name)
	resp, err := vpn.CreateNetwork(deployCtx, req)
	require.NoError(t, err)

	network := resp.GetNetwork()
	require.NotEmpty(t, network.GetId())
	require.Equal(t, name, network.GetName())
	require.Equal(t, "headscale", network.GetProvider())
	require.Equal(t, "deployed", network.GetSource())
	require.Equal(t, "vcn-"+name, network.GetServiceName())
	require.NotEmpty(t, network.GetUrl())
	require.NotNil(t, network.GetCreatedAt())

	return network
}

func listVcnNetworks(ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient) []*velez_api.VcnNetwork {
	t.Helper()

	req := &velez_api.ListVcnNetworks_Request{}
	response, err := vpn.ListNetworks(ctx, req)
	require.NoError(t, err)

	return response.GetNetworks()
}

func requireVcnNetworkDetails(t *testing.T, expected, actual *velez_api.VcnNetwork) {
	t.Helper()

	require.Equal(t, expected.GetId(), actual.GetId())
	require.Equal(t, expected.GetName(), actual.GetName())
	require.Equal(t, expected.GetProvider(), actual.GetProvider())
	require.Equal(t, expected.GetSource(), actual.GetSource())
	require.Equal(t, expected.GetUrl(), actual.GetUrl())
	require.Equal(t, expected.GetServiceName(), actual.GetServiceName())
}

func verifyVcnNetworkKeyLifecycle(
	ctx context.Context, t *testing.T, vpn velez_api.VcnApiClient,
	network *velez_api.VcnNetwork, getReq *velez_api.GetVcnNetwork_Request,
) {
	t.Helper()

	issueReq := &velez_api.IssueNetworkApiKey_Request{NetworkId: network.GetId()}
	issued, err := vpn.IssueNetworkApiKey(ctx, issueReq)
	require.NoError(t, err)

	key := issued.GetKey()
	prefix := issued.GetApiKey().GetPrefix()
	require.NotEmpty(t, key)
	require.NotEmpty(t, prefix)
	require.True(t, strings.HasPrefix(key, prefix+"."), "the issue response must pair the token with its prefix")

	before, err := vpn.GetNetwork(ctx, getReq)
	require.NoError(t, err)

	apiKey := findVcnApiKey(before.GetApiKeys(), prefix)
	require.NotNil(t, apiKey, "GetNetwork must list metadata for the issued key")
	require.NotNil(t, apiKey.GetExpiration())
	require.True(t, apiKey.GetExpiration().AsTime().After(time.Now()))
	require.Equal(t, http.StatusOK, vcnHeadscaleAuthStatus(ctx, t, network.GetUrl(), key))

	expireReq := &velez_api.ExpireNetworkApiKey_Request{NetworkId: network.GetId(), Prefix: prefix}
	_, err = vpn.ExpireNetworkApiKey(ctx, expireReq)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, vcnHeadscaleAuthStatus(ctx, t, network.GetUrl(), key))

	after, err := vpn.GetNetwork(ctx, getReq)
	require.NoError(t, err)

	apiKey = findVcnApiKey(after.GetApiKeys(), prefix)
	if apiKey != nil {
		require.NotNil(t, apiKey.GetExpiration())
		require.True(t, apiKey.GetExpiration().AsTime().Before(time.Now()), "listed metadata must mark the key expired")
	}
}

func findVcnApiKey(keys []*velez_api.NetworkApiKey, prefix string) *velez_api.NetworkApiKey {
	for _, key := range keys {
		if key.GetPrefix() == prefix {
			return key
		}
	}

	return nil
}

func vcnHeadscaleAuthStatus(ctx context.Context, t *testing.T, loginUrl, key string) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(ctx, vcnNetworkRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginUrl+"/api/v1/user", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := dindHttpClient().Do(req)
	require.NoError(t, err)
	defer common.CloseWithLog(resp.Body.Close, "Headscale key check response")

	return resp.StatusCode
}

func connectAndVerifyVcnNetworkPeer(
	ctx context.Context, t *testing.T, env *TestEnvironment, network *velez_api.VcnNetwork,
	getReq *velez_api.GetVcnNetwork_Request, serviceName string,
) {
	t.Helper()

	smerd := newHelloWorldRequest(serviceName)
	env.CreateSmerd(t, smerd)

	vpn := env.VpnClient()
	dockerClient := env.DockerClient()
	sidecarName := serviceName + "-" + patterns.TailscaleSidecarSuffix
	peerHost := strings.ReplaceAll(sidecarName, "_", "-")
	networkId := network.GetId()

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), vcnNetworkRequestTimeout)
		defer cancel()

		removeOpts := container.RemoveOptions{Force: true, RemoveVolumes: true}
		err := dockerClient.ContainerRemove(cleanupCtx, sidecarName, removeOpts)
		if !errdefs.IsNotFound(err) {
			require.NoError(t, err)
		}

		err = dockerClient.VolumeRemove(cleanupCtx, sidecarName, true)
		if !errdefs.IsNotFound(err) {
			require.NoError(t, err)
		}
	})

	req := newVcnConnectServiceRequest(serviceName, networkId)
	_, err := vpn.ConnectService(ctx, req)
	require.NoError(t, err)

	sidecar, err := dockerClient.ContainerInspect(ctx, sidecarName)
	require.NoError(t, err)
	require.NotNil(t, sidecar.State)
	require.True(t, sidecar.State.Running)
	require.NotNil(t, sidecar.Config)

	var loginArg string
	for _, envVar := range sidecar.Config.Env {
		value, found := strings.CutPrefix(envVar, "TS_EXTRA_ARGS=")
		if found {
			loginArg = value

			break
		}
	}

	require.Equal(t, "--login-server="+network.GetUrl(), loginArg)

	var peerId string

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		pollCtx, cancel := context.WithTimeout(ctx, vcnNetworkRequestTimeout)
		defer cancel()

		details, err := vpn.GetNetwork(pollCtx, getReq)
		require.NoError(c, err)
		require.Len(c, details.GetPeers(), 1)

		peer := details.GetPeers()[0]
		require.Equal(c, peerHost, peer.GetHost())
		require.NotEmpty(c, peer.GetId())
		require.NotEmpty(c, peer.GetIpAddresses())
		peerId = peer.GetId()
	}, vpnSidecarJoinTimeout, time.Second, "the sidecar must register in the selected named network")
	stopOpts := container.StopOptions{}
	err = dockerClient.ContainerStop(ctx, sidecarName, stopOpts)
	require.NoError(t, err)

	removeReq := &velez_api.RemoveVcnPeer_Request{NetworkId: networkId, PeerId: peerId}
	_, err = vpn.RemoveVcnPeer(ctx, removeReq)
	require.NoError(t, err)

	details, err := vpn.GetNetwork(ctx, getReq)
	require.NoError(t, err)
	require.Empty(t, details.GetPeers())

}

func newVcnConnectServiceRequest(serviceName, networkId string) *velez_api.ConnectService_Request {
	return &velez_api.ConnectService_Request{
		ServiceName: serviceName,
		NetworkId:   &networkId,
	}
}
