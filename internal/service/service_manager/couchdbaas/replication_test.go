package couchdbaas

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"go.redsock.ru/rerrors"
)

func TestNormalizeSourceURL(t *testing.T) {
	got, err := normalizeSourceURL(" http://100.64.0.9:5984/ ")
	require.NoError(t, err)
	require.Equal(t, "http://100.64.0.9:5984", got)

	_, err = normalizeSourceURL("")
	require.Error(t, err)

	for _, bad := range []string{"ftp://host:21", "http://", "not-a-url", "http://admin:secret@100.64.0.9:5984"} {
		_, err = normalizeSourceURL(bad)
		require.Error(t, err, bad)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestParseExecCurlOutput(t *testing.T) {
	payload := []byte(`{membersKey:{"names":["Ольга"]}}`)
	encoded := base64.StdEncoding.EncodeToString(payload)
	out := []byte(encoded + "\n0:200\n")

	status, body, err := parseExecCurlOutput(out)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, payload, body)

	_, _, err = parseExecCurlOutput([]byte("\n7:000"))
	require.Error(t, err)

	_, _, err = parseExecCurlOutput([]byte("garbage"))
	require.Error(t, err)
}

func TestDesiredDatabases(t *testing.T) {
	src := []string{usersDBName, replicatorDBName, bDBName, aDBName}

	on := desiredDatabases(src, replicationConfigDoc{ReplicateSecurity: true})
	require.Equal(t, []string{aDBName, bDBName, "_users"}, on)

	off := desiredDatabases(src, replicationConfigDoc{ReplicateSecurity: false})
	require.Equal(t, []string{aDBName, bDBName}, off)

	subset := desiredDatabases(src, replicationConfigDoc{
		ReplicateSecurity: true,
		Databases:         []string{bDBName, bDBName, "_replicator", " "},
	})
	require.Equal(t, []string{bDBName, "_users"}, subset)
}

const (
	srcTestPass = "pw-src"
	membersKey  = "members"
	aDBName     = "a_db"
	bDBName     = "b_db"
)

type fakeCouchServer struct {
	mu           sync.Mutex
	uuid         string
	user         string
	pass         string
	dbs          map[string]uint64
	security     map[string]map[string]any
	replDocs     map[string]map[string]any
	configDoc    map[string]any
	replPutCount int
}

func newFakeCouchServer(uuid, user, pass string) *fakeCouchServer {
	return &fakeCouchServer{
		uuid:     uuid,
		user:     user,
		pass:     pass,
		dbs:      map[string]uint64{},
		security: map[string]map[string]any{},
		replDocs: map[string]map[string]any{},
	}
}

func (f *fakeCouchServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")

		u, p, hasAuth := r.BasicAuth()
		authed := hasAuth && u == f.user && p == f.pass

		path := r.URL.Path
		switch {
		case r.Method == http.MethodGet && path == "/":
			mustEncodeTestJSON(w, map[string]any{"uuid": f.uuid})

			return
		case r.Method == http.MethodGet && path == "/_all_dbs":
			if !authed {
				w.WriteHeader(http.StatusUnauthorized)

				_, _ = w.Write([]byte(`{"error":"unauthorized"}`))

				return
			}

			names := make([]string, 0, len(f.dbs))
			for k := range f.dbs {
				names = append(names, k)
			}

			mustEncodeTestJSON(w, names)

			return
		case r.Method == http.MethodGet && path == "/_replicator/_all_docs":
			rows := make([]map[string]any, 0)
			for id, doc := range f.replDocs {
				rows = append(rows, map[string]any{
					"id": id, "key": id, "value": map[string]any{"rev": doc["_rev"]}, "doc": doc,
				})
			}

			mustEncodeTestJSON(w, map[string]any{"rows": rows})

			return
		case strings.HasPrefix(path, "/_replicator/"):
			f.handleReplicator(w, r, strings.TrimPrefix(path, "/_replicator/"))

			return
		case strings.HasPrefix(path, "/"+replicationConfigDB):
			f.handleVelezConfig(w, r, path)

			return
		}

		f.handleDBRoute(w, r)
	})
}

func (f *fakeCouchServer) handleDBRoute(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	db := strings.TrimPrefix(path, "/")

	if before, ok := strings.CutSuffix(db, "/_security"); ok {
		name := before
		if r.Method == http.MethodGet {
			sec, ok := f.security[name]
			if !ok {
				sec = map[string]any{membersKey: map[string]any{"roles": []any{"_admin"}}}
			}

			mustEncodeTestJSON(w, sec)

			return
		}

		if r.Method == http.MethodPut {
			var sec map[string]any

			_ = json.NewDecoder(r.Body).Decode(&sec)
			f.security[name] = sec

			w.WriteHeader(http.StatusOK)

			_, _ = w.Write([]byte(`{"ok":true}`))

			return
		}
	}

	count, ok := f.dbs[db]
	if r.Method == http.MethodPut {
		if !ok {
			f.dbs[db] = 0

			w.WriteHeader(http.StatusCreated)

			_, _ = w.Write([]byte(`{"ok":true}`))
		} else {
			w.WriteHeader(http.StatusPreconditionFailed)

			_, _ = w.Write([]byte(`{"error":"file_exists"}`))
		}

		return
	}

	if !ok {
		w.WriteHeader(http.StatusNotFound)

		_, _ = w.Write([]byte(`{"error":"not_found"}`))

		return
	}

	mustEncodeTestJSON(w, map[string]any{"db_name": db, "doc_count": count})
}

func (f *fakeCouchServer) handleReplicator(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method == http.MethodGet {
		doc, ok := f.replDocs[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)

			_, _ = w.Write([]byte(`{"error":"not_found"}`))

			return
		}

		mustEncodeTestJSON(w, doc)

		return
	}

	if r.Method == http.MethodPut {
		f.replPutCount++

		var doc map[string]any

		_ = json.NewDecoder(r.Body).Decode(&doc)
		doc["_rev"] = fmt.Sprintf("%d-rev", f.replPutCount)
		doc["_replication_state"] = "triggered"
		f.replDocs[id] = doc

		w.WriteHeader(http.StatusCreated)

		_, _ = w.Write([]byte(`{"ok":true}`))

		return
	}

	if r.Method == http.MethodDelete {
		delete(f.replDocs, id)
		w.WriteHeader(http.StatusOK)

		_, _ = w.Write([]byte(`{"ok":true}`))
	}
}

func (f *fakeCouchServer) handleVelezConfig(w http.ResponseWriter, r *http.Request, path string) {
	if path == "/"+replicationConfigDB {
		w.WriteHeader(http.StatusCreated)

		_, _ = w.Write([]byte(`{"ok":true}`))

		return
	}

	if r.Method == http.MethodGet {
		if f.configDoc == nil {
			w.WriteHeader(http.StatusNotFound)

			_, _ = w.Write([]byte(`{"error":"not_found"}`))

			return
		}

		mustEncodeTestJSON(w, f.configDoc)

		return
	}

	if r.Method == http.MethodPut {
		var doc map[string]any

		_ = json.NewDecoder(r.Body).Decode(&doc)
		doc["_rev"] = "cfg-1"
		f.configDoc = doc

		w.WriteHeader(http.StatusCreated)

		_, _ = w.Write([]byte(`{"ok":true}`))

		return
	}

	if r.Method == http.MethodDelete {
		f.configDoc = nil

		w.WriteHeader(http.StatusOK)
	}
}

type httpTestCouchClient struct {
	client     *http.Client
	targetBase string
}

func (c *httpTestCouchClient) Do(
	ctx context.Context, method, baseURL, username, password, path string, body []byte,
) (int, []byte, error) {
	if baseURL == localCouchBaseURL {
		baseURL = c.targetBase
	}

	var reader *bytes.Reader

	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(baseURL, "/")+path, reader)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	if username != "" {
		req.SetBasicAuth(username, password)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	defer func() { _ = resp.Body.Close() }()

	buf := new(bytes.Buffer)

	_, _ = buf.ReadFrom(resp.Body)

	return resp.StatusCode, buf.Bytes(), nil
}

func TestReplicationRunner_SecurityToggleAndIdempotency(t *testing.T) {
	src := newFakeCouchServer("uuid-src", defaultAdminUsername, srcTestPass)

	src.dbs["notes"] = 10
	src.dbs["private_notes"] = 4
	src.security["notes"] = map[string]any{membersKey: map[string]any{"names": []any{"AlexSkilled"}}}

	srcSrv := httptest.NewServer(src.handler())

	defer srcSrv.Close()

	tgt := newFakeCouchServer("uuid-tgt", defaultAdminUsername, "pw-tgt")

	tgt.replDocs["user-existing-rep"] = map[string]any{"_id": "user-existing-rep", "_rev": "1-x"}

	tgtSrv := httptest.NewServer(tgt.handler())

	defer tgtSrv.Close()

	ctx := context.Background()
	hc := &httpTestCouchClient{client: srcSrv.Client(), targetBase: tgtSrv.URL}
	target := couchTarget{adminUser: defaultAdminUsername, adminPass: "pw-tgt"}

	repSec := true
	cfg := replicationConfigDoc{
		ID:                replicationConfigDocID,
		SourceURL:         srcSrv.URL,
		SourceUsername:    defaultAdminUsername,
		ReplicateSecurity: repSec,
	}

	runner := &replicationRunner{hc: hc, target: target, cfg: cfg, srcPass: srcTestPass}

	err := runner.saveConfig(ctx)
	require.NoError(t, err)

	sourceDBs, err := runner.preflight(ctx)
	require.NoError(t, err)

	res, err := runner.syncWithSourceDBs(ctx, true, sourceDBs)
	require.NoError(t, err)
	require.True(t, res.GetInSync())

	require.Contains(t, tgt.replDocs, "velez-mirror-notes")
	require.Contains(t, tgt.replDocs, "velez-mirror-private_notes")
	require.Contains(t, tgt.replDocs, "velez-mirror-_users")
	require.Contains(t, tgt.replDocs, "user-existing-rep")
	require.Equal(t, src.security["notes"], tgt.security["notes"])

	writesAfterFirst := tgt.replPutCount
	res2, err := runner.syncWithSourceDBs(ctx, true, sourceDBs)
	require.NoError(t, err)
	require.True(t, res2.GetInSync())
	require.Equal(t, writesAfterFirst, tgt.replPutCount, "unchanged replicator docs must not be rewritten")

	runner.cfg.ReplicateSecurity = false

	res3, err := runner.syncWithSourceDBs(ctx, true, sourceDBs)
	require.NoError(t, err)
	require.NotContains(t, tgt.replDocs, "velez-mirror-_users")
	require.Contains(t, tgt.replDocs, "velez-mirror-notes")
	require.False(t, res3.GetReplicateSecurity())

	secBefore, err := json.Marshal(tgt.security["notes"])
	require.NoError(t, err)

	src.security["notes"] = map[string]any{membersKey: map[string]any{"names": []any{"SomeoneElse"}}}
	_, err = runner.syncWithSourceDBs(ctx, true, sourceDBs)
	require.NoError(t, err)

	secAfter, err := json.Marshal(tgt.security["notes"])
	require.NoError(t, err)
	require.JSONEq(t, string(secBefore), string(secAfter), "toggle off must not touch _security")

	srcWrong := &replicationRunner{hc: hc, target: target, cfg: cfg, srcPass: "bad-pass"}

	_, err = srcWrong.preflight(ctx)
	require.Error(t, err)

	tgtSelfSrv := httptest.NewServer(src.handler())
	defer tgtSelfSrv.Close()

	selfRunner := &replicationRunner{
		hc:     &httpTestCouchClient{client: srcSrv.Client(), targetBase: tgtSelfSrv.URL},
		target: couchTarget{adminUser: defaultAdminUsername, adminPass: srcTestPass},
		cfg:    cfg, srcPass: srcTestPass,
	}

	_, err = selfRunner.preflight(ctx)
	require.Error(t, err)
	require.ErrorContains(t, err, "same CouchDB")
}

func mustEncodeTestJSON(w http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	_, _ = w.Write(data)
}
