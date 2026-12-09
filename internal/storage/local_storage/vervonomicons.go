package local_storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/sys/unix"

	"go.redsock.ru/rerrors"
)

var (
	errVervonomiconStatePathMissing = errors.New("local_state_path must be configured to store vervonomicons")
)

const (
	vervonomiconDirectoryMode = 0o700
	vervonomiconLockMode      = 0o600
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
	return s.get(ctx, serviceName)
}

func (s *vervonomiconStorage) Put(ctx context.Context, serviceName string, files map[string][]byte) error {
	unlock, err := s.lock(serviceName)
	if err != nil {
		return rerrors.Wrap(err)
	}
	defer unlock()

	return s.put(ctx, serviceName, files)
}

func (s *vervonomiconStorage) CompareAndSet(
	ctx context.Context, serviceName string, expected, replacement map[string][]byte,
) (bool, error) {
	unlock, err := s.lock(serviceName)
	if err != nil {
		return false, rerrors.Wrap(err)
	}
	defer unlock()

	current, err := s.get(ctx, serviceName)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if !reflect.DeepEqual(current, expected) {
		return false, nil
	}

	if replacement == nil {
		err = s.deleteUnlocked(ctx, serviceName)
	} else {
		err = s.put(ctx, serviceName, replacement)
	}

	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return true, nil
}

func (s *vervonomiconStorage) get(ctx context.Context, serviceName string) (map[string][]byte, error) {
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

func (s *vervonomiconStorage) put(ctx context.Context, serviceName string, files map[string][]byte) error {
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
	if s.directory == "" {
		return nil
	}

	unlock, err := s.lock(serviceName)
	if err != nil {
		return rerrors.Wrap(err)
	}
	defer unlock()

	return s.deleteUnlocked(ctx, serviceName)
}

func (s *vervonomiconStorage) lock(serviceName string) (func(), error) {
	if s.directory == "" {
		return nil, rerrors.Wrap(errVervonomiconStatePathMissing)
	}

	err := os.MkdirAll(s.directory, vervonomiconDirectoryMode)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	file, err := os.OpenFile(s.filePath(serviceName)+".lock", os.O_CREATE|os.O_RDWR, vervonomiconLockMode)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = unix.Flock(int(file.Fd()), unix.LOCK_EX)
	if err != nil {
		_ = file.Close()

		return nil, rerrors.Wrap(err)
	}

	return func() { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN); _ = file.Close() }, nil
}

func (s *vervonomiconStorage) deleteUnlocked(ctx context.Context, serviceName string) error {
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
