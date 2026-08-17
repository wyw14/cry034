package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
)

var ErrDecisionRequired = errors.New("source conflict requires a decision")

type IntakeState string

const (
	IntakeApplied          IntakeState = "applied"
	IntakeAwaitingDecision IntakeState = "awaiting_decision"
)

type ReviewChoice string

const (
	KeepExisting   ReviewChoice = "keep_existing"
	AcceptIncoming ReviewChoice = "accept_incoming"
)

type IntakeCandidate struct {
	SourceID string
	Target   map[string]any
}

type SourceSnapshot struct {
	ProjectID string
	SourceID  string
	Digest    string
	Target    map[string]any
}

type SourceConflict struct {
	SourceID       string
	ExistingDigest string
	IncomingDigest string
	Existing       map[string]any
	Incoming       map[string]any
}

type IntakeBatch struct {
	ID         string
	ProjectID  string
	State      IntakeState
	Candidates []IntakeCandidate
	Conflicts  []SourceConflict
}

func ContentDigest(target map[string]any) string {
	keys := make([]string, 0, len(target))
	for key := range target {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, key := range keys {
		h.Write([]byte(key))
		h.Write([]byte(fmt.Sprint(target[key])))
	}
	return hex.EncodeToString(h.Sum(nil))
}
