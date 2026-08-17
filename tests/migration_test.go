package tests

import (
	"context"
	app "github.com/wyw14/cry034/internal/application/migration"
	domain "github.com/wyw14/cry034/internal/domain/migration"
	"github.com/wyw14/cry034/internal/repository/memory"
	"go.uber.org/zap"
	"sync"
	"testing"
	"time"
)

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC) }
func setup(t *testing.T) (*app.Service, *memory.Store) {
	t.Helper()
	store := memory.NewStore()
	ctx := context.Background()
	now := time.Now()
	if err := store.PutTemplate(ctx, domain.TemplateVersion{ID: "tpl-v2", ProjectID: "p1", Number: 2, State: domain.Published, PublishedAt: &now, Version: 1}); err != nil {
		t.Fatal(err)
	}
	rows := []domain.DataRow{{SourceID: "r1", Fields: []domain.PackageField{{Name: "temperature", Value: 20.0}}}, {SourceID: "r2", Fields: []domain.PackageField{{Name: "temperature", Value: 21.0}}}, {SourceID: "r3", Fields: []domain.PackageField{{Name: "temperature", Value: 22.0}}}}
	if err := store.PutPackage(ctx, domain.NewPackage("pkg", "p1", "json", rows)); err != nil {
		t.Fatal(err)
	}
	return app.NewService(store, clock{}, zap.NewNop()), store
}
func rules() []domain.MappingRule {
	return []domain.MappingRule{{Source: "temperature", Target: "temperature_c", Mode: "direct"}}
}
func TestUnknownFieldsBlockExecution(t *testing.T) {
	svc, store := setup(t)
	pkg := domain.NewPackage("unknown", "p1", "json", []domain.DataRow{{SourceID: "r1", Fields: []domain.PackageField{{Name: "temperature", Value: 20}, {Name: "legacy_code", Value: "x"}}}})
	_ = store.PutPackage(context.Background(), pkg)
	preview, err := svc.Preview(context.Background(), "plan", "unknown", "tpl-v2", rules())
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Risks) != 1 || !preview.Risks[0].Blocking {
		t.Fatalf("expected blocking unknown field: %#v", preview.Risks)
	}
}
func TestSegmentCheckpointOnlyAdvancesAfterCommit(t *testing.T) {
	svc, store := setup(t)
	_, _ = svc.Preview(context.Background(), "plan", "pkg", "tpl-v2", rules())
	run, err := svc.Confirm(context.Background(), "plan", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Execute(context.Background(), run, 1, 1); err == nil {
		t.Fatal("expected injected failure")
	}
	cp, _ := store.GetCheckpoint(context.Background(), "plan")
	if cp.CommittedOffset != 1 {
		t.Fatalf("checkpoint=%d", cp.CommittedOffset)
	}
	if err = svc.Execute(context.Background(), run, 1, -1); err != nil {
		t.Fatal(err)
	}
	entries, _ := store.ListLedger(context.Background(), "plan")
	if len(entries) != 3 {
		t.Fatalf("entries=%d", len(entries))
	}
}
func TestPlanConfirmationIsIdempotentAndExclusive(t *testing.T) {
	svc, _ := setup(t)
	_, _ = svc.Preview(context.Background(), "plan", "pkg", "tpl-v2", rules())
	var wg sync.WaitGroup
	wg.Add(2)
	runs := make(chan domain.Run, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			run, err := svc.Confirm(context.Background(), "plan", "same-key")
			runs <- run
			errs <- err
		}()
	}
	wg.Wait()
	close(runs)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	id := ""
	for run := range runs {
		if id == "" {
			id = run.ID
		} else if run.ID != id {
			t.Fatalf("multiple runs %s %s", id, run.ID)
		}
	}
}
func TestInactiveTemplateRequiresNewPreview(t *testing.T) {
	svc, store := setup(t)
	_, _ = svc.Preview(context.Background(), "plan", "pkg", "tpl-v2", rules())
	old, _ := store.GetTemplate(context.Background(), "tpl-v2")
	old.State = domain.Deactivated
	_ = store.PutTemplate(context.Background(), old)
	if _, err := svc.Confirm(context.Background(), "plan", "key"); err == nil {
		t.Fatal("inactive template confirmed")
	}
}
func TestBackupPreservesCommittedBoundary(t *testing.T) {
	svc, _ := setup(t)
	_, _ = svc.Preview(context.Background(), "plan", "pkg", "tpl-v2", rules())
	run, _ := svc.Confirm(context.Background(), "plan", "key")
	_ = svc.Execute(context.Background(), run, 2, 2)
	raw, err := svc.Backup(context.Background(), "plan")
	if err != nil {
		t.Fatal(err)
	}
	m, err := app.DecodeBackup(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.CommittedOffset != 2 || m.ObservedRows != 3 {
		t.Fatalf("manifest %#v", m)
	}
}

func TestMigrationAppliesMappingConversions001(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	now := time.Now()
	if err := store.PutTemplate(ctx, domain.TemplateVersion{ID: "tpl-conversion", ProjectID: "p1", Number: 3, State: domain.Published, PublishedAt: &now, Version: 1}); err != nil {
		t.Fatal(err)
	}
	pkg := domain.NewPackage("pkg-conversion", "p1", "json", []domain.DataRow{{
		SourceID: "reading-1",
		Fields: []domain.PackageField{
			{Name: "temperature_f", Value: 68.0},
			{Name: "condition_code", Value: "A"},
		},
	}})
	if err := store.PutPackage(ctx, pkg); err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(store, clock{}, zap.NewNop())
	rules := []domain.MappingRule{
		{Source: "temperature_f", Target: "temperature_c", Mode: "unit", FromUnit: "F", ToUnit: "C"},
		{Source: "condition_code", Target: "condition", Mode: "enum", Enum: map[string]string{"A": "active", "I": "inactive"}},
		{Source: "operator_note", Target: "note", Mode: "direct", DefaultValue: "未填写"},
	}
	if _, err := svc.Preview(ctx, "plan-conversion", pkg.ID, "tpl-conversion", rules); err != nil {
		t.Fatal(err)
	}
	run, err := svc.Confirm(ctx, "plan-conversion", "conversion-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Execute(ctx, run, 1, -1); err != nil {
		t.Fatal(err)
	}
	entries, err := store.ListLedger(ctx, "plan-conversion")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("ledger entries=%d, want 1", len(entries))
	}
	got := entries[0].Target
	if got["temperature_c"] != 20.0 || got["condition"] != "active" || got["note"] != "未填写" {
		t.Fatalf("converted target=%#v, want temperature_c=20 condition=active note=未填写", got)
	}
}
