package migration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	domain "github.com/wyw14/cry034/internal/domain/migration"
	"go.uber.org/zap"
)

type Clock interface{ Now() time.Time }
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

type Store interface {
	PutTemplate(context.Context, domain.TemplateVersion) error
	GetTemplate(context.Context, string) (domain.TemplateVersion, error)
	PutPackage(context.Context, domain.DataPackage) error
	GetPackage(context.Context, string) (domain.DataPackage, error)
	PutPlan(context.Context, domain.Plan) error
	GetPlan(context.Context, string) (domain.Plan, error)
	ClaimPlan(context.Context, string, int64, string) (domain.Run, error)
	CommitSegment(context.Context, domain.Run, []domain.LedgerEntry, domain.Checkpoint) error
	GetCheckpoint(context.Context, string) (domain.Checkpoint, error)
	ListLedger(context.Context, string) ([]domain.LedgerEntry, error)
}

type Service struct {
	store  Store
	clock  Clock
	logger *zap.Logger
	mu     sync.Mutex
	claims map[string]domain.Run
}

func NewService(store Store, clock Clock, logger *zap.Logger) *Service {
	return &Service{store: store, clock: clock, logger: logger, claims: map[string]domain.Run{}}
}
func (s *Service) Preview(ctx context.Context, planID, packageID, templateID string, rules []domain.MappingRule) (domain.Preview, error) {
	pkg, err := s.store.GetPackage(ctx, packageID)
	if err != nil {
		return domain.Preview{}, err
	}
	tpl, err := s.store.GetTemplate(ctx, templateID)
	if err != nil {
		return domain.Preview{}, err
	}
	if !tpl.Active() {
		return domain.Preview{}, domain.ErrTemplateInactive
	}
	risks := domain.BuildRisks(pkg.Rows, rules)
	mapped, unknown := []string{}, []string{}
	if len(pkg.Rows) > 0 {
		mapped, unknown = domain.AnalyzeFields(pkg.Rows[0], rules)
	}
	preview := domain.Preview{PlanID: planID, Risks: risks, InputRows: len(pkg.Rows), MappedFields: mapped, UnknownFields: unknown}
	plan := domain.Plan{ID: planID, ProjectID: pkg.ProjectID, PackageID: packageID, TemplateID: templateID, Rules: rules, State: domain.Previewed, Preview: preview, Source: domain.CapturePackageSnapshot(pkg), Version: 1}
	return preview, s.store.PutPlan(ctx, plan)
}
func (s *Service) Confirm(ctx context.Context, planID, key string) (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	claimKey := planID + ":" + key
	if existing, ok := s.claims[claimKey]; ok {
		return existing, nil
	}
	plan, err := s.store.GetPlan(ctx, planID)
	if err != nil {
		return domain.Run{}, err
	}
	tpl, err := s.store.GetTemplate(ctx, plan.TemplateID)
	if err != nil {
		return domain.Run{}, err
	}
	if err = plan.CanConfirm(tpl); err != nil {
		return domain.Run{}, err
	}
	run, err := s.store.ClaimPlan(ctx, planID, plan.Version, key)
	if err == nil {
		s.claims[claimKey] = run
	}
	return run, err
}
func (s *Service) Execute(ctx context.Context, run domain.Run, segmentSize int, failAtOffset int) error {
	if segmentSize <= 0 {
		return fmt.Errorf("segment size must be positive")
	}
	plan, err := s.store.GetPlan(ctx, run.PlanID)
	if err != nil {
		return err
	}
	pkg, err := s.store.GetPackage(ctx, plan.PackageID)
	if err != nil {
		return err
	}
	if err := plan.Source.ValidatePackage(pkg); err != nil {
		return err
	}
	cp, checkpointErr := s.store.GetCheckpoint(ctx, plan.ID)
	if checkpointErr != nil && !errors.Is(checkpointErr, domain.ErrNotFound) {
		return checkpointErr
	}
	if checkpointErr != nil {
		cp = domain.Checkpoint{PlanID: plan.ID}
	}
	if err := plan.Source.ValidateCheckpoint(cp); err != nil {
		return err
	}
	for start := cp.CommittedOffset; start < len(pkg.Rows); start += segmentSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + segmentSize
		if end > len(pkg.Rows) {
			end = len(pkg.Rows)
		}
		entries := make([]domain.LedgerEntry, 0, end-start)
		for _, row := range pkg.Rows[start:end] {
			target, err := applyRules(row, plan.Rules)
			if err != nil {
				return err
			}
			entries = append(entries, domain.LedgerEntry{ProjectID: plan.ProjectID, PlanID: plan.ID, SourceID: row.SourceID, Fingerprint: domain.Fingerprint(plan.ProjectID, row.SourceID, target), Target: target})
		}
		checkpoint := domain.Checkpoint{PlanID: plan.ID, PackageChecksum: plan.Source.Checksum, CommittedOffset: end, ObservedRows: len(pkg.Rows), UpdatedAt: s.clock.Now()}
		if start == failAtOffset {
			return errors.New("injected segment failure")
		}
		if err = s.store.CommitSegment(ctx, run, entries, checkpoint); err != nil {
			return err
		}
	}
	return nil
}
func applyRules(row domain.DataRow, rules []domain.MappingRule) (map[string]any, error) {
	src := map[string]any{}
	for _, f := range row.Fields {
		src[f.Name] = f.Value
	}
	target := map[string]any{}
	for _, rule := range rules {
		value, ok := src[rule.Source]
		if !ok {
			value = rule.DefaultValue
		}
		if rule.Mode == "retain_as_metadata" {
			target["metadata."+rule.Source] = value
		} else {
			target[rule.Target] = value
		}
	}
	return target, nil
}
func (s *Service) Backup(ctx context.Context, planID string) ([]byte, error) {
	cp, err := s.store.GetCheckpoint(ctx, planID)
	if err != nil {
		return nil, err
	}
	manifest := domain.BackupManifest{SchemaVersion: 1, PlanID: planID, ObservedRows: cp.ObservedRows, CommittedOffset: cp.CommittedOffset}
	raw, _ := json.Marshal(manifest)
	manifest.Checksum = fmt.Sprintf("%x", len(raw))
	return json.Marshal(manifest)
}
func DecodeBackup(raw []byte) (domain.BackupManifest, error) {
	var m domain.BackupManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, err
	}
	if m.SchemaVersion != 1 || m.CommittedOffset < 0 || m.CommittedOffset > m.ObservedRows {
		return m, errors.New("invalid backup manifest")
	}
	return m, nil
}
