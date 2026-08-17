package migration

import (
	"errors"
	"fmt"
)

var (
	ErrPackageRevisionChanged = errors.New("migration package changed after preview")
	ErrCheckpointMismatch     = errors.New("checkpoint does not belong to the previewed package")
)

type PackageSnapshot struct {
	PackageID string
	ProjectID string
	Checksum  string
	RowCount  int
}

func CapturePackageSnapshot(pkg DataPackage) PackageSnapshot {
	return PackageSnapshot{
		PackageID: pkg.ID,
		ProjectID: pkg.ProjectID,
		Checksum:  pkg.Checksum,
		RowCount:  len(pkg.Rows),
	}
}

func (snapshot PackageSnapshot) ValidatePackage(pkg DataPackage) error {
	if snapshot.PackageID == "" || snapshot.Checksum == "" || snapshot.RowCount < 0 {
		return fmt.Errorf("%w: preview has no source snapshot", ErrPackageRevisionChanged)
	}
	if pkg.ID != snapshot.PackageID {
		return fmt.Errorf("%w: package id is %q, want %q", ErrPackageRevisionChanged, pkg.ID, snapshot.PackageID)
	}
	if pkg.ProjectID != snapshot.ProjectID {
		return fmt.Errorf("%w: project is %q, want %q", ErrPackageRevisionChanged, pkg.ProjectID, snapshot.ProjectID)
	}
	if pkg.Checksum != snapshot.Checksum {
		return fmt.Errorf("%w: checksum differs from the confirmed preview", ErrPackageRevisionChanged)
	}
	if len(pkg.Rows) != snapshot.RowCount {
		return fmt.Errorf("%w: row count is %d, want %d", ErrPackageRevisionChanged, len(pkg.Rows), snapshot.RowCount)
	}
	return nil
}

func (snapshot PackageSnapshot) ValidateCheckpoint(checkpoint Checkpoint) error {
	if checkpoint.CommittedOffset < 0 || checkpoint.CommittedOffset > snapshot.RowCount {
		return fmt.Errorf("%w: committed offset %d is outside 0..%d", ErrCheckpointMismatch, checkpoint.CommittedOffset, snapshot.RowCount)
	}
	if checkpoint.ObservedRows != 0 && checkpoint.ObservedRows != snapshot.RowCount {
		return fmt.Errorf("%w: checkpoint observed %d rows, preview observed %d", ErrCheckpointMismatch, checkpoint.ObservedRows, snapshot.RowCount)
	}
	if checkpoint.PackageChecksum != "" && checkpoint.PackageChecksum != snapshot.Checksum {
		return fmt.Errorf("%w: checkpoint package checksum differs", ErrCheckpointMismatch)
	}
	return nil
}

func ClonePackage(pkg DataPackage) DataPackage {
	clone := pkg
	clone.Rows = make([]DataRow, len(pkg.Rows))
	for rowIndex, row := range pkg.Rows {
		clone.Rows[rowIndex] = DataRow{SourceID: row.SourceID, Fields: make([]PackageField, len(row.Fields))}
		copy(clone.Rows[rowIndex].Fields, row.Fields)
	}
	return clone
}
