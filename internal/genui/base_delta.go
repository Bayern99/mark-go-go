package genui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func hasStatementPrefix(batches, prefix [][]string) bool {
	if len(batches) <= len(prefix) {
		return false
	}
	for i := range prefix {
		if !slices.Equal(batches[i], prefix[i]) {
			return false
		}
	}
	return true
}

func hasBaseStatementPrefix(base *BaseView, batches [][]string) bool {
	return base != nil && base.statements && len(base.statementBatches) > 0 && hasStatementPrefix(batches, base.statementBatches)
}

type statementBaseDelta struct {
	base    *BaseView
	library *openuilang.Library
	touched map[string]bool

	text      string
	textReady bool

	program      *openuilang.Program
	programReady bool

	session      *openuilang.Session
	sessionReady bool

	rendered     bool
	root         *openuilang.Element
	problems     []openuilang.Error
	callFailures []openuilang.CallFailure
}

func newStatementBaseDelta(base *BaseView, batches [][]string, library *openuilang.Library) *statementBaseDelta {
	if base == nil || !base.statements || len(base.statementBatches) == 0 || library == nil {
		return nil
	}
	if batches != nil && !hasBaseStatementPrefix(base, batches) {
		return nil
	}
	touched := map[string]bool{}
	if batches != nil {
		for _, batch := range batches[len(base.statementBatches):] {
			for _, stmt := range batch {
				for _, name := range openuilang.Names(stmt) {
					touched[name] = true
				}
			}
		}
	} else {
		for id := range base.replace {
			touched[id] = true
		}
	}
	return &statementBaseDelta{base: base, library: library, touched: touched}
}

func (d *statementBaseDelta) statementText() string {
	if !d.textReady {
		text := ""
		for _, batch := range d.base.statementBatches {
			text = openuilang.Overlay(text, strings.Join(batch, "\n"))
		}
		d.text = text
		d.textReady = true
	}
	return d.text
}

func (d *statementBaseDelta) baseProgram() *openuilang.Program {
	if !d.programReady {
		d.program = d.library.Parse(d.statementText())
		d.programReady = true
	}
	return d.program
}

func (d *statementBaseDelta) baseSession() *openuilang.Session {
	if !d.sessionReady {
		session := openuilang.NewSession()
		session.Load(d.baseProgram())
		d.session = session
		d.sessionReady = true
	}
	return d.session
}

func (d *statementBaseDelta) ensureRendered() {
	if d.rendered {
		return
	}
	d.root, d.problems, d.callFailures = d.baseSession().RenderWithDiagnostics()
	d.rendered = true
}

func (d *statementBaseDelta) baseRoot() *openuilang.Element {
	d.ensureRendered()
	return d.root
}

func (d *statementBaseDelta) runtimeProblems() []openuilang.Error {
	d.ensureRendered()
	return d.problems
}

func (d *statementBaseDelta) renderCallFailures() []openuilang.CallFailure {
	d.ensureRendered()
	return d.callFailures
}

func quoteExtraStatement(stmt string) string {
	return strconv.Quote(clipCalcLabel(stmt, maxExtraStateIDRunes))
}

func summarizeExtraIssues(message string, total, limit int, label func(sliceIndex int) string) string {
	totalExtra := total - 1
	count := min(totalExtra, limit)
	extra := make([]string, count)
	for i := 0; i < count; i++ {
		extra[i] = label(i + 1)
	}
	suffix := strings.Join(extra, ", ")
	if totalExtra > limit {
		suffix += ", …"
	}
	return fmt.Sprintf("%s (+%d more: %s)", message, totalExtra, suffix)
}
