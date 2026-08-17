package tests

import (
	"context"
	"testing"
	"time"

	app "github.com/wyw14/cry034/internal/application/migration"
	domain "github.com/wyw14/cry034/internal/domain/migration"
	"github.com/wyw14/cry034/internal/repository/memory"
	"go.uber.org/zap"
)

func TestChangedDuplicateSourceEntersReviewInbox005(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	service := app.NewService(store, fixedClock005{}, zap.NewNop())

	original := domain.IntakeCandidate{SourceID: "meter-17", Target: map[string]any{"location": "north", "reading": 18}}
	seed, err := service.SubmitIntake(ctx, "seed-batch", "project-a", []domain.IntakeCandidate{original})
	if err != nil || seed.State != domain.IntakeApplied {
		t.Fatalf("seed intake = (%s, %v)", seed.State, err)
	}

	before, err := store.ListLedger(ctx, "review-batch")
	if err != nil || len(before) != 0 {
		t.Fatalf("unexpected review ledger before submit: %#v, %v", before, err)
	}
	incoming := []domain.IntakeCandidate{
		{SourceID: "meter-22", Target: map[string]any{"location": "south", "reading": 7}},
		{SourceID: "meter-17", Target: map[string]any{"location": "north", "reading": 41}},
	}
	result, err := service.SubmitIntake(ctx, "review-batch", "project-a", incoming)
	if err != nil {
		t.Fatalf("submit changed source: %v", err)
	}
	if result.State != domain.IntakeAwaitingDecision {
		t.Fatalf("state=%q, want %q", result.State, domain.IntakeAwaitingDecision)
	}
	if len(result.Conflicts) != 1 || result.Conflicts[0].SourceID != "meter-17" {
		t.Fatalf("conflicts=%#v", result.Conflicts)
	}
	if result.Conflicts[0].ExistingDigest == result.Conflicts[0].IncomingDigest {
		t.Fatal("changed source was reported with equal digests")
	}
	after, err := store.ListLedger(ctx, "review-batch")
	if err != nil || len(after) != 0 {
		t.Fatalf("review batch was partially applied: %#v, %v", after, err)
	}
	queued, err := service.IntakeReview(ctx, "review-batch")
	if err != nil || queued.State != domain.IntakeAwaitingDecision {
		t.Fatalf("review inbox = (%#v, %v)", queued, err)
	}
	resolved, err := service.ResolveIntake(ctx, "review-batch", map[string]domain.ReviewChoice{"meter-17": domain.KeepExisting})
	if err != nil || resolved.State != domain.IntakeApplied {
		t.Fatalf("resolve review = (%#v, %v)", resolved, err)
	}
	committed, err := store.ListLedger(ctx, "review-batch")
	if err != nil || len(committed) != 1 || committed[0].SourceID != "meter-22" {
		t.Fatalf("resolved ledger=%#v, %v", committed, err)
	}
}

type fixedClock005 struct{}

func (fixedClock005) Now() time.Time { return time.Unix(1_720_000_005, 0).UTC() }
