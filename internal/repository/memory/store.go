package memory

import (
	"context"
	domain "github.com/wyw14/cry034/internal/domain/migration"
	"sync"
	"time"
)

type Store struct {
	mu           sync.Mutex
	templates    map[string]domain.TemplateVersion
	packages     map[string]domain.DataPackage
	plans        map[string]domain.Plan
	runs         map[string]domain.Run
	claims       map[string]string
	checkpoints  map[string]domain.Checkpoint
	ledger       map[string][]domain.LedgerEntry
	fingerprints map[string]bool
	sources      map[string]domain.SourceSnapshot
	intake       map[string]domain.IntakeBatch
}

func NewStore() *Store {
	return &Store{templates: map[string]domain.TemplateVersion{}, packages: map[string]domain.DataPackage{}, plans: map[string]domain.Plan{}, runs: map[string]domain.Run{}, claims: map[string]string{}, checkpoints: map[string]domain.Checkpoint{}, ledger: map[string][]domain.LedgerEntry{}, fingerprints: map[string]bool{}, sources: map[string]domain.SourceSnapshot{}, intake: map[string]domain.IntakeBatch{}}
}
func (s *Store) PutTemplate(_ context.Context, v domain.TemplateVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.templates[v.ID] = v
	return nil
}
func (s *Store) GetTemplate(_ context.Context, id string) (domain.TemplateVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.templates[id]
	if !ok {
		return v, domain.ErrNotFound
	}
	return v, nil
}
func (s *Store) PutPackage(_ context.Context, v domain.DataPackage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.packages[v.ID] = v
	return nil
}
func (s *Store) GetPackage(_ context.Context, id string) (domain.DataPackage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.packages[id]
	if !ok {
		return v, domain.ErrNotFound
	}
	return v, nil
}
func (s *Store) PutPlan(_ context.Context, v domain.Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[v.ID] = v
	return nil
}
func (s *Store) GetPlan(_ context.Context, id string) (domain.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.plans[id]
	if !ok {
		return v, domain.ErrNotFound
	}
	return v, nil
}
func (s *Store) ClaimPlan(_ context.Context, id string, version int64, key string) (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.claims[id+":"+key]; ok {
		return s.runs[existing], nil
	}
	p, ok := s.plans[id]
	if !ok {
		return domain.Run{}, domain.ErrNotFound
	}
	if p.Version != version || p.State != domain.Previewed {
		return domain.Run{}, domain.ErrConflict
	}
	p.State = domain.Running
	p.Version++
	s.plans[id] = p
	run := domain.Run{ID: "run-" + id, PlanID: id, State: domain.Running, StartedAt: time.Now().UTC()}
	s.runs[run.ID] = run
	s.claims[id+":"+key] = run.ID
	return run, nil
}
func (s *Store) CommitSegment(_ context.Context, run domain.Run, entries []domain.LedgerEntry, cp domain.Checkpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range entries {
		key := entry.ProjectID + ":" + entry.Fingerprint
		if s.fingerprints[key] {
			continue
		}
		s.fingerprints[key] = true
		s.ledger[run.PlanID] = append(s.ledger[run.PlanID], entry)
	}
	s.checkpoints[run.PlanID] = cp
	return nil
}
func (s *Store) GetCheckpoint(_ context.Context, id string) (domain.Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.checkpoints[id]
	if !ok {
		return domain.Checkpoint{PlanID: id}, domain.ErrNotFound
	}
	return v, nil
}
func (s *Store) ListLedger(_ context.Context, id string) ([]domain.LedgerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.LedgerEntry(nil), s.ledger[id]...), nil
}

func (s *Store) FindSourceByDigest(_ context.Context, projectID, digest string) (domain.SourceSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snapshot := range s.sources {
		if snapshot.ProjectID == projectID && snapshot.Digest == digest {
			return snapshot, nil
		}
	}
	return domain.SourceSnapshot{}, domain.ErrNotFound
}

func (s *Store) ApplyIntake(_ context.Context, batch domain.IntakeBatch, accepted []domain.SourceSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snapshot := range accepted {
		s.sources[snapshot.ProjectID+":"+snapshot.SourceID+":"+snapshot.Digest] = snapshot
		s.ledger[batch.ID] = append(s.ledger[batch.ID], domain.LedgerEntry{
			ProjectID:   snapshot.ProjectID,
			PlanID:      batch.ID,
			SourceID:    snapshot.SourceID,
			Fingerprint: snapshot.Digest,
			Target:      snapshot.Target,
		})
	}
	s.intake[batch.ID] = batch
	return nil
}

func (s *Store) SaveIntakeReview(_ context.Context, batch domain.IntakeBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.intake[batch.ID] = batch
	return nil
}

func (s *Store) GetIntakeReview(_ context.Context, batchID string) (domain.IntakeBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch, ok := s.intake[batchID]
	if !ok {
		return domain.IntakeBatch{}, domain.ErrNotFound
	}
	return batch, nil
}
