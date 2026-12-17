package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type FileStorage interface {
	Save(
		ctx context.Context,
		key string,
		src io.Reader,
		maxBytes int64,
	) (int64, string, error)

	Open(ctx context.Context, key string) (io.ReadCloser, error)

	Delete(ctx context.Context, key string) error
}

type LocalStorage struct {
	root string
}

func NewLocalStorage(root string) *LocalStorage {
	if root == "" {
		root = "./storage/knowledge"
	}

	return &LocalStorage{root: root}
}

func (s *LocalStorage) safePath(key string) (string, error) {
	if key == "" || filepath.IsAbs(key) {
		return "", errors.New("invalid storage key")
	}

	cleanKey := filepath.Clean(filepath.FromSlash(key))

	if cleanKey == "." || cleanKey == ".." ||
		strings.HasPrefix(cleanKey, ".."+string(os.PathSeparator)) {
		return "", errors.New("invalid storage key")
	}

	root, err := filepath.Abs(s.root)
	if err != nil {
		return "", err
	}

	target, err := filepath.Abs(filepath.Join(root, cleanKey))
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}

	if rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("storage path traversal rejected")
	}

	return target, nil
}

func (s *LocalStorage) Save(
	ctx context.Context,
	key string,
	src io.Reader,
	maxBytes int64,
) (int64, string, error) {
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}

	path, err := s.safePath(key)
	if err != nil {
		return 0, "", err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return 0, "", err
	}

	tmp := path + ".tmp"

	file, err := os.OpenFile(
		tmp,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)
	if err != nil {
		return 0, "", err
	}

	cleanup := func() {
		file.Close()
		os.Remove(tmp)
	}

	hash := sha256.New()

	limited := io.LimitReader(src, maxBytes+1)

	size, err := io.Copy(
		io.MultiWriter(file, hash),
		limited,
	)

	if err != nil {
		cleanup()
		return 0, "", err
	}

	if size > maxBytes {
		cleanup()
		return 0, "", errors.New("file exceeds maximum size")
	}

	if err := ctx.Err(); err != nil {
		cleanup()
		return 0, "", err
	}

	if err := file.Sync(); err != nil {
		cleanup()
		return 0, "", err
	}

	if err := file.Close(); err != nil {
		os.Remove(tmp)
		return 0, "", err
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return 0, "", err
	}

	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *LocalStorage) Open(
	ctx context.Context,
	key string,
) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	path, err := s.safePath(key)
	if err != nil {
		return nil, err
	}

	return os.Open(path)
}

func (s *LocalStorage) Delete(
	ctx context.Context,
	key string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	path, err := s.safePath(key)
	if err != nil {
		return err
	}

	err = os.Remove(path)

	if os.IsNotExist(err) {
		return nil
	}

	return err
}
