//go:build e2e_full

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

type CouchdbReplicationSuite struct {
	suite.Suite

	plane Plane
}

//nolint:tparallel // The suite method runs under RunPlaneSuite like other suites.
func Test_CouchdbReplication(t *testing.T) {
	t.Parallel()

	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &CouchdbReplicationSuite{plane: plane}
	})
}

func (s *CouchdbReplicationSuite) Test_MirrorsDocsUsersAndSecurityWithToggle() {
	t := s.T()
	ctx := t.Context()

	env := s.plane.NewEnvironment(t)
	cdb := velez_api.NewCouchdbAPIClient(env.grpcConn)
	httpClient := env.DindHttpClient()

	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	srcBare := "e2esrc" + suffix
	tgtBare := "e2etgt" + suffix

	srcName := "couchdb_" + srcBare
	tgtName := "couchdb_" + tgtBare

	srcCreds := createCouchdbForReplication(t, env, cdb, srcBare)
	tgtCreds := createCouchdbForReplication(t, env, cdb, tgtBare)

	// Both containers are on the shared environment network even with unpublished
	// host ports; Velez reaches them via exec curl inside the target container.
	srcURL := sharedNetworkCouchURL(t, env, srcName, tgtName)
	tgtLocalURL := sharedNetworkCouchURL(t, env, tgtName, srcName)

	admin := srcCreds.GetAdminUsername()
	srcPass := srcCreds.GetAdminPassword()
	tgtPass := tgtCreds.GetAdminPassword()

	srcStatus, _, err := couchHTTP(t, httpClient, http.MethodGet, srcURL+"/_up", admin, srcPass, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, srcStatus)

	require.Eventually(t, func() bool {
		st, _, putErr := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/vault_a", admin, srcPass, nil)
		if putErr != nil || (st != http.StatusCreated && st != http.StatusAccepted && st != http.StatusPreconditionFailed) {
			return false
		}
		getSt, _, getErr := couchHTTP(t, httpClient, http.MethodGet, srcURL+"/vault_a", admin, srcPass, nil)
		return getErr == nil && getSt == http.StatusOK
	}, 30*time.Second, time.Second, "source vault_a database must become ready")

	for _, docID := range []string{"doc1", "doc2"} {
		putSt, _, putErr := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/vault_a/"+docID, admin, srcPass, []byte(`{"v":"`+docID+`"}`))
		require.NoError(t, putErr)
		require.Equal(t, http.StatusCreated, putSt)
	}

	secBody := []byte(`{"members":{"names":["reader_e2e"],"roles":[]},"admins":{"names":[],"roles":["_admin"]}}`)
	secSt, _, err := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/vault_a/_security", admin, srcPass, secBody)
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusAccepted}, secSt)

	usersCreateSt, _, uCreateErr := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/_users", admin, srcPass, nil)
	require.NoError(t, uCreateErr)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusPreconditionFailed}, usersCreateSt)

	userDoc := []byte(`{"name":"reader_e2e","password":"ReaderPass123!","roles":[],"type":"user"}`)
	uSt, uBody, err := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/_users/org.couchdb.user:reader_e2e", admin, srcPass, userDoc)
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusAccepted}, uSt, string(uBody))

	setupReq := &velez_api.SetupCouchdbReplication_Request{
		TargetInstance:    tgtBare,
		SourceUrl:         srcURL,
		SourceUsername:    goproto.String(admin),
		SourcePassword:    goproto.String(srcPass),
		ReplicateSecurity: goproto.Bool(true),
	}
	_, err = cdb.SetupCouchdbReplication(ctx, setupReq)
	require.NoError(t, err)

	ok := false
	lastDiag := ""
	deadline := time.Now().Add(60 * time.Second)

	for time.Now().Before(deadline) {
		st, stErr := cdb.GetCouchdbReplicationStatus(ctx, &velez_api.GetCouchdbReplicationStatus_Request{TargetInstance: tgtBare})
		if stErr != nil {
			lastDiag = "status rpc err: " + stErr.Error()
			time.Sleep(2 * time.Second)
			continue
		}

		docSt, docBody, _ := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/vault_a", tgtCreds.GetAdminUsername(), tgtPass, nil)
		var info struct {
			DocCount int `json:"doc_count"`
		}
		_ = json.Unmarshal(docBody, &info)

		uSt, _, _ := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/_users/org.couchdb.user:reader_e2e", tgtCreds.GetAdminUsername(), tgtPass, nil)
		_, tgtSec, _ := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/vault_a/_security", tgtCreds.GetAdminUsername(), tgtPass, nil)

		if st.GetConfigured() && st.GetReplicateSecurity() && st.GetInSync() &&
			docSt == http.StatusOK && info.DocCount == 2 && uSt == http.StatusOK &&
			strings.Contains(string(tgtSec), "reader_e2e") {
			ok = true
			break
		}

		lastDiag = fmt.Sprintf("status=%s docSt=%d docCount=%d uSt=%d sec=%s", st.String(), docSt, info.DocCount, uSt, string(tgtSec))
		time.Sleep(2 * time.Second)
	}

	if !ok {
		_, tasksBody, _ := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/_active_tasks", tgtCreds.GetAdminUsername(), tgtPass, nil)
		_, replBody, _ := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/_replicator/_all_docs?include_docs=true", tgtCreds.GetAdminUsername(), tgtPass, nil)
		lastDiag += "\nactive_tasks=" + string(tasksBody) + "\nreplicator_docs=" + string(replBody)
	}

	require.True(t, ok, lastDiag)

	// Live document replication after initial sync.
	doc3St, _, err := couchHTTP(t, httpClient, http.MethodPut, srcURL+"/vault_a/doc3", admin, srcPass, []byte(`{"v":"doc3"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, doc3St)
	require.Eventually(t, func() bool {
		st, _, gErr := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/vault_a/doc3", tgtCreds.GetAdminUsername(), tgtPass, nil)
		return gErr == nil && st == http.StatusOK
	}, 30*time.Second, time.Second)

	// Toggle security off: omitting source_password reuses the stored secret.
	offReq := &velez_api.SetupCouchdbReplication_Request{
		TargetInstance:    tgtBare,
		SourceUrl:         srcURL,
		ReplicateSecurity: goproto.Bool(false),
	}
	_, err = cdb.SetupCouchdbReplication(ctx, offReq)
	require.NoError(t, err)

	_, repBody, err := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/_replicator/_all_docs", tgtCreds.GetAdminUsername(), tgtPass, nil)
	require.NoError(t, err)
	require.NotContains(t, string(repBody), "velez-mirror-_users")
	require.Contains(t, string(repBody), "velez-mirror-vault_a")

	keepSt, _, err := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/vault_a/doc1", tgtCreds.GetAdminUsername(), tgtPass, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, keepSt)

	stOff, err := cdb.GetCouchdbReplicationStatus(ctx, &velez_api.GetCouchdbReplicationStatus_Request{TargetInstance: tgtBare})
	require.NoError(t, err)
	require.True(t, stOff.GetConfigured())
	require.False(t, stOff.GetReplicateSecurity())
	require.NotContains(t, stOff.String(), srcPass, "replication status RPC must never leak the source password")

	_, err = cdb.DeleteCouchdbReplication(ctx, &velez_api.DeleteCouchdbReplication_Request{TargetInstance: tgtBare})
	require.NoError(t, err)

	stDel, err := cdb.GetCouchdbReplicationStatus(ctx, &velez_api.GetCouchdbReplicationStatus_Request{TargetInstance: tgtBare})
	require.NoError(t, err)
	require.False(t, stDel.GetConfigured())

	_, afterDelBody, err := couchHTTP(t, httpClient, http.MethodGet, tgtLocalURL+"/_replicator/_all_docs", tgtCreds.GetAdminUsername(), tgtPass, nil)
	require.NoError(t, err)
	require.NotContains(t, string(afterDelBody), "velez-mirror-")

	dropCouchdbAndAwait(t, env, cdb, tgtBare)
	dropCouchdbAndAwait(t, env, cdb, srcBare)
}

func createCouchdbForReplication(
	t *testing.T, env *TestEnvironment, cdb velez_api.CouchdbAPIClient, bare string,
) *velez_api.GetCouchdbInstanceCredentials_Response {
	t.Helper()

	notPub := false
	req := &velez_api.CreateCouchdbInstance_Request{
		Name:            bare,
		IsPortPublished: &notPub,
	}
	resp, err := cdb.CreateCouchdbInstance(t.Context(), req)
	require.NoError(t, err)

	task := env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())

	credReq := &velez_api.GetCouchdbInstanceCredentials_Request{Name: "couchdb_" + bare}
	creds, err := cdb.GetCouchdbInstanceCredentials(t.Context(), credReq)
	require.NoError(t, err)
	require.NotEmpty(t, creds.GetAdminPassword())

	return creds
}

func dropCouchdbAndAwait(t *testing.T, env *TestEnvironment, cdb velez_api.CouchdbAPIClient, bare string) {
	t.Helper()

	resp, err := cdb.DropCouchdbInstance(t.Context(), &velez_api.DropCouchdbInstance_Request{Name: bare})
	require.NoError(t, err)
	task := env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
}

func sharedNetworkCouchURL(t *testing.T, env *TestEnvironment, containerService, otherService string) string {
	t.Helper()

	inspectNet := func(svc string) map[string]string {
		opts := container.ListOptions{
			All:     true,
			Filters: filters.NewArgs(filters.Arg("label", labels.VervServiceLabel+"="+svc)),
		}
		list, err := env.DockerClient().ContainerList(t.Context(), opts)
		require.NoError(t, err)

		for _, c := range list {
			if c.Labels[labels.VervServiceLabel] != svc || c.Labels[labels.Sidecar] == "true" {
				continue
			}
			ins, insErr := env.DockerClient().ContainerInspect(t.Context(), c.ID)
			require.NoError(t, insErr)

			out := map[string]string{}
			if ins.NetworkSettings != nil {
				for netName, ep := range ins.NetworkSettings.Networks {
					if ep != nil && ep.IPAddress != "" {
						out[netName] = ep.IPAddress
					}
				}
			}

			return out
		}
		require.FailNow(t, "couchdb container not found for service "+svc)

		return nil
	}

	cNet := inspectNet(containerService)
	otherNets := inspectNet(otherService)
	for netName, ip := range cNet {
		if _, shared := otherNets[netName]; shared {
			return fmt.Sprintf("http://%s:5984", ip)
		}
	}

	require.FailNow(t, "no shared network between couchdb containers", containerService, otherService)

	return ""
}

func couchHTTP(t *testing.T, hc *http.Client, method, url, user, pass string, body []byte) (int, []byte, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}

	return resp.StatusCode, data, nil
}
