// Package couchdb provides a typed HTTP client for the Apache CouchDB API.
package couchdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	maxErrorBodySize   = 512
)

// DatabaseInfo holds summary metadata for a single CouchDB database.
type DatabaseInfo struct {
	Name          string
	DocCount      uint64
	DiskSizeBytes uint64
}

// Client is a minimal HTTP client for a single CouchDB instance.
type Client struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client
}

// NewClient constructs a CouchDB HTTP client for the given base URL and credentials.
func NewClient(baseURL, username, password string) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		username: username,
		password: password,
		httpClient: &http.Client{
			Timeout: defaultHTTPTimeout,
		},
	}
}

// Health checks GET /_up.
func (c *Client) Health(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/_up", false)
	if err != nil {
		return rerrors.Wrap(err, "error checking couchdb health")
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return rerrors.New("couchdb healthcheck returned status " + resp.Status)
	}

	return nil
}

// Verify checks admin credentials against GET /_session.
func (c *Client) Verify(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/_session", true)
	if err != nil {
		return rerrors.Wrap(err, "error verifying couchdb session")
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return rerrors.Wrap(rerrors.NewUserError("invalid couchdb admin credentials"))
	}

	if resp.StatusCode != http.StatusOK {
		return rerrors.New("couchdb session check returned status " + resp.Status)
	}

	var session struct {
		UserCtx struct {
			Name *string `json:"name"`
		} `json:"userCtx"`
	}

	err = json.NewDecoder(resp.Body).Decode(&session)
	if err != nil {
		return rerrors.Wrap(err, "error decoding couchdb session response")
	}

	if session.UserCtx.Name == nil || *session.UserCtx.Name != c.username {
		return rerrors.Wrap(rerrors.NewUserError("couchdb credentials did not authenticate as " + c.username))
	}

	return nil
}

// ListDatabases returns user databases from GET /_all_dbs (excluding system DBs starting with '_').
func (c *Client) ListDatabases(ctx context.Context) ([]string, error) {
	resp, err := c.do(ctx, http.MethodGet, "/_all_dbs", true)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb databases")
	}

	defer func() { _ = resp.Body.Close() }()

	err = checkStatus(resp, http.StatusOK)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var all []string

	err = json.NewDecoder(resp.Body).Decode(&all)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding couchdb _all_dbs response")
	}

	out := make([]string, 0, len(all))
	for _, db := range all {
		if strings.HasPrefix(db, "_") {
			continue
		}

		out = append(out, db)
	}

	return out, nil
}

// GetDatabaseInfo fetches doc_count and disk_size for a database via GET /{db}.
func (c *Client) GetDatabaseInfo(ctx context.Context, db string) (DatabaseInfo, error) {
	resp, err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(db), true)
	if err != nil {
		return DatabaseInfo{}, rerrors.Wrap(err, "error getting couchdb database info")
	}

	defer func() { _ = resp.Body.Close() }()

	err = checkStatus(resp, http.StatusOK)
	if err != nil {
		return DatabaseInfo{}, rerrors.Wrap(err)
	}

	var raw struct {
		DbName   string `json:"db_name"`
		DocCount uint64 `json:"doc_count"`
		Sizes    struct {
			File   uint64 `json:"file"`
			Active uint64 `json:"active"`
		} `json:"sizes"`
	}

	err = json.NewDecoder(resp.Body).Decode(&raw)
	if err != nil {
		return DatabaseInfo{}, rerrors.Wrap(err, "error decoding couchdb database info")
	}

	diskSize := raw.Sizes.File
	if diskSize == 0 {
		diskSize = raw.Sizes.Active
	}

	return DatabaseInfo{
		Name:          raw.DbName,
		DocCount:      raw.DocCount,
		DiskSizeBytes: diskSize,
	}, nil
}

// CreateDatabase creates a database via PUT /{db}.
func (c *Client) CreateDatabase(ctx context.Context, db string) error {
	resp, err := c.do(ctx, http.MethodPut, "/"+url.PathEscape(db), true)
	if err != nil {
		return rerrors.Wrap(err, "error creating couchdb database")
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusPreconditionFailed {
		return rerrors.Wrap(user_errors.ErrStorageAlreadyExists, "database already exists: "+db)
	}

	return checkStatus(resp, http.StatusCreated, http.StatusAccepted)
}

// DeleteDatabase deletes a database via DELETE /{db}.
func (c *Client) DeleteDatabase(ctx context.Context, db string) error {
	resp, err := c.do(ctx, http.MethodDelete, "/"+url.PathEscape(db), true)
	if err != nil {
		return rerrors.Wrap(err, "error deleting couchdb database")
	}

	defer func() { _ = resp.Body.Close() }()

	return checkStatus(resp, http.StatusOK, http.StatusAccepted)
}

func (c *Client) do(ctx context.Context, method, path string, withAuth bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error building couchdb request")
	}

	req.Header.Set("Accept", "application/json")

	if withAuth && c.username != "" {
		req.SetBasicAuth(c.username, c.password)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error executing couchdb request")
	}

	return resp, nil
}

func checkStatus(resp *http.Response, expected ...int) error {
	if slices.Contains(expected, resp.StatusCode) {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize))

	if resp.StatusCode == http.StatusNotFound {
		return rerrors.Wrap(user_errors.ErrNotFound, string(body))
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return rerrors.Wrap(rerrors.NewUserError(fmt.Sprintf("couchdb auth failed (%d): %s", resp.StatusCode, string(body))))
	}

	return rerrors.New(fmt.Sprintf("couchdb returned unexpected status %d: %s", resp.StatusCode, string(body)))
}
