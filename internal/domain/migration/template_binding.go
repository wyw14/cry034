package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
)

// TemplateBinding captures the exact published schema approved by a preview.
type TemplateBinding struct {
	TemplateID   string
	ProjectID    string
	Number       int
	Revision     int64
	SchemaSHA256 string
	Published    bool
}

func BindTemplate(template TemplateVersion) TemplateBinding {
	return TemplateBinding{
		TemplateID:   template.ID,
		ProjectID:    template.ProjectID,
		Number:       template.Number,
		Revision:     template.Version,
		SchemaSHA256: TemplateSchemaFingerprint(template),
		Published:    template.Active(),
	}
}

func (binding TemplateBinding) Validate(current TemplateVersion) error {
	if binding.TemplateID == "" || binding.SchemaSHA256 == "" {
		return ErrTemplateChanged
	}
	if current.ID != binding.TemplateID || current.ProjectID != binding.ProjectID {
		return ErrTemplateChanged
	}
	if current.Number != binding.Number || current.Version != binding.Revision {
		return ErrTemplateChanged
	}
	if current.Active() != binding.Published {
		return ErrTemplateChanged
	}
	if TemplateSchemaFingerprint(current) != binding.SchemaSHA256 {
		return ErrTemplateChanged
	}
	return nil
}

func TemplateSchemaFingerprint(template TemplateVersion) string {
	hash := sha256.New()
	writePart := func(value string) {
		hash.Write([]byte(strconv.Itoa(len(value))))
		hash.Write([]byte{':'})
		hash.Write([]byte(value))
		hash.Write([]byte{'|'})
	}

	fields := append([]FieldDefinition(nil), template.Fields...)
	sort.Slice(fields, func(i, j int) bool {
		if fields[i].Name == fields[j].Name {
			return fields[i].Type < fields[j].Type
		}
		return fields[i].Name < fields[j].Name
	})
	for _, field := range fields {
		writePart(field.Name)
		writePart(field.Type)
		writePart(field.Unit)
		writePart(strconv.FormatBool(field.Required))

		keys := make([]string, 0, len(field.Enum))
		for key := range field.Enum {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			writePart(key)
			writePart(field.Enum[key])
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}
