package migration

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	domain "github.com/wyw14/cry034/internal/domain/migration"
)

var ErrInvalidMapping = errors.New("invalid mapping rule")

type mappingError struct {
	Source string
	Target string
	Reason string
}

func (e *mappingError) Error() string {
	return fmt.Sprintf("mapping %q to %q: %s", e.Source, e.Target, e.Reason)
}

func (e *mappingError) Unwrap() error { return ErrInvalidMapping }

type compiledRule struct {
	source       string
	target       string
	mode         string
	defaultValue string
	fromUnit     string
	toUnit       string
	enum         map[string]string
}

type rowTransformer struct {
	rules []compiledRule
}

func newRowTransformer(rules []domain.MappingRule) (*rowTransformer, error) {
	compiled := make([]compiledRule, 0, len(rules))
	targets := make(map[string]string, len(rules))
	for _, rule := range rules {
		source := strings.TrimSpace(rule.Source)
		mode := strings.ToLower(strings.TrimSpace(rule.Mode))
		if mode == "" {
			mode = "direct"
		}
		if source == "" {
			return nil, &mappingError{Target: rule.Target, Reason: "source field is required"}
		}
		if mode == "discard" {
			compiled = append(compiled, compiledRule{source: source, mode: mode})
			continue
		}
		target := strings.TrimSpace(rule.Target)
		if mode == "retain_as_metadata" {
			target = "metadata." + source
		}
		if target == "" {
			return nil, &mappingError{Source: source, Reason: "target field is required"}
		}
		if previous, exists := targets[target]; exists {
			return nil, &mappingError{Source: source, Target: target, Reason: "target already receives source " + previous}
		}
		targets[target] = source
		item := compiledRule{
			source: source, target: target, mode: mode, defaultValue: rule.DefaultValue,
			fromUnit: strings.ToLower(strings.TrimSpace(rule.FromUnit)),
			toUnit:   strings.ToLower(strings.TrimSpace(rule.ToUnit)),
		}
		switch mode {
		case "direct", "retain_as_metadata":
		case "enum":
			if len(rule.Enum) == 0 {
				return nil, &mappingError{Source: source, Target: target, Reason: "enum table is empty"}
			}
			item.enum = make(map[string]string, len(rule.Enum))
			for key, value := range rule.Enum {
				item.enum[key] = value
			}
		case "unit":
			if !supportedUnitPair(item.fromUnit, item.toUnit) {
				return nil, &mappingError{Source: source, Target: target, Reason: "unsupported unit conversion"}
			}
		default:
			return nil, &mappingError{Source: source, Target: target, Reason: "unsupported mode " + mode}
		}
		compiled = append(compiled, item)
	}
	return &rowTransformer{rules: compiled}, nil
}

func (t *rowTransformer) Apply(row domain.DataRow) (map[string]any, error) {
	sourceValues := make(map[string]any, len(row.Fields))
	for _, field := range row.Fields {
		if _, exists := sourceValues[field.Name]; exists {
			return nil, &mappingError{Source: field.Name, Reason: "source row contains the field more than once"}
		}
		sourceValues[field.Name] = field.Value
	}
	target := make(map[string]any, len(t.rules))
	for _, rule := range t.rules {
		if rule.mode == "discard" {
			continue
		}
		value, exists := sourceValues[rule.source]
		if !exists {
			value = rule.defaultValue
		}
		converted, err := rule.convert(value)
		if err != nil {
			return nil, err
		}
		target[rule.target] = converted
	}
	return target, nil
}

func (r compiledRule) convert(value any) (any, error) {
	switch r.mode {
	case "direct", "retain_as_metadata":
		return value, nil
	case "enum":
		key := fmt.Sprint(value)
		converted, ok := r.enum[key]
		if !ok {
			return nil, &mappingError{Source: r.source, Target: r.target, Reason: "enum value has no mapping"}
		}
		return converted, nil
	case "unit":
		number, err := numericValue(value)
		if err != nil {
			return nil, &mappingError{Source: r.source, Target: r.target, Reason: err.Error()}
		}
		return convertUnit(number, r.fromUnit, r.toUnit), nil
	default:
		return nil, &mappingError{Source: r.source, Target: r.target, Reason: "unsupported mode"}
	}
}

func numericValue(value any) (float64, error) {
	switch number := value.(type) {
	case float64:
		return number, nil
	case float32:
		return float64(number), nil
	case int:
		return float64(number), nil
	case int64:
		return float64(number), nil
	case json.Number:
		return number.Float64()
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
		if err != nil {
			return 0, errors.New("unit conversion requires a numeric value")
		}
		return parsed, nil
	default:
		return 0, errors.New("unit conversion requires a numeric value")
	}
}

func supportedUnitPair(from, to string) bool {
	if from == "" || to == "" {
		return false
	}
	if from == to {
		return true
	}
	pair := from + ":" + to
	switch pair {
	case "f:c", "c:f", "c:k", "k:c", "m:cm", "cm:m", "kg:g", "g:kg":
		return true
	default:
		return false
	}
}

func convertUnit(value float64, from, to string) float64 {
	var converted float64
	switch from + ":" + to {
	case "f:c":
		converted = (value - 32) * 5 / 9
	case "c:f":
		converted = value*9/5 + 32
	case "c:k":
		converted = value + 273.15
	case "k:c":
		converted = value - 273.15
	case "m:cm", "kg:g":
		converted = value * 100
	case "cm:m", "g:kg":
		converted = value / 100
	default:
		converted = value
	}
	if math.Abs(converted-math.Round(converted)) < 1e-9 {
		return math.Round(converted)
	}
	return converted
}
