package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("conflict")
	ErrTemplateInactive = errors.New("template is not active")
	ErrTemplateChanged  = errors.New("template changed after preview")
	ErrBlockingRisk     = errors.New("migration has blocking risks")
	ErrInvalidState     = errors.New("invalid migration state")
)

type TemplateState string

const (
	Draft           TemplateState = "draft"
	PendingApproval TemplateState = "pending_approval"
	Published       TemplateState = "published"
	Deactivated     TemplateState = "deactivated"
)

type PlanState string

const (
	PlanDraft     PlanState = "draft"
	Previewed     PlanState = "previewed"
	Confirmed     PlanState = "confirmed"
	Running       PlanState = "running"
	Completed     PlanState = "completed"
	PartialFailed PlanState = "partial_failed"
	Recoverable   PlanState = "recoverable"
	RolledBack    PlanState = "rolled_back"
)

type FieldDefinition struct {
	Name, Type, Unit string
	Required         bool
	Enum             map[string]string
}
type TemplateVersion struct {
	ID, ProjectID string
	Number        int
	State         TemplateState
	Fields        []FieldDefinition
	PublishedAt   *time.Time
	Version       int64
}
type PackageField struct {
	Name  string
	Value any
}
type DataRow struct {
	SourceID string
	Fields   []PackageField
}
type DataPackage struct {
	ID, ProjectID, Format, Checksum string
	Rows                            []DataRow
}
type MappingRule struct {
	Source, Target, Mode, DefaultValue, FromUnit, ToUnit string
	Enum                                                 map[string]string
}
type Risk struct {
	Code, Field, Message string
	Blocking             bool
}
type Preview struct {
	PlanID                      string
	Risks                       []Risk
	InputRows                   int
	MappedFields, UnknownFields []string
}
type Plan struct {
	ID, ProjectID, PackageID, TemplateID, IdempotencyKey string
	State                                                PlanState
	Rules                                                []MappingRule
	Preview                                              Preview
	TemplateBinding                                      TemplateBinding
	Version                                              int64
}
type Checkpoint struct {
	PlanID          string
	CommittedOffset int
	ObservedRows    int
	UpdatedAt       time.Time
}
type Run struct {
	ID, PlanID  string
	State       PlanState
	StartedAt   time.Time
	CompletedAt *time.Time
}
type LedgerEntry struct {
	ProjectID, PlanID, SourceID, Fingerprint string
	Target                                   map[string]any
}
type BackupManifest struct {
	SchemaVersion   int    `json:"schema_version"`
	PlanID          string `json:"plan_id"`
	ObservedRows    int    `json:"observed_rows"`
	CommittedOffset int    `json:"committed_offset"`
	Checksum        string `json:"checksum"`
}

func NewPackage(id, project, format string, rows []DataRow) DataPackage {
	h := sha256.New()
	for _, row := range rows {
		h.Write([]byte(row.SourceID))
		for _, f := range row.Fields {
			h.Write([]byte(f.Name))
			h.Write([]byte(fmt.Sprint(f.Value)))
		}
	}
	return DataPackage{ID: id, ProjectID: project, Format: strings.ToLower(format), Rows: rows, Checksum: hex.EncodeToString(h.Sum(nil))}
}
func (t TemplateVersion) Active() bool { return t.State == Published }
func (p Plan) CanConfirm(t TemplateVersion) error {
	if p.State != Previewed {
		return ErrInvalidState
	}
	if !t.Active() || t.ID != p.TemplateID {
		return ErrTemplateInactive
	}
	if err := p.TemplateBinding.Validate(t); err != nil {
		return err
	}
	for _, r := range p.Preview.Risks {
		if r.Blocking {
			return ErrBlockingRisk
		}
	}
	return nil
}
func AnalyzeFields(row DataRow, rules []MappingRule) ([]string, []string) {
	mapped := map[string]bool{}
	for _, r := range rules {
		mapped[r.Source] = true
	}
	known, unknown := []string{}, []string{}
	for _, f := range row.Fields {
		if mapped[f.Name] {
			known = append(known, f.Name)
		} else {
			unknown = append(unknown, f.Name)
		}
	}
	sort.Strings(known)
	sort.Strings(unknown)
	return known, unknown
}
func BuildRisks(rows []DataRow, rules []MappingRule) []Risk {
	seen := map[string]bool{}
	out := []Risk{}
	for _, row := range rows {
		_, unknown := AnalyzeFields(row, rules)
		for _, name := range unknown {
			if !seen[name] {
				seen[name] = true
				out = append(out, Risk{Code: "UNKNOWN_FIELD", Field: name, Message: "字段未映射且未选择保留策略", Blocking: true})
			}
		}
	}
	return out
}
func Fingerprint(project, source string, target map[string]any) string {
	keys := make([]string, 0, len(target))
	for k := range target {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	h.Write([]byte(project))
	h.Write([]byte(source))
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte(fmt.Sprint(target[k])))
	}
	return hex.EncodeToString(h.Sum(nil))
}
