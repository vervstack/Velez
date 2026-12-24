package secrets

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	secretDirPerm  = 0o700
	secretFilePerm = 0o600
)

type fileStorage struct {
	path string
	mu   sync.RWMutex
}

// NewFile returns a SecretsStorage backed by a single JSON file at path
// with 0600 permissions and atomic writes.
func NewFile(path string) storage.SecretsStorage {
	return &fileStorage{
		path: path,
	}
}

func (f *fileStorage) PutSecret(_ context.Context, ref domain.SecretRef, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	data, err := f.loadLocked()
	if err != nil {
		return rerrors.Wrap(err)
	}

	data[ref.String()] = value

	return f.saveLocked(data)
}

func (f *fileStorage) GetSecret(_ context.Context, ref domain.SecretRef) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	data, err := f.loadLocked()
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	value, ok := data[ref.String()]
	if !ok {
		return "", rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	return value, nil
}

func (f *fileStorage) DeleteSecret(_ context.Context, ref domain.SecretRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	data, err := f.loadLocked()
	if err != nil {
		return rerrors.Wrap(err)
	}

	key := ref.String()
	_, ok := data[key]

	if !ok {
		return rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	delete(data, key)

	return f.saveLocked(data)
}

func (f *fileStorage) ListSecretRefs(_ context.Context, scope, owner string) ([]domain.SecretRef, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	data, err := f.loadLocked()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var refs []domain.SecretRef

	for rawRef := range data {
		parsed, parseErr := domain.ParseSecretRef(rawRef)
		if parseErr != nil {
			continue
		}

		if scope != "" && parsed.Scope != scope {
			continue
		}

		if owner != "" && parsed.Owner != owner {
			continue
		}

		refs = append(refs, parsed)
	}

	sort.Slice(refs, func(i, j int) bool {
		return refs[i].String() < refs[j].String()
	})

	return refs, nil
}

func (f *fileStorage) loadLocked() (map[string]string, error) {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string), nil
		}

		return nil, rerrors.Wrap(err, "error reading secrets file")
	}

	if len(raw) == 0 {
		return make(map[string]string), nil
	}

	data := make(map[string]string)

	err = json.Unmarshal(raw, &data)
	if err != nil {
		return nil, rerrors.Wrap(err, "error unmarshaling secrets file")
	}

	return data, nil
}

func (f *fileStorage) saveLocked(data map[string]string) error {
	dir := filepath.Dir(f.path)

	err := os.MkdirAll(dir, secretDirPerm)
	if err != nil {
		return rerrors.Wrap(err, "error creating secrets directory")
	}

	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return rerrors.Wrap(err, "error marshaling secrets file")
	}

	tmp, err := os.CreateTemp(dir, ".secrets-*.tmp")
	if err != nil {
		return rerrors.Wrap(err, "error creating temp secrets file")
	}

	tmpName := tmp.Name()

	_, err = tmp.Write(encoded)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)

		return rerrors.Wrap(err, "error writing temp secrets file")
	}

	err = tmp.Chmod(secretFilePerm)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)

		return rerrors.Wrap(err, "error setting permissions on secrets file")
	}

	err = tmp.Close()
	if err != nil {
		_ = os.Remove(tmpName)

		return rerrors.Wrap(err, "error closing temp secrets file")
	}

	err = os.Rename(tmpName, f.path)
	if err != nil {
		_ = os.Remove(tmpName)

		return rerrors.Wrap(err, "error renaming secrets file")
	}

	return nil
}
