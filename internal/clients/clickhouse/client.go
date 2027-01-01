package clickhouse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	DefaultHTTPPort    = int(domain.ClickhouseHTTPPort)
	DefaultNativePort  = int(domain.ClickhouseNativePort)
	DefaultUser        = domain.ClickhouseAdminUserDefault
	keeperClientPortNo = int(domain.ClickhouseKeeperClientPort)
	defaultHTTPTimeout = 60 * time.Second
)

type Executor interface {
	Exec(ctx context.Context, containerID string, cfg container.ExecOptions) ([]byte, int, error)
}

type inspectedExecutor struct {
	runtime container_runtime.ContainerRuntime
}

func (e inspectedExecutor) Exec(
	ctx context.Context, containerID string, cfg container.ExecOptions,
) ([]byte, int, error) {
	out, code, err := container_runtime.ExecInspectedContainer(ctx, e.runtime, containerID, cfg)
	if err != nil {
		return nil, 0, rerrors.Wrap(err)
	}

	return out, code, nil
}

type Client struct {
	runtime     Executor
	containerID string
	url         string
	username    string
	password    string
	httpClient  *http.Client
}

func NewExecClient(runtime Executor, containerID, username, password string) *Client {
	if username == "" {
		username = DefaultUser
	}

	return &Client{
		runtime:     runtime,
		containerID: containerID,
		username:    username,
		password:    password,
	}
}

func NewInspectedExecClient(
	runtime container_runtime.ContainerRuntime, containerID, username, password string,
) *Client {
	return NewExecClient(inspectedExecutor{runtime: runtime}, containerID, username, password)
}

func NewHTTPClient(rawURL, username, password string) *Client {
	if username == "" {
		username = DefaultUser
	}

	return &Client{
		url:        strings.TrimRight(rawURL, "/"),
		username:   username,
		password:   password,
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
	}
}

func ValidateSourceHTTPURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		return rerrors.Wrap(user_errors.ErrClickhouseSourceURLInvalid)
	}

	return nil
}

// Query returns JSONEachRow objects; statements without a result set return an empty slice.
func (c *Client) Query(ctx context.Context, query string) ([]map[string]any, error) {
	output, err := c.runQuery(ctx, query)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.UseNumber()

	rows := make([]map[string]any, 0)

	for {
		row := map[string]any{}

		err = decoder.Decode(&row)

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, rerrors.Wrap(err, "decode clickhouse JSONEachRow row")
		}

		rows = append(rows, row)
	}

	return rows, nil
}

// RunSQL executes a SQL statement and returns raw stdout.
func (c *Client) RunSQL(ctx context.Context, query string) ([]byte, error) {
	out, err := c.runQuery(ctx, query)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return out, nil
}

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Query(ctx, "SELECT 1")
	if err != nil {
		return rerrors.Wrap(err, "ping clickhouse")
	}

	return nil
}

func (c *Client) KeeperReady(ctx context.Context) error {
	readySQL := "SELECT count() AS connected FROM system.zookeeper_connection " +
		"WHERE index IS NOT NULL AND is_expired = 0"

	rows, err := c.Query(ctx, readySQL)
	if err != nil {
		return rerrors.Wrap(err, "check clickhouse keeper connection")
	}

	if len(rows) == 0 || Uint64Value(rows[0], "connected") == 0 {
		return rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable)
	}

	return nil
}

func (c *Client) KeeperClientQuery(ctx context.Context, query string) (string, error) {
	opts := container.ExecOptions{
		Cmd: []string{
			"clickhouse", "keeper-client", "--host", loopbackHost, "--port",
			strconv.Itoa(keeperClientPortNo), "-q", query,
		},
		AttachStdout: true,
		AttachStderr: true,
	}

	if c.runtime == nil {
		return "", rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable)
	}

	out, code, err := c.runtime.Exec(ctx, c.containerID, opts)
	if err != nil {
		return "", rerrors.Wrap(err, "execute keeper-client in container")
	}

	if code != 0 {
		return string(out), rerrors.Wrap(user_errors.ClickhouseExitError(code))
	}

	return string(out), nil
}

func (c *Client) KeeperMode(ctx context.Context) (string, error) {
	out, err := c.KeeperClientQuery(ctx, "flwc srvr")
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "Mode:"); ok {
			return strings.TrimSpace(after), nil
		}
	}

	return "", rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable, "keeper mode line missing in flwc srvr")
}

func (c *Client) KeeperReconfigAdd(ctx context.Context, keeperId uint32, host string, port uint32) error {
	keeperIdStr := strconv.FormatUint(uint64(keeperId), 10)
	portStr := strconv.FormatUint(uint64(port), 10)
	serverArg := "server." + keeperIdStr + "=" + net.JoinHostPort(host, portStr)
	query := `reconfig ADD "` + serverArg + `"`

	_, err := c.KeeperClientQuery(ctx, query)
	if err != nil {
		return rerrors.Wrap(err, "keeper reconfig add")
	}

	return nil
}

func (c *Client) CreateDatabase(ctx context.Context, name string, replicated bool) error {
	err := domain.ValidateClickhouseDatabaseName(name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	query := "CREATE DATABASE IF NOT EXISTS " + domain.QuoteClickhouseIdentifier(name)
	if replicated {
		query += " ENGINE = Replicated('/clickhouse/databases/" + name + "', '{shard}', '{replica}')"
	} else {
		query += " ENGINE = Atomic"
	}

	_, err = c.Query(ctx, query)
	if err != nil {
		return rerrors.Wrap(err, "create clickhouse database")
	}

	return nil
}

func (c *Client) DeleteDatabase(ctx context.Context, name string) error {
	err := domain.ValidateClickhouseDatabaseName(name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = c.Query(ctx, "DROP DATABASE IF EXISTS "+domain.QuoteClickhouseIdentifier(name)+" SYNC")
	if err != nil {
		return rerrors.Wrap(err, "drop clickhouse database")
	}

	return nil
}

// DatabaseInfo is a non-system row of system.databases with table and size stats.
type DatabaseInfo struct {
	Name       string
	Engine     string
	TableCount uint64
	SizeBytes  uint64
}

func (c *Client) ListDatabaseInfo(ctx context.Context) ([]DatabaseInfo, error) {
	dbs, err := c.Query(ctx, "SELECT name, engine FROM system.databases")
	if err != nil {
		return nil, rerrors.Wrap(err, "list clickhouse databases")
	}

	tables, err := c.Query(ctx, "SELECT database, count() AS table_count FROM system.tables GROUP BY database")
	if err != nil {
		return nil, rerrors.Wrap(err, "count clickhouse tables per database")
	}

	parts, err := c.Query(
		ctx, "SELECT database, sum(bytes_on_disk) AS size_bytes FROM system.parts WHERE active GROUP BY database",
	)
	if err != nil {
		return nil, rerrors.Wrap(err, "sum clickhouse database bytes")
	}

	infos := CombineDatabaseRows(dbs, tables, parts)

	return infos, nil
}

func (c *Client) ReplicatedMergeTreeTables(ctx context.Context, database string) ([]string, error) {
	err := domain.ValidateClickhouseDatabaseName(database)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	query := "SELECT name FROM system.tables WHERE database = '" + database +
		"' AND startsWith(engine, 'ReplicatedMergeTree') ORDER BY name"

	rows, err := c.Query(ctx, query)
	if err != nil {
		return nil, rerrors.Wrap(err, "list replicated merge tree tables")
	}

	names := make([]string, 0, len(rows))
	for _, row := range rows {
		name, _ := row["name"].(string)
		if name != "" {
			names = append(names, name)
		}
	}

	return names, nil
}

func (c *Client) ShowCreateDatabase(ctx context.Context, database string) (string, error) {
	err := domain.ValidateClickhouseDatabaseName(database)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return c.showCreate(ctx, "SHOW CREATE DATABASE "+domain.QuoteClickhouseIdentifier(database))
}

func (c *Client) ShowCreateTable(ctx context.Context, database, table string) (string, error) {
	err := domain.ValidateClickhouseDatabaseName(database)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = domain.ValidateClickhouseDatabaseName(table)
	if err != nil {
		return "", rerrors.Wrap(err, "validate table identifier")
	}

	qualified := domain.QuoteClickhouseIdentifier(database) + "." + domain.QuoteClickhouseIdentifier(table)

	return c.showCreate(ctx, "SHOW CREATE TABLE "+qualified)
}

func (c *Client) showCreate(ctx context.Context, query string) (string, error) {
	rows, err := c.Query(ctx, query)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if len(rows) == 0 {
		return "", rerrors.Wrap(user_errors.ErrClickhouseDDLUnsupported, "empty SHOW CREATE result")
	}

	if stmt, ok := rows[0]["statement"].(string); ok {
		return stmt, nil
	}

	for _, value := range rows[0] {
		if text, ok := value.(string); ok {
			return text, nil
		}
	}

	return "", rerrors.Wrap(user_errors.ErrClickhouseDDLUnsupported, "no statement column in SHOW CREATE result")
}

func (c *Client) runQuery(ctx context.Context, query string) ([]byte, error) {
	if c.runtime != nil {
		args := []string{
			"clickhouse-client", "--host", loopbackHost, "--port", strconv.Itoa(DefaultNativePort),
			"--user", c.username,
		}
		if c.password != "" {
			args = append(args, "--password", c.password)
		}

		args = append(args, "--format", "JSONEachRow", "--query", query)

		opts := container.ExecOptions{Cmd: args, AttachStdout: true, AttachStderr: true}

		data, code, err := c.runtime.Exec(ctx, c.containerID, opts)
		if err != nil {
			return nil, rerrors.Wrap(err, "execute clickhouse query in container")
		}

		if code != 0 {
			return nil, rerrors.Wrap(user_errors.ClickhouseExitError(code))
		}

		return data, nil
	}

	return c.runHTTPQuery(ctx, query)
}

func (c *Client) runHTTPQuery(ctx context.Context, query string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, strings.NewReader(query))
	if err != nil {
		return nil, rerrors.Wrap(err, "build clickhouse http request")
	}

	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("X-Clickhouse-Format", "JSONEachRow")

	q := req.URL.Query()
	q.Set("default_format", "JSONEachRow")

	req.URL.RawQuery = q.Encode()

	client := c.httpClient
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, rerrors.Wrap(err, "send clickhouse http query")
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	output, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, rerrors.Wrap(err, "read clickhouse http response")
	}

	if resp.StatusCode != http.StatusOK {
		return nil, rerrors.Wrap(user_errors.ErrClickhouseQueryFailed, "http status "+strconv.Itoa(resp.StatusCode))
	}

	return output, nil
}

func Uint64Value(row map[string]any, key string) uint64 {
	switch value := row[key].(type) {
	case json.Number:
		n, err := value.Int64()
		if err == nil && n >= 0 {
			return uint64(n)
		}
	case float64:
		if value >= 0 {
			return uint64(value)
		}
	case string:
		n, err := strconv.ParseUint(value, 10, 64)
		if err == nil {
			return n
		}
	}

	return 0
}

func StringValue(row map[string]any, key string) string {
	value, _ := row[key].(string)

	return value
}
