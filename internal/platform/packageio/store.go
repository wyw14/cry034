package packageio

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

type Store struct {
	Root     string
	MaxBytes int64
}

func (s Store) Save(ctx context.Context, name string, r io.Reader) (string, error) {
	if filepath.IsAbs(name) || strings.Contains(name, "..") || ctx.Err() != nil {
		return "", errors.New("invalid package path")
	}
	b, err := io.ReadAll(io.LimitReader(r, s.MaxBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(b)) > s.MaxBytes {
		return "", errors.New("package too large")
	}
	sum := sha256.Sum256(b)
	key := hex.EncodeToString(sum[:]) + filepath.Ext(name)
	if err = os.MkdirAll(s.Root, 0750); err != nil {
		return "", err
	}
	return key, os.WriteFile(filepath.Join(s.Root, key), b, 0600)
}
