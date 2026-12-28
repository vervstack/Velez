package authtokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	tokenSecretScope  = "auth_api_tokens"
	tokenSecretOwner  = "tokens"
	tokenDisplayStart = "vlt_"
	tokenRandomBytes  = 32
	idRandomBytes     = 8
	tokenPrefixLength = 12
	cacheTTL          = 5 * time.Second
	minReloadInterval = time.Second
)

type tokenRecord struct {
	Id             string   `json:"id"`
	Name           string   `json:"name"`
	TokenPrefix    string   `json:"token_prefix"`
	TokenSha256    string   `json:"token_sha256"`
	AllowedMethods []string `json:"allowed_methods"`
	CreatedAt      string   `json:"created_at"`
}

type cacheEntry struct {
	record  *tokenRecord
	expires time.Time
}

type Service struct {
	store secrets.Store

	mu         sync.Mutex
	cache      map[string]cacheEntry
	lastReload time.Time
}

func NewService(store secrets.Store) *Service {
	return &Service{
		store: store,
		cache: make(map[string]cacheEntry),
	}
}

func (s *Service) Issue(
	ctx context.Context,
	name string,
	allowedMethods []string,
) (string, *pb.AuthTokenInfo, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, rerrors.Wrap(user_errors.ErrAuthTokenEmptyName)
	}

	if len(allowedMethods) == 0 {
		return "", nil, rerrors.Wrap(user_errors.ErrAuthTokenNoMethods)
	}

	valid := ValidMethods()
	deduped := make([]string, 0, len(allowedMethods))

	for _, m := range allowedMethods {
		if _, ok := valid[m]; !ok {
			return "", nil, rerrors.Wrap(user_errors.ErrAuthTokenUnknownMethod)
		}

		if !slices.Contains(deduped, m) {
			deduped = append(deduped, m)
		}
	}

	slices.Sort(deduped)

	tokenBytes := make([]byte, tokenRandomBytes)

	_, err := rand.Read(tokenBytes)
	if err != nil {
		return "", nil, rerrors.Wrap(err, "error generating token")
	}

	idBytes := make([]byte, idRandomBytes)

	_, err = rand.Read(idBytes)
	if err != nil {
		return "", nil, rerrors.Wrap(err, "error generating token id")
	}

	plainToken := tokenDisplayStart + hex.EncodeToString(tokenBytes)
	rec := tokenRecord{
		Id:             hex.EncodeToString(idBytes),
		Name:           name,
		TokenPrefix:    plainToken[:tokenPrefixLength],
		TokenSha256:    hashToken(plainToken),
		AllowedMethods: deduped,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	raw, err := json.Marshal(rec)
	if err != nil {
		return "", nil, rerrors.Wrap(err, "error marshaling token record")
	}

	ref := recordRef(rec.Id)

	err = s.store.Put(ctx, ref, string(raw))
	if err != nil {
		return "", nil, rerrors.Wrap(err, "error saving token record")
	}

	s.mu.Lock()

	s.cache[rec.TokenSha256] = cacheEntry{record: &rec, expires: time.Now().Add(cacheTTL)}
	s.mu.Unlock()

	info := infoFromRecord(&rec)

	return plainToken, info, nil
}

func (s *Service) List(ctx context.Context) ([]*pb.AuthTokenInfo, error) {
	records, err := s.readAllRecords(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing token records")
	}

	infos := make([]*pb.AuthTokenInfo, 0, len(records))
	for _, rec := range records {
		infos = append(infos, infoFromRecord(rec))
	}

	slices.SortFunc(infos, func(a, b *pb.AuthTokenInfo) int {
		if a.GetCreatedAt() != b.GetCreatedAt() {
			return strings.Compare(b.GetCreatedAt(), a.GetCreatedAt())
		}

		return strings.Compare(a.GetId(), b.GetId())
	})

	return infos, nil
}

func (s *Service) Revoke(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return rerrors.Wrap(user_errors.ErrAuthTokenNotFound)
	}

	err := s.store.Delete(ctx, recordRef(id))
	if errors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(user_errors.ErrAuthTokenNotFound)
	}

	if err != nil {
		return rerrors.Wrap(err, "error deleting token record")
	}

	s.mu.Lock()
	clear(s.cache)

	s.lastReload = time.Time{}
	s.mu.Unlock()

	return nil
}

func (s *Service) Authorize(ctx context.Context, rawToken, fullMethod string) error {
	hash := hashToken(rawToken)
	rec := s.lookup(ctx, hash)

	if rec == nil {
		return rerrors.Wrap(user_errors.ErrAuthTokenInvalid)
	}

	if !slices.Contains(rec.AllowedMethods, fullMethod) {
		return rerrors.Wrap(user_errors.ErrAuthTokenForbidden)
	}

	return nil
}

func (s *Service) lookup(ctx context.Context, hash string) *tokenRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if entry, ok := s.cache[hash]; ok && now.Before(entry.expires) {
		return entry.record
	}

	if now.Sub(s.lastReload) >= minReloadInterval {
		err := s.reloadLocked(ctx)
		if err != nil {
			if entry, ok := s.cache[hash]; ok {
				return entry.record
			}

			return nil
		}
	}

	entry, ok := s.cache[hash]
	if !ok {
		return nil
	}

	return entry.record
}

func (s *Service) reloadLocked(ctx context.Context) error {
	s.lastReload = time.Now()

	records, err := s.readAllRecords(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error reloading token records")
	}

	fresh := make(map[string]cacheEntry, len(records))
	expires := time.Now().Add(cacheTTL)

	for _, rec := range records {
		fresh[rec.TokenSha256] = cacheEntry{record: rec, expires: expires}
	}

	s.cache = fresh

	return nil
}

func (s *Service) readAllRecords(ctx context.Context) ([]*tokenRecord, error) {
	refs, err := s.store.ListRefs(ctx, tokenSecretScope, tokenSecretOwner)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing secret refs")
	}

	records := make([]*tokenRecord, 0, len(refs))
	for _, ref := range refs {
		raw, getErr := s.store.Get(ctx, ref)
		if errors.Is(getErr, user_errors.ErrSecretNotFound) {
			continue
		}

		if getErr != nil {
			return nil, rerrors.Wrap(getErr, "error reading token record")
		}

		var rec tokenRecord

		err = json.Unmarshal([]byte(raw), &rec)
		if err != nil {
			return nil, rerrors.Wrap(err, "error unmarshaling token record")
		}

		records = append(records, &rec)
	}

	return records, nil
}

func recordRef(id string) domain.SecretRef {
	ref := domain.SecretRef{Scope: tokenSecretScope, Owner: tokenSecretOwner, Key: id}

	return ref
}

func infoFromRecord(rec *tokenRecord) *pb.AuthTokenInfo {
	return &pb.AuthTokenInfo{
		Id:             rec.Id,
		Name:           rec.Name,
		TokenPrefix:    rec.TokenPrefix,
		AllowedMethods: slices.Clone(rec.AllowedMethods),
		CreatedAt:      rec.CreatedAt,
	}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
