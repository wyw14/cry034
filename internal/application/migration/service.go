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
	GetSourceSnapshot(context.Context, string, string) (domain.SourceSnapshot, error)
	ApplyIntake(context.Context, domain.IntakeBatch, []domain.SourceSnapshot) error
	SaveIntakeReview(context.Context, domain.IntakeBatch) error
	GetIntakeReview(context.Context, string) (domain.IntakeBatch, error)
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
	plan := domain.Plan{ID: planID, ProjectID: pkg.ProjectID, PackageID: packageID, TemplateID: templateID, Rules: rules, State: domain.Previewed, Preview: preview, Version: 1}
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
	plan, err := s.store.GetPlan(ctx, run.PlanID)
	if err != nil {
		return err
	}
	pkg, err := s.store.GetPackage(ctx, plan.PackageID)
	if err != nil {
		return err
	}
	cp, _ := s.store.GetCheckpoint(ctx, plan.ID)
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
		checkpoint := domain.Checkpoint{PlanID: plan.ID, CommittedOffset: end, ObservedRows: len(pkg.Rows), UpdatedAt: s.clock.Now()}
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

func (s *Service) SubmitIntake(ctx context.Context, batchID, projectID string, candidates []domain.IntakeCandidate) (domain.IntakeBatch, error) {
	batch := domain.IntakeBatch{
		ID:         batchID,
		ProjectID:  projectID,
		State:      domain.IntakeApplied,
		Candidates: append([]domain.IntakeCandidate(nil), candidates...),
	}
	accepted := make([]domain.SourceSnapshot, 0, len(candidates))
	for _, candidate := range candidates {
		incoming := domain.SourceSnapshot{
			ProjectID: projectID,
			SourceID:  candidate.SourceID,
			Digest:    domain.ContentDigest(candidate.Target),
			Target:    candidate.Target,
		}
		existing, err := s.store.GetSourceSnapshot(ctx, projectID, candidate.SourceID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			accepted = append(accepted, incoming)
		case err != nil:
			return domain.IntakeBatch{}, err
		case existing.Digest == incoming.Digest:
			continue
		default:
			batch.Conflicts = append(batch.Conflicts, domain.SourceConflict{
				SourceID:       candidate.SourceID,
				ExistingDigest: existing.Digest,
				IncomingDigest: incoming.Digest,
				Existing:       existing.Target,
				Incoming:       candidate.Target,
			})
		}
	}
	if len(batch.Conflicts) > 0 {
		batch.State = domain.IntakeAwaitingDecision
		if err := s.store.SaveIntakeReview(ctx, batch); err != nil {
			return domain.IntakeBatch{}, err
		}
		return batch, nil
	}
	if err := s.store.ApplyIntake(ctx, batch, accepted); err != nil {
		return domain.IntakeBatch{}, err
	}
	return batch, nil
}

func (s *Service) IntakeReview(ctx context.Context, batchID string) (domain.IntakeBatch, error) {
	return s.store.GetIntakeReview(ctx, batchID)
}

func (s *Service) ResolveIntake(ctx context.Context, batchID string, choices map[string]domain.ReviewChoice) (domain.IntakeBatch, error) {
	batch, err := s.store.GetIntakeReview(ctx, batchID)
	if err != nil {
		return domain.IntakeBatch{}, err
	}
	if batch.State != domain.IntakeAwaitingDecision {
		return domain.IntakeBatch{}, domain.ErrInvalidState
	}
	conflicted := make(map[string]domain.SourceConflict, len(batch.Conflicts))
	for _, conflict := range batch.Conflicts {
		choice, ok := choices[conflict.SourceID]
		if !ok || (choice != domain.KeepExisting && choice != domain.AcceptIncoming) {
			return domain.IntakeBatch{}, domain.ErrDecisionRequired
		}
		conflicted[conflict.SourceID] = conflict
	}
	accepted := make([]domain.SourceSnapshot, 0, len(batch.Candidates))
	for _, candidate := range batch.Candidates {
		_, hasConflict := conflicted[candidate.SourceID]
		if hasConflict && choices[candidate.SourceID] == domain.KeepExisting {
			continue
		}
		if hasConflict || !sourceAlreadyCurrent(ctx, s.store, batch.ProjectID, candidate) {
			accepted = append(accepted, domain.SourceSnapshot{
				ProjectID: batch.ProjectID,
				SourceID:  candidate.SourceID,
				Digest:    domain.ContentDigest(candidate.Target),
				Target:    candidate.Target,
			})
		}
	}
	batch.State = domain.IntakeApplied
	if err := s.store.ApplyIntake(ctx, batch, accepted); err != nil {
		return domain.IntakeBatch{}, err
	}
	return batch, nil
}

func sourceAlreadyCurrent(ctx context.Context, store Store, projectID string, candidate domain.IntakeCandidate) bool {
	existing, err := store.GetSourceSnapshot(ctx, projectID, candidate.SourceID)
	return err == nil && existing.Digest == domain.ContentDigest(candidate.Target)
}
