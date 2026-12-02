package headscale

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/utils/common"
)

const (
	defaultPreauthKeyLifetime = time.Hour
)

type preauthKeyResponse struct {
	Id   json.Number `json:"id"`
	User struct {
		Id   json.Number `json:"id"`
		Name string      `json:"name"`
	} `json:"user"`
	Key        string    `json:"key"`
	Reusable   bool      `json:"reusable"`
	Ephemeral  bool      `json:"ephemeral"`
	Used       bool      `json:"used"`
	CreatedAt  time.Time `json:"createdAt"`
	Expiration time.Time `json:"expiration"`
}

func (s *Client) ListPreauthKeys(ctx context.Context, namespaceId string) ([]domain.VcnPreauthKey, error) {
	query := url.Values{userQueryParam: {namespaceId}}

	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodGet, preAuthKeyURI+"?"+query.Encode(), nil)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing Headscale preauth keys")
	}

	defer common.CloseWithLog(resp.Body.Close, "list preauth keys response body")

	if resp.StatusCode != http.StatusOK {
		return nil, s.handleError(resp)
	}

	var result struct {
		Keys []preauthKeyResponse `json:"preAuthKeys"`
	}

	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding Headscale preauth key list")
	}

	keys := make([]domain.VcnPreauthKey, 0, len(result.Keys))

	for _, key := range result.Keys {
		// Headscale 0.28+ may return keys for every user.
		if namespaceId == "" || key.User.Id.String() != namespaceId {
			continue
		}

		if key.Key != "" && !strings.HasSuffix(key.Key, "-***") {
			key.Key = "***"
		}

		keys = append(keys, key.toDomain())
	}

	return keys, nil
}

func (s *Client) CreatePreauthKey(ctx context.Context, req domain.CreatePreauthKeyReq) (domain.VcnPreauthKey, error) {
	// Headscale 0.27 treats an omitted expiration as the zero timestamp.
	expiration := req.Expiration
	if expiration == nil {
		defaultExpiration := time.Now().UTC().Add(defaultPreauthKeyLifetime)

		expiration = &defaultExpiration
	}

	body := struct {
		User       string     `json:"user"`
		Reusable   bool       `json:"reusable"`
		Ephemeral  bool       `json:"ephemeral"`
		Expiration *time.Time `json:"expiration,omitempty"`
	}{
		User:       req.NamespaceId,
		Reusable:   req.IsReusable,
		Ephemeral:  req.IsEphemeral,
		Expiration: expiration,
	}

	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodPost, preAuthKeyURI, body)
	if err != nil {
		return domain.VcnPreauthKey{}, rerrors.Wrap(err, "error creating Headscale preauth key")
	}

	defer common.CloseWithLog(resp.Body.Close, "create preauth key response body")

	if resp.StatusCode != http.StatusOK {
		return domain.VcnPreauthKey{}, s.handleError(resp)
	}

	var result struct {
		Key preauthKeyResponse `json:"preAuthKey"`
	}

	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return domain.VcnPreauthKey{}, rerrors.Wrap(err, "error decoding created Headscale preauth key")
	}

	if result.Key.Key == "" {
		return domain.VcnPreauthKey{}, rerrors.Wrap(user_errors.ErrHeadscaleCantParseOutput, "empty preauth key")
	}

	return result.Key.toDomain(), nil
}

func (s *Client) ExpirePreauthKey(ctx context.Context, namespaceId, key string) error {
	body := struct {
		User string `json:"user"`
		Key  string `json:"key"`
	}{User: namespaceId, Key: key}

	//nolint:bodyclose // closed via common.CloseWithLog below
	resp, err := s.doAPIRequest(ctx, http.MethodPost, preAuthKeyURI+"/expire", body)
	if err != nil {
		return rerrors.Wrap(err, "error expiring Headscale preauth key")
	}

	defer common.CloseWithLog(resp.Body.Close, "expire preauth key response body")

	if resp.StatusCode != http.StatusOK {
		return s.handleError(resp)
	}

	return nil
}

func (k preauthKeyResponse) toDomain() domain.VcnPreauthKey {
	return domain.VcnPreauthKey{
		Id:          k.Id.String(),
		Key:         k.Key,
		NamespaceId: k.User.Id.String(),
		Namespace:   k.User.Name,
		IsReusable:  k.Reusable,
		IsEphemeral: k.Ephemeral,
		IsUsed:      k.Used,
		CreatedAt:   k.CreatedAt,
		Expiration:  k.Expiration,
	}
}
