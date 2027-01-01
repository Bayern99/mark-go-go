package genui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

const (
	DefaultGenerationTimeout = 5 * time.Minute

	statementPreviewInterval = 25 * time.Millisecond
	maxObserveErrorRunes     = 200
	maxObserveQuotedBytes    = 24
)

type Orchestrator struct {
	Runner       Runner
	Req          GenerateRequest
	ViewPath     string
	Model        string
	ThoughtLevel string
	Now          func() time.Time
	Timeout      time.Duration
	Validate     func(context.Context, []byte) error
	BeforeWrite  func([]byte) error

	Prompt func(context.Context, GenerateRequest, string) (string, func([]byte) ([]byte, error), error)

	OnDir    func(dir string)
	Artifact func(name, path, content string)
	Observe  func(event string, payload any)

	PreviewInterval   time.Duration
	MaxRepairAttempts int
}

func (o *Orchestrator) Run(parentCtx context.Context, progress func(GenerateProgress) error) error {
	if progress == nil {
		progress = func(GenerateProgress) error { return nil }
	}
	if o.Runner == nil {
		return AgentError("No agent backend is configured.")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultGenerationTimeout
	}
	var base *BaseView
	switch o.Req.Mode {
	case "full":
	case "update":
		b, err := ReadBaseView(o.ViewPath, o.Req.ReplaceIDs)
		if err != nil {
			return err
		}
		base = b
		base.reason = o.Req.Reason
	default:
		return AgentErrorf("Unknown generation mode %q: only \"full\" and \"update\" are supported.", o.Req.Mode)
	}

	ctx, stop := context.WithTimeoutCause(parentCtx, o.Timeout, ErrTimedOut)
	defer stop()
	send := &progressSender{send: progress, artifact: o.artifact, observe: o.observe}
	interrupted := func() error {
		if parentCtx.Err() == nil && !send.isCancelled() && errors.Is(context.Cause(ctx), ErrTimedOut) {
			return TimedOut(o.Timeout)
		}
		return NewFailure(FailCancelled, "Generation was cancelled.", "")
	}

	dir, err := os.MkdirTemp("", "markgogo-genui-")
	if err != nil {
		return AgentErrorf("Could not make the agent's folder: %v.", err)
	}
	defer os.RemoveAll(dir)
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return AgentErrorf("Could not make the agent's folder: %v.", err)
	}
	if o.OnDir != nil {
		o.OnDir(dir)
	}
	if err := os.WriteFile(filepath.Join(dir, "source.md"), []byte(o.Req.Text), 0o644); err != nil {
		return AgentErrorf("Could not write the agent's source file: %v.", err)
	}
	o.artifact("source.md", filepath.Join(dir, "source.md"), o.Req.Text)
	if base != nil {
		if err := os.WriteFile(filepath.Join(dir, "view.json"), base.Raw(), 0o644); err != nil {
			return AgentErrorf("Could not write the agent's copy of the view: %v.", err)
		}
	}

	if err := send.step(PhaseStarting, "Starting the agent"); err != nil {
		return interrupted()
	}
	var promptText string
	var assembleOutput func([]byte) ([]byte, error)
	if o.Prompt != nil {
		var err error
		if promptText, assembleOutput, err = o.Prompt(ctx, o.Req, dir); err != nil {
			if ctx.Err() != nil {
				return interrupted()
			}
			return AgentErrorf("Could not prepare the controlled reading view: %v.", err)
		}
	}
	if promptText == "" {
		promptText = GenerationPrompt(o.Req, base, dir)
	}
	if assembleOutput == nil {
		assembleOutput = func(data []byte) ([]byte, error) { return data, nil }
	}

	stopPreview := o.startPreview(ctx, dir, base, send)
	result, err := o.Runner.ExecuteTurn(ctx, Turn{
		Dir:          dir,
		Prompt:       promptText,
		Model:        o.Model,
		ThoughtLevel: o.ThoughtLevel,
		Progress:     send.report,
	})
	stopPreview()
	if err != nil {
		if ctx.Err() != nil {
			return interrupted()
		}
		return err
	}
	if err := send.step(PhaseChecking, PhaseChecking.CanonicalText()); err != nil {
		return interrupted()
	}
	bestRun := &orchestratorRun{
		orchestrator:   o,
		base:           base,
		reply:          result.Reply,
		model:          result.Model,
		assembleOutput: assembleOutput,
		validate:       o.Validate,
	}
	best := bestRun.evaluate(ctx, dir)
	if errors.Is(best.err, ErrCancelled) || ctx.Err() != nil {
		return interrupted()
	}

	statements := base.Statements() || (base == nil && o.Req.Language == StatementLanguage)
	work := best
	enteredRepair := false
	timedOutFallback := false
	repairTimedOut := func() bool {
		return best.valid && !send.isCancelled() && parentCtx.Err() == nil && errors.Is(context.Cause(ctx), ErrTimedOut)
	}
	if o.MaxRepairAttempts > 0 && statements && len(best.rawOut) > 0 && (!best.valid || len(BlockingDegraded(best.report.Degraded)) > 0) {
		enteredRepair = true
		for attempt := 1; attempt <= o.MaxRepairAttempts; attempt++ {
			if ctx.Err() != nil {
				if repairTimedOut() {
					timedOutFallback = true
					break
				}
				return interrupted()
			}
			feedback := FormatRepairFeedback(work.err, work.report)
			if feedback == "" {
				break
			}
			reason := "degraded"
			if !work.valid {
				reason = "invalid"
			}
			o.observe("repair.attempt", map[string]any{
				"attempt":               attempt,
				"reason":                reason,
				"canonicalized":         work.canonicalized,
				"degradedCount":         len(work.report.Degraded),
				"blockingDegradedCount": len(BlockingDegraded(work.report.Degraded)),
				"evalElapsedUs":         work.evalElapsedUS,
				"execVerifyUs":          work.report.ExecVerifyStats.ElapsedUS,
			})
			repairedRun, repaired, execErr := o.runRepairAttempt(ctx, base, promptText, work.rawOut, feedback, assembleOutput, send)
			if ctx.Err() != nil || errors.Is(execErr, ErrCancelled) || errors.Is(repaired.err, ErrCancelled) {
				if repairTimedOut() {
					o.observe("repair.result", map[string]any{
						"attempt":               attempt,
						"ok":                    false,
						"adopted":               false,
						"timedOut":              true,
						"canonicalized":         best.canonicalized,
						"degradedCount":         len(best.report.Degraded),
						"blockingDegradedCount": len(BlockingDegraded(best.report.Degraded)),
						"evalElapsedUs":         best.evalElapsedUS,
						"execVerifyUs":          best.report.ExecVerifyStats.ElapsedUS,
					})
					timedOutFallback = true
					break
				}
				return interrupted()
			}
			if execErr != nil {
				o.observe("repair.result", map[string]any{
					"attempt":               attempt,
					"ok":                    false,
					"adopted":               false,
					"canonicalized":         false,
					"degradedCount":         len(best.report.Degraded),
					"blockingDegradedCount": len(BlockingDegraded(best.report.Degraded)),
					"evalElapsedUs":         int64(0),
					"execVerifyUs":          int64(0),
				})
				if best.valid {
					break
				}
				continue
			}
			adopted := shouldAdoptRepair(best, repaired)
			o.observe("repair.result", map[string]any{
				"attempt":               attempt,
				"ok":                    repaired.valid,
				"adopted":               adopted,
				"canonicalized":         repaired.canonicalized,
				"degradedCount":         len(repaired.report.Degraded),
				"blockingDegradedCount": len(BlockingDegraded(repaired.report.Degraded)),
				"evalElapsedUs":         repaired.evalElapsedUS,
				"execVerifyUs":          repaired.report.ExecVerifyStats.ElapsedUS,
			})
			if adopted {
				best = repaired
				bestRun = repairedRun
				work = repaired
				if best.valid && len(BlockingDegraded(best.report.Degraded)) == 0 {
					break
				}
			} else if !best.valid && !repaired.valid && len(repaired.rawOut) > 0 {
				work = repaired
			}
		}
	}

	if !best.valid {
		if errors.Is(work.err, ErrCancelled) || ctx.Err() != nil {
			return interrupted()
		}
		return work.err
	}
	commitCtx := ctx
	if timedOutFallback || (enteredRepair && repairTimedOut()) {
		commitCtx = parentCtx
	}
	err = bestRun.commitView(commitCtx, best.content)
	if errors.Is(err, ErrCancelled) || commitCtx.Err() != nil {
		return interrupted()
	}
	return err
}

func (o *Orchestrator) runRepairAttempt(ctx context.Context, base *BaseView, originalPrompt string, draft []byte, feedback string, assembleOutput func([]byte) ([]byte, error), send *progressSender) (*orchestratorRun, evaluatedCandidate, error) {
	repairDir, err := os.MkdirTemp("", "markgogo-genui-repair-")
	if err != nil {
		return nil, evaluatedCandidate{}, AgentErrorf("Could not make the agent's repair folder: %v.", err)
	}
	defer os.RemoveAll(repairDir)
	if repairDir, err = filepath.EvalSymlinks(repairDir); err != nil {
		return nil, evaluatedCandidate{}, AgentErrorf("Could not make the agent's repair folder: %v.", err)
	}
	if err := os.WriteFile(filepath.Join(repairDir, "source.md"), []byte(o.Req.Text), 0o644); err != nil {
		return nil, evaluatedCandidate{}, AgentErrorf("Could not write the agent's source file: %v.", err)
	}
	if base != nil {
		if err := os.WriteFile(filepath.Join(repairDir, "view.json"), base.Raw(), 0o644); err != nil {
			return nil, evaluatedCandidate{}, AgentErrorf("Could not write the agent's copy of the view: %v.", err)
		}
	}
	repairPrompt := RepairPrompt(originalPrompt, draft, feedback, filepath.Join(repairDir, "out.json"))
	res, err := o.Runner.ExecuteTurn(ctx, Turn{
		Dir:          repairDir,
		Prompt:       repairPrompt,
		Model:        o.Model,
		ThoughtLevel: o.ThoughtLevel,
		Progress:     send.report,
	})
	if err != nil {
		return nil, evaluatedCandidate{}, err
	}
	if err := send.step(PhaseChecking, PhaseChecking.CanonicalText()); err != nil {
		return nil, evaluatedCandidate{}, ErrCancelled
	}
	run := &orchestratorRun{
		orchestrator:   o,
		base:           base,
		reply:          res.Reply,
		model:          res.Model,
		assembleOutput: assembleOutput,
		validate:       o.Validate,
	}
	cand := run.evaluate(ctx, repairDir)
	return run, cand, nil
}

func (o *Orchestrator) artifact(name, path, content string) {
	if o.Artifact != nil {
		o.Artifact(name, path, content)
	}
}

func (o *Orchestrator) observe(event string, payload any) {
	if o.Observe != nil {
		o.Observe(event, payload)
	}
}

func (o *Orchestrator) startPreview(ctx context.Context, dir string, base *BaseView, send *progressSender) func() {
	if base != nil || o.Req.Language != StatementLanguage {
		return func() {}
	}
	interval := o.PreviewInterval
	if interval <= 0 {
		interval = statementPreviewInterval
	}
	stop, done := make(chan struct{}), make(chan struct{})
	var data []byte
	sawFile := false
	poll := func() bool {
		path := filepath.Join(dir, "out.json")
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > MaxViewBytes {
			return true
		}
		chunk, err := os.ReadFile(path)
		if err != nil || bytes.Equal(chunk, data) {
			return true
		}
		if !sawFile && len(bytes.TrimSpace(chunk)) > 0 {
			sawFile = true
			o.observe("preview.file", map[string]any{"bytes": len(chunk)})
		}
		data = append(data[:0], chunk...)
		return send.preview(chunk) == nil
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if !poll() {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-done
			poll()
		})
	}
}

type orchestratorRun struct {
	orchestrator   *Orchestrator
	base           *BaseView
	reply          string
	model          string
	assembleOutput func([]byte) ([]byte, error)
	validate       func(context.Context, []byte) error
}

type evaluatedCandidate struct {
	rawOut        []byte
	content       []byte
	report        CandidateReport
	err           error
	valid         bool
	canonicalized bool
	evalElapsedUS int64
}

func shouldAdoptRepair(best, cand evaluatedCandidate) bool {
	if !best.valid {
		if !cand.valid {
			return false
		}
		if best.report.InteractiveCount >= 3 && cand.report.InteractiveCount == 0 {
			return false
		}
		return true
	}
	if !cand.valid {
		return false
	}
	bestBlocking := len(BlockingDegraded(best.report.Degraded))
	candBlocking := len(BlockingDegraded(cand.report.Degraded))
	if candBlocking > bestBlocking {
		return false
	}
	if candBlocking == bestBlocking && len(cand.report.Degraded) >= len(best.report.Degraded) {
		return false
	}
	if cand.report.FormCount < best.report.FormCount {
		return false
	}
	if cand.report.NoActionButtonCount > best.report.NoActionButtonCount {
		return false
	}
	if best.report.InteractiveCount > 0 {
		if cand.report.InteractiveCount == 0 {
			return false
		}
		maxDrop := max(1, best.report.InteractiveCount/3)
		if cand.report.InteractiveCount < best.report.InteractiveCount-maxDrop {
			return false
		}
	}
	return true
}

func isSafeObservedToken(s string) bool {
	if len(s) > maxObserveQuotedBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7f {
			return false
		}
	}
	return true
}

func sanitizeObservationError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	var ge *GenError
	if errors.As(err, &ge) && strings.TrimSpace(ge.Message) != "" {
		msg = ge.Message
	}
	var b strings.Builder
	b.Grow(min(len(msg), maxObserveErrorRunes+32))
	for i := 0; i < len(msg); {
		c := msg[i]
		if c == '"' || c == '\'' {
			quote := c
			j := i + 1
			closed := false
			for j < len(msg) {
				if msg[j] == '\\' && j+1 < len(msg) {
					j += 2
					continue
				}
				if msg[j] == quote {
					closed = true
					break
				}
				j++
			}
			if closed {
				inner := msg[i+1 : j]
				if isSafeObservedToken(inner) {
					b.WriteString(msg[i : j+1])
				} else {
					b.WriteByte(quote)
					b.WriteString("<redacted>")
					b.WriteByte(quote)
				}
				i = j + 1
				continue
			}
			b.WriteByte(quote)
			b.WriteString("<redacted>")
			b.WriteByte(quote)
			break
		}
		if c == '\n' || c == '\r' || c == '\t' {
			b.WriteByte(' ')
		} else {
			b.WriteByte(c)
		}
		i++
	}
	cleaned := strings.Join(strings.Fields(strings.ToValidUTF8(b.String(), "\uFFFD")), " ")
	return CutRunes(cleaned, maxObserveErrorRunes)
}

func (r *orchestratorRun) evaluate(ctx context.Context, dir string) (out evaluatedCandidate) {
	evalStart := time.Now()
	defer func() {
		out.evalElapsedUS = time.Since(evalStart).Microseconds()
	}()
	outPath := filepath.Join(dir, "out.json")
	fi, err := os.Lstat(outPath)
	if errors.Is(err, fs.ErrNotExist) {
		if reply := strings.TrimSpace(r.reply); reply != "" {
			finished := NewFailure(FailAgentMessage, "The agent finished without writing a view.", HintAgentMessage)
			finished.Detail = CutRunes(reply, MaxDetailRunes)
			return evaluatedCandidate{err: finished}
		}
		return evaluatedCandidate{err: r.outputError("The agent did not write out.json.")}
	}
	if err != nil {
		return evaluatedCandidate{err: r.outputError("The agent's out.json could not be read.")}
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return evaluatedCandidate{err: r.outputError("The agent's out.json is a symbolic link, not a file.")}
	}
	if !fi.Mode().IsRegular() {
		return evaluatedCandidate{err: r.outputError("The agent's out.json is not a regular file.")}
	}
	if fi.Size() > MaxViewBytes {
		return evaluatedCandidate{err: r.outputError(fmt.Sprintf("The agent's out.json is %d bytes, more than the %d bytes a view may have.", fi.Size(), MaxViewBytes))}
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return evaluatedCandidate{err: r.outputError("The agent's out.json could not be read.")}
	}
	rawOut := append([]byte(nil), data...)
	r.orchestrator.artifact("out.json", outPath, string(data))
	if r.assembleOutput != nil {
		data, err = r.assembleOutput(data)
		if err != nil {
			return evaluatedCandidate{rawOut: rawOut, err: r.outputError(fmt.Sprintf("The content slots could not be assembled: %v.", err))}
		}
		r.orchestrator.artifact("assembled.json", "", string(data))
	}

	canonicalized := false
	if canonicalData, changes, changed := CanonicalizeA2UICandidateWithBase(data, r.base); changed {
		data = canonicalData
		rawOut = append([]byte(nil), data...)
		canonicalized = true
		_ = os.WriteFile(outPath, data, 0o644)
		r.orchestrator.observe("canonicalize.applied", map[string]any{
			"changeCount": len(changes),
			"kinds":       canonicalChangeKinds(changes),
		})
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil {
		return evaluatedCandidate{rawOut: rawOut, canonicalized: canonicalized, err: r.outputError("The agent's out.json is not valid JSON.")}
	}
	a2ui, ok := top["a2ui"]
	if !ok {
		return evaluatedCandidate{rawOut: rawOut, canonicalized: canonicalized, err: r.outputError(`The agent's out.json has no "a2ui".`)}
	}
	var components []json.RawMessage
	if err := json.Unmarshal(a2ui, &components); err != nil || len(components) == 0 {
		return evaluatedCandidate{rawOut: rawOut, canonicalized: canonicalized, err: r.outputError(`The agent's out.json does not have a non-empty "a2ui" array.`)}
	}
	sources, err := ParseSources(top["sources"])
	if err != nil {
		return evaluatedCandidate{rawOut: rawOut, canonicalized: canonicalized, err: r.outputError(err.Error())}
	}
	if fixedData, fixedA2UI, localChanges, fixed := r.repairDelimitersBeforeModelRepair(ctx, data, sources); fixed {
		data = fixedData
		rawOut = append([]byte(nil), data...)
		a2ui = fixedA2UI
		canonicalized = true
		_ = os.WriteFile(outPath, data, 0o644)
		r.orchestrator.observe("canonicalize.applied", map[string]any{
			"changeCount": len(localChanges),
			"kinds":       canonicalChangeKinds(localChanges),
		})
	}
	if r.base != nil {
		merged, messages, err := r.base.Merge(a2ui, sources)
		if err != nil {
			return evaluatedCandidate{rawOut: rawOut, canonicalized: canonicalized, err: r.outputError(err.Error())}
		}
		sources, a2ui = merged, messages
	}
	content, report, valErr := r.assembleAndValidate(ctx, sources, a2ui)
	if valErr != nil {
		return evaluatedCandidate{rawOut: rawOut, content: content, report: report, canonicalized: canonicalized, err: valErr}
	}
	return evaluatedCandidate{rawOut: rawOut, content: content, report: report, canonicalized: canonicalized, valid: true}
}

func (r *orchestratorRun) viewModel() string {
	if r.base != nil {
		return r.base.Model()
	}
	return r.model
}

func (r *orchestratorRun) assembleAndValidate(ctx context.Context, sources map[string]AgentSource, a2ui json.RawMessage) ([]byte, CandidateReport, error) {
	return r.assembleAndValidateWithTelemetry(ctx, sources, a2ui, true)
}

func (r *orchestratorRun) assembleAndValidateWithTelemetry(ctx context.Context, sources map[string]AgentSource, a2ui json.RawMessage, emit bool) ([]byte, CandidateReport, error) {
	kept := r.base.KeptHashes(a2ui)
	request := r.orchestrator.Req.Request
	if r.base != nil && (r.orchestrator.Req.Reason == UpdateRefine || r.orchestrator.Req.Reason == UpdateRefresh) {
		request = r.base.Request()
	}
	content, _, err := AssembleView(ViewOptions{
		A2UI:        a2ui,
		Sources:     sources,
		Model:       r.viewModel(),
		Request:     request,
		GeneratedAt: r.orchestrator.Now(),
		Hash: func(key string, src AgentSource) string {
			if hash, keep := kept[key]; keep {
				return hash
			}
			hash, _ := r.sectionHash(src)
			return hash
		},
	})
	if err != nil {
		return nil, CandidateReport{}, r.outputError("The agent's out.json could not be turned into a view.")
	}
	if ctx.Err() != nil {
		return nil, CandidateReport{}, ErrCancelled
	}
	if emit {
		r.orchestrator.artifact("candidate", "", string(content))
		r.orchestrator.observe("validation.start", nil)
	}
	var report CandidateReport
	var validationErr error
	if r.validate == nil {
		report, validationErr = checkCandidate(ctx, content, r.base)
	} else {
		validationErr = r.validate(ctx, content)
		if validationErr == nil && ctx.Err() == nil {
			validationErr = checkStatementStateCandidate(content, r.base)
		}
		if validationErr == nil && ctx.Err() == nil && r.orchestrator.MaxRepairAttempts > 0 && IsStatementView(content) {
			if diagReport, diagErr := validateStatementCandidateContext(ctx, content, r.base); diagErr == nil {
				report = diagReport
			}
		}
	}
	if ctx.Err() != nil {
		return nil, CandidateReport{}, ErrCancelled
	}
	if validationErr != nil {
		if emit {
			r.orchestrator.observe("validation.result", map[string]any{"ok": false, "error": sanitizeObservationError(validationErr)})
		}
		var ge *GenError
		if errors.As(validationErr, &ge) {
			return content, report, r.outputError(ge.Message)
		}
		return content, report, r.outputError(validationErr.Error())
	}
	if emit {
		accepted := map[string]any{"ok": true}
		if len(report.Degraded) > 0 {
			accepted["degraded"] = report.Degraded
		}
		r.orchestrator.observe("validation.result", accepted)
	}
	return content, report, nil
}

func (r *orchestratorRun) commitView(ctx context.Context, content []byte) error {
	if ctx.Err() != nil {
		return ErrCancelled
	}
	var expect []byte
	if r.base != nil {
		expect = r.base.Raw()
	}
	if r.orchestrator.BeforeWrite != nil {
		if err := r.orchestrator.BeforeWrite(content); err != nil {
			return err
		}
	}
	if err := ReplaceView(r.orchestrator.ViewPath, content, expect); err != nil {
		return err
	}
	r.orchestrator.artifact("view", r.orchestrator.ViewPath, string(content))
	return nil
}

func (r *orchestratorRun) writeView(ctx context.Context, sources map[string]AgentSource, a2ui json.RawMessage) error {
	content, _, err := r.assembleAndValidate(ctx, sources, a2ui)
	if err != nil {
		return err
	}
	return r.commitView(ctx, content)
}

func (r *orchestratorRun) sectionHash(src AgentSource) (hash string, ok bool) {
	key := NormalizeKey(src.Heading)
	for _, sec := range r.orchestrator.Req.Sections {
		if sec.Occurrence != src.Occurrence || NormalizeKey(sec.Heading) != key {
			continue
		}
		if h, valid := SectionHashOf(r.orchestrator.Req.Text, sec); valid {
			return h, true
		}
	}
	return "", false
}

func (r *orchestratorRun) outputError(what string) error {
	e := NewFailure(FailInvalidOutput, what, HintInvalidOutput)
	e.Detail = CutRunes(strings.TrimSpace(r.reply), MaxDetailRunes)
	return e
}

type progressSender struct {
	mu          sync.Mutex
	send        func(GenerateProgress) error
	artifact    func(name, path, content string)
	observe     func(event string, payload any)
	phase       Phase
	text        string
	lastPreview StatementPreview
	hasPreview  bool
	cancelled   bool
}

func (ps *progressSender) isCancelled() bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.cancelled
}

func (ps *progressSender) preview(data []byte) error {
	preview := ReadStatementPreview(data)
	if len(preview.Statements) == 0 {
		return nil
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.hasPreview && reflect.DeepEqual(preview, ps.lastPreview) {
		return nil
	}
	firstChunk := !ps.hasPreview
	ps.lastPreview, ps.hasPreview = preview, true
	if firstChunk && ps.observe != nil {
		ps.observe("preview.chunk", map[string]any{"statements": len(preview.Statements)})
	}
	if ps.phase != PhaseWriting || ps.text != PhaseWriting.CanonicalText() {
		ps.phase, ps.text = PhaseWriting, PhaseWriting.CanonicalText()
	}
	if err := ps.send(GenerateProgress{Phase: PhaseWriting, Text: PhaseWriting.CanonicalText(), Preview: &preview}); err != nil {
		ps.cancelled = true
		return ErrCancelled
	}
	return nil
}

func (ps *progressSender) step(phase Phase, text string) error {
	return ps.report(GenerateProgress{Phase: phase, Text: text})
}

func (ps *progressSender) report(p GenerateProgress) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if p.Preview == nil && p.Phase == ps.phase && p.Text == ps.text {
		return nil
	}
	ps.phase, ps.text = p.Phase, p.Text
	if err := ps.send(p); err != nil {
		ps.cancelled = true
		return ErrCancelled
	}
	return nil
}
