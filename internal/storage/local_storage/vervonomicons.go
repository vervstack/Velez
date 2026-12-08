package local_storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"go.redsock.ru/rerrors"
)

var errVervonomiconStatePathMissing = errors.New("local_state_path must be configured to store vervonomicons")

const (
	vervonomiconDirectoryMode = 0o700
)

type vervonomiconStorage struct {
	directory string
}

func newVervonomiconStorage(localStatePath string) *vervonomiconStorage {
	if localStatePath == "" {
		return &vervonomiconStorage{}
	}

	return &vervonomiconStorage{directory: filepath.Join(filepath.Dir(localStatePath), "vervonomicons")}
}

func (s *vervonomiconStorage) Get(ctx context.Context, serviceName string) (map[string][]byte, error) {
	err := ctx.Err()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if s.directory == "" {
		return nil, nil
	}

	contents, err := os.ReadFile(s.filePath(serviceName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	var files map[string][]byte

	err = json.Unmarshal(contents, &files)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding stored vervonomicon")
	}

	return files, nil
}

func (s *vervonomiconStorage) Put(ctx context.Context, serviceName string, files map[string][]byte) error {
	err := ctx.Err()
	if err != nil {
		return rerrors.Wrap(err)
	}

	if s.directory == "" {
		return rerrors.Wrap(errVervonomiconStatePathMissing)
	}

	contents, err := json.Marshal(files)
	if err != nil {
		return rerrors.Wrap(err, "error encoding vervonomicon")
	}

	err = os.MkdirAll(s.directory, vervonomiconDirectoryMode)
	if err != nil {
		return rerrors.Wrap(err, "error creating vervonomicon directory")
	}

	file, err := os.CreateTemp(s.directory, ".vervonomicon-*")
	if err != nil {
		return rerrors.Wrap(err, "error creating temporary vervonomicon")
	}

	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.Write(contents)
	if err != nil {
		_ = file.Close()

		return rerrors.Wrap(err, "error writing vervonomicon")
	}

	err = file.Close()
	if err != nil {
		return rerrors.Wrap(err, "error closing vervonomicon")
	}

	err = os.Rename(file.Name(), s.filePath(serviceName))
	if err != nil {
		return rerrors.Wrap(err, "error replacing vervonomicon")
	}

	return nil
}

func (s *vervonomiconStorage) filePath(serviceName string) string {
	digest := sha256.Sum256([]byte(serviceName))

	return filepath.Join(s.directory, hex.EncodeToString(digest[:])+".json")
}

func (s *vervonomiconStorage) delete(ctx context.Context, serviceName string) error {
	err := ctx.Err()
	if err != nil {
		return rerrors.Wrap(err)
	}

	if s.directory == "" {
		return nil
	}

	err = os.Remove(s.filePath(serviceName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return rerrors.Wrap(err, "error deleting stored vervonomicon")
	}

	return nil
}
