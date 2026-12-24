package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.redsock.ru/rerrors"
)

const (
	defaultBaseUrl     = "https://api.cloudflare.com/client/v4"
	defaultHTTPTimeout = 15 * time.Second
)

var (
	errRequest       = rerrors.New("cloudflare request failed")
	errResponse      = rerrors.New("invalid cloudflare response")
	errInactiveToken = rerrors.New("cloudflare token is not active")
)

type APIError struct {
	StatusCode int
	Messages   []string
	Codes      []int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("cloudflare API status %d: %s", e.StatusCode, strings.Join(e.Messages, "; "))
}

type Client struct {
	baseUrl    string
	httpClient *http.Client
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = defaultBaseUrl
	}

	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	return &Client{baseUrl: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
}

type Token struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Zone struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Account Account `json:"account"`
}
type Record struct {
	ID      string `json:"id,omitempty"`
	ZoneID  string `json:"zone_id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     uint32 `json:"ttl"`
	Proxied bool   `json:"proxied"`
}
type recordBody struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     uint32 `json:"ttl"`
	Proxied bool   `json:"proxied"`
}
type envelope struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo struct {
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
}

func (c *Client) VerifyToken(ctx context.Context, token string) (Token, error) {
	var result Token

	_, err := c.call(ctx, token, http.MethodGet, "/user/tokens/verify", nil, nil, &result)
	if err != nil {
		return Token{}, rerrors.Wrap(err)
	}

	if result.Status != "active" {
		return Token{}, rerrors.Wrap(errInactiveToken)
	}

	return result, nil
}
func (c *Client) ListZones(ctx context.Context, token string) ([]Zone, error) {
	result := make([]Zone, 0)

	for page := 1; ; page++ {
		query := url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}}

		var items []Zone

		pages, err := c.call(ctx, token, http.MethodGet, "/zones", query, nil, &items)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		result = append(result, items...)

		if page >= pages {
			break
		}
	}

	return result, nil
}
func (c *Client) ListRecords(ctx context.Context, token, zoneID, recordType, name string) ([]Record, error) {
	result := make([]Record, 0)

	for page := 1; ; page++ {
		query := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if recordType != "" {
			query.Set("type", recordType)
		}

		if name != "" {
			query.Set("name", name)
		}

		var items []Record

		pages, err := c.call(ctx, token, http.MethodGet, "/zones/"+url.PathEscape(zoneID)+"/dns_records", query, nil, &items)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		result = append(result, items...)

		if page >= pages {
			break
		}
	}

	return result, nil
}
func (c *Client) CreateRecord(ctx context.Context, token string, rec Record) (Record, error) {
	result, err := c.writeRecord(ctx, token, http.MethodPost, rec)
	if err != nil {
		return Record{}, rerrors.Wrap(err)
	}

	return result, nil
}
func (c *Client) UpdateRecord(ctx context.Context, token string, rec Record) (Record, error) {
	result, err := c.writeRecord(ctx, token, http.MethodPut, rec)
	if err != nil {
		return Record{}, rerrors.Wrap(err)
	}

	return result, nil
}
func (c *Client) DeleteRecord(ctx context.Context, token, zoneID, recordID string) error {
	path := "/zones/" + url.PathEscape(zoneID) + "/dns_records/" + url.PathEscape(recordID)

	_, err := c.call(ctx, token, http.MethodDelete, path, nil, nil, nil)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (c *Client) call(
	ctx context.Context,
	token, method, path string,
	query url.Values,
	body any,
	out any,
) (int, error) {
	target := c.baseUrl + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, rerrors.Wrap(errRequest)
		}

		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, rerrors.Wrap(errRequest)
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, rerrors.Wrap(errRequest)
	}

	defer func() { _ = resp.Body.Close() }()

	var env envelope

	err = json.NewDecoder(resp.Body).Decode(&env)
	if err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			apiErr := &APIError{StatusCode: resp.StatusCode}

			return 0, rerrors.Wrap(apiErr)
		}

		return 0, rerrors.Wrap(errResponse)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !env.Success {
		apiErr := &APIError{StatusCode: resp.StatusCode}

		for _, item := range env.Errors {
			message := item.Message
			if token != "" {
				message = strings.ReplaceAll(message, token, "[redacted]")
			}

			apiErr.Messages = append(apiErr.Messages, message)
			apiErr.Codes = append(apiErr.Codes, item.Code)
		}

		return 0, rerrors.Wrap(apiErr)
	}

	if out != nil {
		err = json.Unmarshal(env.Result, out)
		if err != nil {
			return 0, rerrors.Wrap(errResponse)
		}
	}

	return env.ResultInfo.TotalPages, nil
}

func (c *Client) writeRecord(ctx context.Context, token, method string, rec Record) (Record, error) {
	ttl := rec.TTL
	if ttl == 0 {
		ttl = 1
	}

	body := recordBody{Type: rec.Type, Name: rec.Name, Content: rec.Content, TTL: ttl, Proxied: rec.Proxied}
	path := "/zones/" + url.PathEscape(rec.ZoneID) + "/dns_records"

	if method == http.MethodPut {
		path += "/" + url.PathEscape(rec.ID)
	}

	var result Record

	_, err := c.call(ctx, token, method, path, nil, body, &result)
	if err != nil {
		return Record{}, rerrors.Wrap(err)
	}

	return result, nil
}
