package genuikit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

type IssueCode string

const (
	IssueInvalidArgument IssueCode = "invalid_argument"
	IssueInvalidPath     IssueCode = "invalid_path"
	IssueMissingField    IssueCode = "missing_field"
	IssueNullValue       IssueCode = "null_value"
	IssueInvalidNumber   IssueCode = "invalid_number"
	IssueNonFiniteNumber IssueCode = "non_finite_number"
	IssueNumericOverflow IssueCode = "numeric_overflow"
	IssueInvalidDate     IssueCode = "invalid_date"
	IssueAmbiguousDate   IssueCode = "ambiguous_date"
	IssueDatePrecision   IssueCode = "date_precision"
	IssueDateOutOfRange  IssueCode = "date_out_of_range"
	IssueDSTGap          IssueCode = "dst_gap"
	IssueKeyConflict     IssueCode = "key_conflict"
	IssueInvalidGroupKey IssueCode = "invalid_group_key"
	IssueTypeMismatch    IssueCode = "type_mismatch"
	IssueLimitExceeded   IssueCode = "limit_exceeded"
)

const maxDiagnosticSamples = 3

type Diagnostic struct {
	Code    IssueCode
	Op      string
	Field   string
	Row     int
	Detail  string
	Samples []string
	Count   int
}

func (d Diagnostic) Error() string {
	var parts []string
	if d.Op != "" {
		parts = append(parts, d.Op+":")
	}
	if d.Field != "" {
		parts = append(parts, fmt.Sprintf("field %q", d.Field))
	}
	if d.Detail != "" {
		parts = append(parts, d.Detail)
	} else {
		parts = append(parts, string(d.Code))
	}
	summary := strings.Join(parts, " ")
	if d.Count > 1 {
		summary += fmt.Sprintf(" (%d rows", d.Count)
		if len(d.Samples) > 0 {
			summary += ": " + strings.Join(d.Samples, ", ")
			if d.Count > len(d.Samples) {
				summary += fmt.Sprintf(", ... +%d more", d.Count-len(d.Samples))
			}
		}
		summary += ")"
		return summary
	}
	if len(d.Samples) > 0 {
		return summary + " (" + strings.Join(d.Samples, ", ") + ")"
	}
	if d.Row >= 0 {
		return fmt.Sprintf("%s (row %d)", summary, d.Row)
	}
	return summary
}

type DiagnosticError struct {
	Op     string
	Issues []Diagnostic
}

func (e *DiagnosticError) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return ""
	}
	parts := make([]string, len(e.Issues))
	for i, issue := range e.Issues {
		if issue.Op == e.Op {
			issue.Op = ""
		}
		parts[i] = issue.Error()
	}
	if e.Op != "" {
		return e.Op + ": " + strings.Join(parts, "; ")
	}
	return strings.Join(parts, "; ")
}

func (e *DiagnosticError) Unwrap() []error {
	if e == nil {
		return nil
	}
	out := make([]error, len(e.Issues))
	for i := range e.Issues {
		out[i] = e.Issues[i]
	}
	return out
}

func (e *DiagnosticError) HasCode(code IssueCode) bool {
	if e == nil {
		return false
	}
	for _, issue := range e.Issues {
		if issue.Code == code {
			return true
		}
	}
	return false
}

func HasIssueCode(err error, code IssueCode) bool {
	if err == nil {
		return false
	}
	var single Diagnostic
	if errors.As(err, &single) && single.Code == code {
		return true
	}
	var multi *DiagnosticError
	if errors.As(err, &multi) && multi.HasCode(code) {
		return true
	}
	return false
}

type diagnosticKey struct {
	code   IssueCode
	field  string
	detail string
}

type diagnosticCollector struct {
	op     string
	issues []Diagnostic
	index  map[diagnosticKey]int
}

func newDiagnosticCollector(op string) *diagnosticCollector {
	return &diagnosticCollector{
		op:    op,
		index: map[diagnosticKey]int{},
	}
}

func (c *diagnosticCollector) add(code IssueCode, field, detail string, row int, sample string) {
	key := diagnosticKey{code: code, field: field, detail: detail}
	if at, ok := c.index[key]; ok {
		entry := &c.issues[at]
		entry.Count++
		if len(entry.Samples) < maxDiagnosticSamples {
			entry.Samples = append(entry.Samples, formatSample(row, sample))
		}
		return
	}
	entry := Diagnostic{
		Code:   code,
		Op:     c.op,
		Field:  field,
		Row:    row,
		Detail: detail,
		Count:  1,
	}
	if formatted := formatSample(row, sample); formatted != "" {
		entry.Samples = []string{formatted}
	}
	c.index[key] = len(c.issues)
	c.issues = append(c.issues, entry)
}

func (c *diagnosticCollector) mergeDiagnostic(issue Diagnostic, fallbackField string, fallbackRow int) {
	targetField := issue.Field
	if targetField == "" {
		targetField = fallbackField
	}
	targetRow := issue.Row
	if targetRow < 0 {
		targetRow = fallbackRow
	}
	if len(issue.Samples) == 0 {
		c.add(issue.Code, targetField, issue.Detail, targetRow, "")
		return
	}
	key := diagnosticKey{code: issue.Code, field: targetField, detail: issue.Detail}
	count := max(1, issue.Count)
	if at, ok := c.index[key]; ok {
		entry := &c.issues[at]
		entry.Count += count
		for _, sample := range issue.Samples {
			if len(entry.Samples) >= maxDiagnosticSamples {
				break
			}
			entry.Samples = append(entry.Samples, sample)
		}
		return
	}
	samples := make([]string, 0, min(len(issue.Samples), maxDiagnosticSamples))
	for _, sample := range issue.Samples {
		if len(samples) >= maxDiagnosticSamples {
			break
		}
		if issue.Row < 0 && fallbackRow >= 0 && !strings.HasPrefix(sample, "row ") {
			samples = append(samples, formatSample(fallbackRow, sample))
		} else {
			samples = append(samples, sample)
		}
	}
	entry := Diagnostic{
		Code:    issue.Code,
		Op:      c.op,
		Field:   targetField,
		Row:     targetRow,
		Detail:  issue.Detail,
		Samples: samples,
		Count:   count,
	}
	c.index[key] = len(c.issues)
	c.issues = append(c.issues, entry)
}

func (c *diagnosticCollector) addError(field string, row int, err error) {
	if err == nil {
		return
	}
	var multi *DiagnosticError
	if errors.As(err, &multi) {
		for _, issue := range multi.Issues {
			c.mergeDiagnostic(issue, field, row)
		}
		return
	}
	var single Diagnostic
	if errors.As(err, &single) {
		c.mergeDiagnostic(single, field, row)
		return
	}
	c.add(IssueInvalidArgument, field, err.Error(), row, "")
}

func (c *diagnosticCollector) err() error {
	if len(c.issues) == 0 {
		return nil
	}
	return &DiagnosticError{
		Op:     c.op,
		Issues: c.issues,
	}
}

func formatSample(row int, sample string) string {
	switch {
	case row >= 0 && sample != "":
		return fmt.Sprintf("row %d: %s", row, sample)
	case row >= 0:
		return fmt.Sprintf("row %d", row)
	default:
		return sample
	}
}

func diagnosticValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return fmt.Sprintf("%q", v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return numeral(v)
	case []any:
		return fmt.Sprintf("array(len=%d)", len(v))
	case *openuilang.Object:
		return "object"
	default:
		return fmt.Sprintf("%T", value)
	}
}

func singleDiagnostic(op string, code IssueCode, field, detail string, sample string) error {
	c := newDiagnosticCollector(op)
	c.add(code, field, detail, -1, sample)
	return c.err()
}
