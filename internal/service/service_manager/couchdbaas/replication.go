package couchdbaas

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	replicationConfigDB          = "velez_replication"
	replicationConfigDocID       = "replication"
	replicatorDocPrefix          = "velez-mirror-"
	replicatorDBName             = "_replicator"
	usersDBName                  = "_users"
	globalChangesDBName          = "_global_changes"
	localCouchBaseURL            = "http://127.0.0.1:5984"
	couchdbRunningState          = "running"
	maxStatusSnippetLen          = 200
	replicationReconcileInterval = 30 * time.Second
	replicationInitialDelay      = 15 * time.Second
	execCurlScript               = `f=$(mktemp) || exit 1
code=$(curl -sS --max-time 20 "$@" -o "$f" -w "%{http_code}" 2>/dev/null)
rc=$?
if [ $rc -eq 0 ]; then base64 -w0 "$f"; fi
rm -f "$f"
printf "
%s:%s" "$rc" "$code"`
)

// execCurlScript runs curl with "$@" args, base64-encodes the body so
// dockerRuntime.Exec's ASCII filter cannot corrupt non-ASCII JSON, and appends
// a final "\n<curlExit>:<httpStatus>" marker line. stderr is discarded so it
// never contaminates the payload.

type couchHTTPClient interface {
	Do(ctx context.Context, method, baseURL, username, password, path string, body []byte) (int, []byte, error)
}

type execCouchHTTPClient struct {
	runtime     container_runtime.ContainerRuntime
	containerID string
}

func (c *execCouchHTTPClient) Do(
	ctx context.Context, method, baseURL, username, password, path string, body []byte,
) (int, []byte, error) {
	fullURL := strings.TrimRight(baseURL, "/") + path
	args := make([]string, 0)

	if username != "" {
		args = append(args, "-u", username+":"+password)
	}

	args = append(args, "-X", method)
	if body != nil {
		args = append(args, "-H", "Content-Type: application/json", "--data-binary", string(body))
	}

	args = append(args, fullURL)

	cmd := append([]string{"sh", "-c", execCurlScript, "velez"}, args...)
	execCfg := container.ExecOptions{Cmd: cmd, AttachStdout: true}

	out, _, err := c.runtime.Exec(ctx, c.containerID, execCfg)
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error executing couchdb http request in target container")
	}

	status, respBody, err := parseExecCurlOutput(out)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	return status, respBody, nil
}

func parseExecCurlOutput(out []byte) (int, []byte, error) {
	trimmedOut := bytes.TrimRight(out, "\r\n")
	idx := bytes.LastIndexByte(trimmedOut, '\n')

	if idx < 0 {
		return 0, nil, rerrors.New("unexpected response format from couchdb exec transport")
	}

	meta := strings.TrimSpace(string(trimmedOut[idx+1:]))
	rcPart, codePart, ok := strings.Cut(meta, ":")

	if !ok {
		return 0, nil, rerrors.New("unexpected status marker from couchdb exec transport")
	}

	rc, err := strconv.Atoi(strings.TrimSpace(rcPart))
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error parsing curl exit code")
	}

	status, err := strconv.Atoi(strings.TrimSpace(codePart))
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error parsing http status code")
	}

	if rc != 0 {
		return 0, nil, rerrors.New("curl request failed with exit code " + strconv.Itoa(rc))
	}

	decoded, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(trimmedOut[:idx])))
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error decoding base64 couchdb response")
	}

	return status, decoded, nil
}

type replicationConfigDoc struct {
	ID                string   `json:"_id"`
	Rev               string   `json:"_rev,omitempty"`
	SourceURL         string   `json:"source_url"`
	SourceUsername    string   `json:"source_username"`
	ReplicateSecurity bool     `json:"replicate_security"`
	Databases         []string `json:"databases,omitempty"`
}

type couchTarget struct {
	serviceName string
	bareName    string
	adminUser   string
	adminPass   string
}

func normalizeSourceURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceRequired)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceInvalid)
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceInvalid)
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""

	return strings.TrimRight(parsed.String(), "/"), nil
}

func basicAuthHeader(username, password string) string {
	creds := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))

	return "Basic " + creds
}

func dbEndpoint(baseURL, db, authHeader string) map[string]any {
	cleanURL := strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(db)

	return map[string]any{
		"url":     cleanURL,
		"headers": map[string]string{"Authorization": authHeader},
	}
}

func cleanDBURL(baseURL, db string) string {
	return strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(db)
}

func endpointInfo(v any) (string, string) {
	switch ep := v.(type) {
	case string:
		return strings.TrimRight(ep, "/"), ""
	case map[string]any:
		u, _ := ep["url"].(string)
		auth := ""

		if headers, ok := ep["headers"].(map[string]any); ok {
			for k, val := range headers {
				if strings.EqualFold(k, "Authorization") {
					auth, _ = val.(string)
				}
			}
		}

		return strings.TrimRight(u, "/"), auth
	}

	return "", ""
}

func desiredDatabases(sourceDBs []string, cfg replicationConfigDoc) []string {
	var out []string

	if len(cfg.Databases) > 0 {
		for _, name := range cfg.Databases {
			trimmed := strings.TrimSpace(name)
			if trimmed == "" || strings.HasPrefix(trimmed, "_") || slices.Contains(out, trimmed) {
				continue
			}

			out = append(out, trimmed)
		}
	} else {
		for _, name := range sourceDBs {
			if name == "" || strings.HasPrefix(name, "_") || name == replicationConfigDB || slices.Contains(out, name) {
				continue
			}

			out = append(out, name)
		}

		slices.Sort(out)
	}

	if cfg.ReplicateSecurity && !slices.Contains(out, usersDBName) {
		out = append(out, usersDBName)
	}

	return out
}

func replicatorDocMatches(doc map[string]any, srcURL, srcAuth, tgtURL, tgtAuth string) bool {
	if doc == nil {
		return false
	}

	continuous, _ := doc["continuous"].(bool)
	createTarget, _ := doc["create_target"].(bool)
	gotSrcURL, gotSrcAuth := endpointInfo(doc["source"])
	gotTgtURL, gotTgtAuth := endpointInfo(doc["target"])

	return gotSrcURL == strings.TrimRight(srcURL, "/") && gotSrcAuth == srcAuth &&
		gotTgtURL == strings.TrimRight(tgtURL, "/") && gotTgtAuth == tgtAuth &&
		continuous && createTarget
}

func securityEqual(a, b []byte) bool {
	var left, right any

	errA := json.Unmarshal(a, &left)
	errB := json.Unmarshal(b, &right)

	if errA != nil || errB != nil {
		return bytes.Equal(a, b)
	}

	return reflect.DeepEqual(left, right)
}

func (s *Service) resolveCouchTarget(
	ctx context.Context, instanceName string,
) (couchTarget, couchHTTPClient, error) {
	if strings.TrimSpace(instanceName) == "" {
		return couchTarget{}, nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	serviceName := normalizeServiceName(instanceName)
	bareName := strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)

	svc, err := s.vervServices.Get(ctx, domain.GetServiceReq{Name: serviceName})
	if err != nil {
		return couchTarget{}, nil, rerrors.Wrap(err, "error getting couchdb service")
	}

	rt, err := s.runtime.Runtime(ctx, svc.Env)
	if err != nil {
		return couchTarget{}, nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{
		Environment: svc.Env,
		Label:       map[string]string{labels.VervServiceLabel: serviceName},
	}

	containers, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return couchTarget{}, nil, rerrors.Wrap(err, "error listing couchdb containers")
	}

	containerID := ""

	for _, c := range containers {
		if c.Labels[labels.VervServiceLabel] != serviceName || c.Labels[labels.Sidecar] == labelTrue {
			continue
		}

		if containerID == "" || c.State == couchdbRunningState {
			containerID = c.ID
		}

		if c.State == couchdbRunningState {
			break
		}
	}

	if containerID == "" {
		return couchTarget{}, nil, rerrors.Wrap(user_errors.ErrNotFound, "couchdb container not found")
	}

	info, found, err := rt.Inspect(ctx, containerID)
	if err != nil || !found {
		return couchTarget{}, nil, rerrors.Wrap(user_errors.ErrNotFound, "couchdb container not found")
	}

	env := map[string]string{}

	if info.Config != nil {
		for _, kv := range info.Config.Env {
			k, v, ok := strings.Cut(kv, "=")
			if ok {
				env[k] = v
			}
		}
	}

	adminUser := env["COUCHDB_USER"]
	if adminUser == "" {
		adminUser = defaultAdminUsername
	}

	adminPass := env["COUCHDB_PASSWORD"]
	if adminPass == "" {
		adminPass, err = s.secrets.Get(ctx, domain.CouchdbAdminPasswordSecretRef(bareName))
		if err != nil {
			return couchTarget{}, nil, rerrors.Wrap(user_errors.ErrCouchdbCredentialsRequired)
		}
	}

	target := couchTarget{
		serviceName: serviceName,
		bareName:    bareName,
		adminUser:   adminUser,
		adminPass:   adminPass,
	}

	return target, s.newCouchHTTPClient(rt, containerID), nil
}

type allDocsRow struct {
	ID    string `json:"id"`
	Value struct {
		Rev string `json:"rev"`
	} `json:"value"`
	Doc map[string]any `json:"doc"`
}

type replicationRunner struct {
	hc      couchHTTPClient
	target  couchTarget
	cfg     replicationConfigDoc
	srcPass string
}

func (r *replicationRunner) doTarget(
	ctx context.Context, method, path string, body []byte,
) (int, []byte, error) {
	status, respBody, err := r.hc.Do(ctx, method, localCouchBaseURL, r.target.adminUser, r.target.adminPass, path, body)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	return status, respBody, nil
}

func (r *replicationRunner) doSource(
	ctx context.Context, method, path string, body []byte,
) (int, []byte, error) {
	status, respBody, err := r.hc.Do(ctx, method, r.cfg.SourceURL, r.cfg.SourceUsername, r.srcPass, path, body)
	if err != nil {
		return 0, nil, rerrors.Wrap(err)
	}

	return status, respBody, nil
}

func isCreateOK(status int) bool {
	return status == http.StatusCreated || status == http.StatusAccepted || status == http.StatusPreconditionFailed
}

func isWriteOK(status int) bool {
	return status == http.StatusOK || status == http.StatusCreated || status == http.StatusAccepted
}

func couchStatusError(status int, body []byte) error {
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > maxStatusSnippetLen {
		snippet = snippet[:maxStatusSnippetLen]
	}

	return rerrors.New("couchdb returned status " + strconv.Itoa(status) + ": " + snippet)
}

func (r *replicationRunner) preflight(ctx context.Context) ([]string, error) {
	tgtStatus, tgtBody, err := r.doTarget(ctx, http.MethodGet, "/", nil)
	if err != nil || tgtStatus != http.StatusOK {
		return nil, rerrors.New("target CouchDB is not responding from inside its container")
	}

	var tgtInfo struct {
		UUID string `json:"uuid"`
	}

	_ = json.Unmarshal(tgtBody, &tgtInfo)

	srcStatus, srcBody, err := r.doSource(ctx, http.MethodGet, "/", nil)
	if err != nil || srcStatus != http.StatusOK {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceUnavailable)
	}

	var srcInfo struct {
		UUID string `json:"uuid"`
	}

	_ = json.Unmarshal(srcBody, &srcInfo)

	if srcInfo.UUID != "" && srcInfo.UUID == tgtInfo.UUID {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbReplicationSameInstance)
	}

	allStatus, allBody, err := r.doSource(ctx, http.MethodGet, "/_all_dbs", nil)
	if err != nil {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceUnavailable)
	}

	if allStatus == http.StatusUnauthorized || allStatus == http.StatusForbidden {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbReplicationSourceAuthFailed)
	}

	if allStatus != http.StatusOK {
		return nil, couchStatusError(allStatus, allBody)
	}

	var dbs []string

	err = json.Unmarshal(allBody, &dbs)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding source _all_dbs")
	}

	return dbs, nil
}

func (r *replicationRunner) readConfig(ctx context.Context) (replicationConfigDoc, bool, error) {
	status, body, err := r.doTarget(ctx, http.MethodGet, "/"+replicationConfigDB+"/"+replicationConfigDocID, nil)
	if err != nil {
		return replicationConfigDoc{}, false, rerrors.Wrap(err)
	}

	if status == http.StatusNotFound {
		return replicationConfigDoc{}, false, nil
	}

	if status != http.StatusOK {
		return replicationConfigDoc{}, false, couchStatusError(status, body)
	}

	var cfg replicationConfigDoc

	err = json.Unmarshal(body, &cfg)
	if err != nil {
		return replicationConfigDoc{}, false, rerrors.Wrap(err, "error decoding replication config doc")
	}

	return cfg, true, nil
}

func (r *replicationRunner) saveConfig(ctx context.Context) error {
	created, createdBody, err := r.doTarget(ctx, http.MethodPut, "/"+replicationConfigDB, nil)
	if err != nil {
		return rerrors.Wrap(err, "error creating replication config database")
	}

	if !isCreateOK(created) {
		return rerrors.Wrap(couchStatusError(created, createdBody), "could not create replication config database")
	}

	existing, found, err := r.readConfig(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	doc := r.cfg

	doc.ID = replicationConfigDocID
	doc.Rev = ""

	if found {
		doc.Rev = existing.Rev
	}

	payload, err := json.Marshal(doc)
	if err != nil {
		return rerrors.Wrap(err)
	}

	status, body, err := r.doTarget(ctx, http.MethodPut, "/"+replicationConfigDB+"/"+replicationConfigDocID, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !isWriteOK(status) {
		return couchStatusError(status, body)
	}

	return nil
}

func (r *replicationRunner) listReplicatorDocs(ctx context.Context) (map[string]allDocsRow, error) {
	status, body, err := r.doTarget(ctx, http.MethodGet, "/"+replicatorDBName+"/_all_docs?include_docs=true", nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading target _replicator database")
	}

	if status == http.StatusNotFound {
		return map[string]allDocsRow{}, nil
	}

	if status != http.StatusOK {
		return nil, couchStatusError(status, body)
	}

	var parsed struct {
		Rows []allDocsRow `json:"rows"`
	}

	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := make(map[string]allDocsRow, len(parsed.Rows))
	for _, row := range parsed.Rows {
		if strings.HasPrefix(row.ID, replicatorDocPrefix) {
			out[row.ID] = row
		}
	}

	return out, nil
}

func (r *replicationRunner) syncWithSourceDBs(
	ctx context.Context, apply bool, sourceDBs []string,
) (*velez_api.GetCouchdbReplicationStatus_Response, error) {
	desired := desiredDatabases(sourceDBs, r.cfg)

	existing, err := r.listReplicatorDocs(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if apply {
		err = r.ensureDesiredReplications(ctx, desired, existing)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		r.removeStaleReplications(ctx, desired, existing)
	}

	rows := make([]*velez_api.GetCouchdbReplicationStatus_DatabaseStatus, 0, len(desired))

	for _, db := range desired {
		id := replicatorDocPrefix + db
		srcDocURL := cleanDBURL(r.cfg.SourceURL, db)

		rows = append(rows, r.buildDBStatus(ctx, db, id, srcDocURL, apply))
	}

	inSync := true

	for _, row := range rows {
		if !row.GetReplicationConfigured() {
			inSync = false

			break
		}

		if r.cfg.ReplicateSecurity && row.GetName() != usersDBName && !row.GetSecurityInSync() {
			inSync = false

			break
		}
	}

	resp := &velez_api.GetCouchdbReplicationStatus_Response{
		Configured:        true,
		SourceUrl:         r.cfg.SourceURL,
		ReplicateSecurity: r.cfg.ReplicateSecurity,
		Databases:         rows,
		InSync:            inSync,
	}

	return resp, nil
}

func (r *replicationRunner) ensureDesiredReplications(
	ctx context.Context, desired []string, existing map[string]allDocsRow,
) error {
	// CouchDB's replicator scheduler and auth cache need _users and _replicator
	// to exist; an empty _users shell here does not copy any user documents.
	ensureDBs := []string{replicationConfigDB, replicatorDBName, usersDBName, globalChangesDBName}

	for _, db := range ensureDBs {
		st, body, err := r.doTarget(ctx, http.MethodPut, "/"+url.PathEscape(db), nil)
		if err != nil || !isCreateOK(st) {
			return rerrors.Wrap(couchStatusError(st, body), "could not ensure system database "+db)
		}
	}

	if r.cfg.ReplicateSecurity {
		st, body, srcErr := r.doSource(ctx, http.MethodPut, "/"+usersDBName, nil)
		if srcErr != nil || !isCreateOK(st) {
			return rerrors.Wrap(couchStatusError(st, body), "could not ensure source _users database")
		}
	}

	for _, db := range desired {
		err := r.ensureOneReplication(ctx, db, existing)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}

func (r *replicationRunner) ensureOneReplication(ctx context.Context, db string, existing map[string]allDocsRow) error {
	st, _, dbErr := r.doTarget(ctx, http.MethodPut, "/"+url.PathEscape(db), nil)
	if dbErr != nil || !isCreateOK(st) {
		return rerrors.New("could not create target database " + db)
	}

	id := replicatorDocPrefix + db
	srcURL := cleanDBURL(r.cfg.SourceURL, db)
	tgtURL := cleanDBURL(localCouchBaseURL, db)
	srcAuth := basicAuthHeader(r.cfg.SourceUsername, r.srcPass)
	tgtAuth := basicAuthHeader(r.target.adminUser, r.target.adminPass)

	row, ok := existing[id]
	if ok && replicatorDocMatches(row.Doc, srcURL, srcAuth, tgtURL, tgtAuth) {
		return nil
	}

	docBody := map[string]any{
		"_id":           id,
		"source":        dbEndpoint(r.cfg.SourceURL, db, srcAuth),
		"target":        dbEndpoint(localCouchBaseURL, db, tgtAuth),
		"continuous":    true,
		"create_target": true,
	}
	if ok && row.Value.Rev != "" {
		docBody["_rev"] = row.Value.Rev
	}

	payload, marshalErr := json.Marshal(docBody)
	if marshalErr != nil {
		return rerrors.Wrap(marshalErr)
	}

	putStatus, putBody, reqErr := r.doTarget(ctx, http.MethodPut, "/"+replicatorDBName+"/"+url.PathEscape(id), payload)
	if reqErr != nil || !isWriteOK(putStatus) {
		return rerrors.Wrap(couchStatusError(putStatus, putBody), "error writing replicator doc")
	}

	return nil
}

func (r *replicationRunner) removeStaleReplications(
	ctx context.Context, desired []string, existing map[string]allDocsRow,
) {
	desiredIDs := make(map[string]bool, len(desired))
	for _, db := range desired {
		desiredIDs[replicatorDocPrefix+db] = true
	}

	for id, row := range existing {
		if desiredIDs[id] {
			continue
		}

		rev := row.Value.Rev
		if rev == "" && row.Doc != nil {
			rev, _ = row.Doc["_rev"].(string)
		}

		delPath := "/" + replicatorDBName + "/" + url.PathEscape(id) + "?rev=" + url.QueryEscape(rev)

		_, _, _ = r.doTarget(ctx, http.MethodDelete, delPath, nil)
	}
}

func (r *replicationRunner) buildDBStatus(
	ctx context.Context, db, id, srcDocURL string, apply bool,
) *velez_api.GetCouchdbReplicationStatus_DatabaseStatus {
	item := &velez_api.GetCouchdbReplicationStatus_DatabaseStatus{
		Name:             db,
		SecurityInSync:   true,
		ReplicationState: "missing",
	}

	docStatus, docBody, err := r.doTarget(ctx, http.MethodGet, "/"+replicatorDBName+"/"+url.PathEscape(id), nil)
	if err == nil && docStatus == http.StatusOK {
		var repDoc map[string]any

		if json.Unmarshal(docBody, &repDoc) == nil {
			gotSrcURL, _ := endpointInfo(repDoc["source"])

			item.ReplicationConfigured = gotSrcURL == strings.TrimRight(srcDocURL, "/")

			if state, ok := repDoc["_replication_state"].(string); ok && state != "" {
				item.ReplicationState = state
			} else if item.GetReplicationConfigured() {
				item.ReplicationState = "configured"
			}
		}
	}

	item.SourceDocCount = r.dbDocCount(ctx, true, db)
	item.TargetDocCount = r.dbDocCount(ctx, false, db)

	if r.cfg.ReplicateSecurity && db != usersDBName {
		item.SecurityInSync = r.syncSecurityACL(ctx, db, apply)
	}

	return item
}

func (r *replicationRunner) dbDocCount(ctx context.Context, source bool, db string) uint64 {
	var (
		status int
		body   []byte
		err    error
	)

	if source {
		status, body, err = r.doSource(ctx, http.MethodGet, "/"+url.PathEscape(db), nil)
	} else {
		status, body, err = r.doTarget(ctx, http.MethodGet, "/"+url.PathEscape(db), nil)
	}

	if err != nil || status != http.StatusOK {
		return 0
	}

	var info struct {
		DocCount uint64 `json:"doc_count"`
	}

	_ = json.Unmarshal(body, &info)

	return info.DocCount
}

func (r *replicationRunner) syncSecurityACL(ctx context.Context, db string, apply bool) bool {
	secPath := "/" + url.PathEscape(db) + "/_security"
	srcStatus, srcBody, err := r.doSource(ctx, http.MethodGet, secPath, nil)

	if err != nil || srcStatus != http.StatusOK {
		return false
	}

	tgtStatus, tgtBody, err := r.doTarget(ctx, http.MethodGet, secPath, nil)
	if err != nil {
		return false
	}

	if tgtStatus == http.StatusOK && securityEqual(srcBody, tgtBody) {
		return true
	}

	if !apply {
		return false
	}

	putStatus, _, err := r.doTarget(ctx, http.MethodPut, secPath, srcBody)

	return err == nil && (putStatus == http.StatusOK || putStatus == http.StatusAccepted)
}

func replicationSecretRef(bareName string) domain.SecretRef {
	return domain.CouchdbReplicationSourcePasswordSecretRef(bareName)
}

func (s *Service) SetupCouchdbReplication(
	ctx context.Context, req *velez_api.SetupCouchdbReplication_Request,
) (*velez_api.SetupCouchdbReplication_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	sourceURL, err := normalizeSourceURL(req.GetSourceUrl())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	s.replMu.Lock()
	defer s.replMu.Unlock()

	target, hc, err := s.resolveCouchTarget(ctx, req.GetTargetInstance())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	srcUser := strings.TrimSpace(req.GetSourceUsername())
	if srcUser == "" {
		srcUser = defaultAdminUsername
	}

	srcPass := ""
	if req.SourcePassword != nil && req.GetSourcePassword() != "" {
		srcPass = req.GetSourcePassword()
	} else {
		stored, getErr := s.secrets.Get(ctx, replicationSecretRef(target.bareName))
		if getErr == nil {
			srcPass = stored
		}
	}

	if srcPass == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbReplicationSourcePasswordRequired)
	}

	replicateSecurity := req.ReplicateSecurity == nil || req.GetReplicateSecurity()
	dbs := make([]string, 0, len(req.GetDatabases()))

	for _, d := range req.GetDatabases() {
		if trimmed := strings.TrimSpace(d); trimmed != "" {
			dbs = append(dbs, trimmed)
		}
	}

	runner := &replicationRunner{
		hc:     hc,
		target: target,
		cfg: replicationConfigDoc{
			SourceURL:         sourceURL,
			SourceUsername:    srcUser,
			ReplicateSecurity: replicateSecurity,
			Databases:         dbs,
		},
		srcPass: srcPass,
	}

	sourceDBs, err := runner.preflight(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = s.secrets.Put(ctx, replicationSecretRef(target.bareName), srcPass)
	if err != nil {
		return nil, rerrors.Wrap(err, "error storing source replication password")
	}

	err = runner.saveConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error saving replication config on target")
	}

	_, err = runner.syncWithSourceDBs(ctx, true, sourceDBs)
	if err != nil {
		return nil, rerrors.Wrap(err, "error applying replication configuration")
	}

	resp := &velez_api.SetupCouchdbReplication_Response{EntityId: target.serviceName}

	return resp, nil
}

func (s *Service) GetCouchdbReplicationStatus(
	ctx context.Context, req *velez_api.GetCouchdbReplicationStatus_Request,
) (*velez_api.GetCouchdbReplicationStatus_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	s.replMu.Lock()
	defer s.replMu.Unlock()

	target, hc, err := s.resolveCouchTarget(ctx, req.GetTargetInstance())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reader := &replicationRunner{hc: hc, target: target}

	cfg, found, err := reader.readConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !found {
		resp := &velez_api.GetCouchdbReplicationStatus_Response{Configured: false}

		return resp, nil
	}

	runner := &replicationRunner{hc: hc, target: target, cfg: cfg}
	srcPass, secErr := s.secrets.Get(ctx, replicationSecretRef(target.bareName))

	if secErr != nil || srcPass == "" {
		resp := &velez_api.GetCouchdbReplicationStatus_Response{
			Configured:        true,
			SourceUrl:         cfg.SourceURL,
			ReplicateSecurity: cfg.ReplicateSecurity,
			LastError:         "source CouchDB password is missing — re-run replication setup",
		}

		return resp, nil
	}

	runner.srcPass = srcPass

	sourceDBs, preErr := runner.preflight(ctx)
	if preErr != nil {
		resp := &velez_api.GetCouchdbReplicationStatus_Response{
			Configured:        true,
			SourceUrl:         cfg.SourceURL,
			ReplicateSecurity: cfg.ReplicateSecurity,
			LastError:         preErr.Error(),
		}

		return resp, nil
	}

	resp, err := runner.syncWithSourceDBs(ctx, false, sourceDBs)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (s *Service) DeleteCouchdbReplication(
	ctx context.Context, req *velez_api.DeleteCouchdbReplication_Request,
) (*velez_api.DeleteCouchdbReplication_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	s.replMu.Lock()
	defer s.replMu.Unlock()

	target, hc, err := s.resolveCouchTarget(ctx, req.GetTargetInstance())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	runner := &replicationRunner{hc: hc, target: target}

	existing, listErr := runner.listReplicatorDocs(ctx)
	if listErr == nil {
		for id, row := range existing {
			rev := row.Value.Rev
			if rev == "" && row.Doc != nil {
				rev, _ = row.Doc["_rev"].(string)
			}

			delPath := "/" + replicatorDBName + "/" + url.PathEscape(id) + "?rev=" + url.QueryEscape(rev)

			_, _, _ = runner.doTarget(ctx, http.MethodDelete, delPath, nil)
		}
	}

	cfgPath := "/" + replicationConfigDB + "/" + replicationConfigDocID
	cfgStatus, cfgBody, cfgErr := runner.doTarget(ctx, http.MethodGet, cfgPath, nil)

	if cfgErr == nil && cfgStatus == http.StatusOK {
		var raw struct {
			Rev string `json:"_rev"`
		}

		if json.Unmarshal(cfgBody, &raw) == nil && raw.Rev != "" {
			delPath := cfgPath + "?rev=" + url.QueryEscape(raw.Rev)

			_, _, _ = runner.doTarget(ctx, http.MethodDelete, delPath, nil)
		}
	}

	delSecErr := s.secrets.Delete(ctx, replicationSecretRef(target.bareName))
	if delSecErr != nil {
		log.Ctx(ctx).Warn().Err(delSecErr).Msg("error deleting couchdb replication source secret")
	}

	resp := &velez_api.DeleteCouchdbReplication_Response{EntityId: target.serviceName}

	return resp, nil
}

// RunReplicationReconciler periodically re-applies configured mirrors on this
// node from state stored on each target CouchDB (stateless across restarts).
func (s *Service) RunReplicationReconciler(ctx context.Context) {
	timer := time.NewTimer(replicationInitialDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}

	s.reconcileAllConfigured(ctx)

	ticker := time.NewTicker(replicationReconcileInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.reconcileAllConfigured(ctx)
		}
	}
}

func (s *Service) reconcileAllConfigured(ctx context.Context) {
	instances, err := s.ListInstances(ctx)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("couchdb replication reconcile: error listing instances")

		return
	}

	for _, inst := range instances.GetInstances() {
		err := s.reconcileOneConfigured(ctx, inst.GetName())
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Str("instance", inst.GetName()).Msg("couchdb replication reconcile failed")
		}
	}
}

func (s *Service) reconcileOneConfigured(ctx context.Context, instanceName string) error {
	s.replMu.Lock()
	defer s.replMu.Unlock()

	target, hc, err := s.resolveCouchTarget(ctx, instanceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	reader := &replicationRunner{hc: hc, target: target}

	cfg, found, err := reader.readConfig(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return nil
	}

	srcPass, err := s.secrets.Get(ctx, replicationSecretRef(target.bareName))
	if err != nil || srcPass == "" {
		return rerrors.Wrap(user_errors.ErrCouchdbReplicationSourcePasswordRequired)
	}

	runner := &replicationRunner{hc: hc, target: target, cfg: cfg, srcPass: srcPass}

	sourceDBs, err := runner.preflight(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = runner.syncWithSourceDBs(ctx, true, sourceDBs)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
