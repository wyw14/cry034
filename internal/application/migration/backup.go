package migration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	domain "github.com/wyw14/cry034/internal/domain/migration"
)

var ErrInvalidBackup = errors.New("invalid backup manifest")

type backupPayload struct {
	SchemaVersion   int    `json:"schema_version"`
	PlanID          string `json:"plan_id"`
	ObservedRows    int    `json:"observed_rows"`
	CommittedOffset int    `json:"committed_offset"`
}

func (s *Service) Backup(ctx context.Context, planID string) ([]byte, error) {
	checkpoint, err := s.store.GetCheckpoint(ctx, planID)
	if err != nil {
		return nil, err
	}
	manifest := domain.BackupManifest{
		SchemaVersion:   1,
		PlanID:          planID,
		ObservedRows:    checkpoint.ObservedRows,
		CommittedOffset: checkpoint.CommittedOffset,
	}
	if err := validateBackupManifest(manifest); err != nil {
		return nil, err
	}
	digest, err := backupDigest(manifest)
	if err != nil {
		return nil, err
	}
	manifest.Checksum = digest
	return json.Marshal(manifest)
}

func DecodeBackup(raw []byte) (domain.BackupManifest, error) {
	var manifest domain.BackupManifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		return manifest, fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}
	if err := validateBackupManifest(manifest); err != nil {
		return manifest, err
	}
	provided, err := hex.DecodeString(manifest.Checksum)
	if err != nil || len(provided) != sha256.Size {
		return manifest, fmt.Errorf("%w: checksum must be a SHA-256 digest", ErrInvalidBackup)
	}
	expectedHex, err := backupDigest(manifest)
	if err != nil {
		return manifest, err
	}
	expected, err := hex.DecodeString(expectedHex)
	if err != nil {
		return manifest, err
	}
	if subtle.ConstantTimeCompare(provided, expected) != 1 {
		return manifest, fmt.Errorf("%w: checksum mismatch", ErrInvalidBackup)
	}
	return manifest, nil
}

func validateBackupManifest(manifest domain.BackupManifest) error {
	if manifest.SchemaVersion != 1 {
		return fmt.Errorf("%w: unsupported schema version %d", ErrInvalidBackup, manifest.SchemaVersion)
	}
	if strings.TrimSpace(manifest.PlanID) == "" {
		return fmt.Errorf("%w: plan_id is required", ErrInvalidBackup)
	}
	if manifest.ObservedRows < 0 {
		return fmt.Errorf("%w: observed_rows cannot be negative", ErrInvalidBackup)
	}
	if manifest.CommittedOffset < 0 || manifest.CommittedOffset > manifest.ObservedRows {
		return fmt.Errorf("%w: committed_offset is outside the observed rows", ErrInvalidBackup)
	}
	return nil
}

func backupDigest(manifest domain.BackupManifest) (string, error) {
	payload := backupPayload{
		SchemaVersion:   manifest.SchemaVersion,
		PlanID:          manifest.PlanID,
		ObservedRows:    manifest.ObservedRows,
		CommittedOffset: manifest.CommittedOffset,
	}
	canonical, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:]), nil
}
