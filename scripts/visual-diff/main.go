package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type options struct {
	maxDelta    int
	maxDeltaSet bool
	maxPct      float64
	maxPctSet   bool
	diffDir     string
	jsonOutput  bool
}

type pairResult struct {
	Path            string  `json:"path"`
	Status          string  `json:"status"`
	BaselineWidth   int     `json:"baseline_width,omitempty"`
	BaselineHeight  int     `json:"baseline_height,omitempty"`
	CandidateWidth  int     `json:"candidate_width,omitempty"`
	CandidateHeight int     `json:"candidate_height,omitempty"`
	TotalPixels     int     `json:"total_pixels,omitempty"`
	ChangedPixels   int     `json:"changed_pixels,omitempty"`
	ChangedPct      float64 `json:"changed_pct,omitempty"`
	MaxDelta        int     `json:"max_delta,omitempty"`
	DiffPath        string  `json:"diff_path,omitempty"`
	Error           string  `json:"error,omitempty"`
}

type summary struct {
	BaselineDir       string       `json:"baseline_dir"`
	CandidateDir      string       `json:"candidate_dir"`
	TotalBaseline     int          `json:"total_baseline"`
	TotalCandidate    int          `json:"total_candidate"`
	Matched           int          `json:"matched"`
	Passed            int          `json:"passed"`
	Failed            int          `json:"failed"`
	DimensionMismatch int          `json:"dimension_mismatch"`
	DecodeErrors      int          `json:"decode_errors"`
	Missing           []string     `json:"missing,omitempty"`
	Extra             []string     `json:"extra,omitempty"`
	WorstChangedPct   float64      `json:"worst_changed_pct"`
	WorstMaxDelta     int          `json:"worst_max_delta"`
	MaxDeltaLimit     int          `json:"max_delta_limit"`
	MaxPctLimit       float64      `json:"max_pct_limit"`
	Results           []pairResult `json:"results"`
}

func (s summary) ok() bool {
	return len(s.Missing) == 0 && len(s.Extra) == 0 && s.Failed == 0 && s.DimensionMismatch == 0 && s.DecodeErrors == 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, baselineDir, candidateDir, err := parseArgs(args, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(stderr, "visual-diff: %v\n", err)
		}
		return 2
	}

	report, err := compareDirs(baselineDir, candidateDir, opts)
	if err != nil {
		fmt.Fprintf(stderr, "visual-diff: %v\n", err)
		return 2
	}

	if opts.jsonOutput {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(stderr, "visual-diff: encode json: %v\n", err)
			return 2
		}
	} else {
		writeTextReport(stdout, report)
	}

	if !report.ok() {
		return 1
	}
	return 0
}

func parseArgs(args []string, stderr io.Writer) (options, string, string, error) {
	var opts options
	fs := flag.NewFlagSet("visual-diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.IntVar(&opts.maxDelta, "max-delta", 0, "maximum allowed per-channel delta (0-255)")
	fs.Float64Var(&opts.maxPct, "max-pct", 0, "maximum allowed changed pixel percentage (0-100)")
	fs.StringVar(&opts.diffDir, "diff-dir", "", "directory to write diff highlight PNGs for failing pairs")
	fs.BoolVar(&opts.jsonOutput, "json", false, "output report as JSON")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: visual-diff [flags] <baseline-dir> <candidate-dir>\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return options{}, "", "", err
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "max-delta":
			opts.maxDeltaSet = true
		case "max-pct":
			opts.maxPctSet = true
		}
	})

	if opts.maxDelta < 0 || opts.maxDelta > 255 {
		return options{}, "", "", fmt.Errorf("-max-delta must be between 0 and 255, got %d", opts.maxDelta)
	}
	if math.IsNaN(opts.maxPct) || opts.maxPct < 0 || opts.maxPct > 100 {
		return options{}, "", "", fmt.Errorf("-max-pct must be between 0 and 100, got %v", opts.maxPct)
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return options{}, "", "", fmt.Errorf("expected 2 positional arguments (<baseline-dir> <candidate-dir>), got %d", fs.NArg())
	}

	return opts, fs.Arg(0), fs.Arg(1), nil
}

func effectiveLimits(opts options) (int, float64) {
	switch {
	case opts.maxDeltaSet && !opts.maxPctSet:
		return opts.maxDelta, 100
	case !opts.maxDeltaSet && opts.maxPctSet:
		return 255, opts.maxPct
	default:
		return opts.maxDelta, opts.maxPct
	}
}

func compareDirs(baselineDir, candidateDir string, opts options) (summary, error) {
	baseFiles, err := collectPNGs(baselineDir)
	if err != nil {
		return summary{}, fmt.Errorf("baseline dir: %w", err)
	}
	candFiles, err := collectPNGs(candidateDir)
	if err != nil {
		return summary{}, fmt.Errorf("candidate dir: %w", err)
	}

	maxDeltaLimit, maxPctLimit := effectiveLimits(opts)
	report := summary{
		BaselineDir:    baselineDir,
		CandidateDir:   candidateDir,
		TotalBaseline:  len(baseFiles),
		TotalCandidate: len(candFiles),
		MaxDeltaLimit:  maxDeltaLimit,
		MaxPctLimit:    maxPctLimit,
	}

	seen := make(map[string]struct{}, len(baseFiles)+len(candFiles))
	var allPaths []string
	for rel := range baseFiles {
		seen[rel] = struct{}{}
		allPaths = append(allPaths, rel)
	}
	for rel := range candFiles {
		if _, ok := seen[rel]; !ok {
			allPaths = append(allPaths, rel)
		}
	}
	sort.Strings(allPaths)

	for _, rel := range allPaths {
		basePath, inBase := baseFiles[rel]
		candPath, inCand := candFiles[rel]
		if !inCand {
			report.Missing = append(report.Missing, rel)
			continue
		}
		if !inBase {
			report.Extra = append(report.Extra, rel)
			continue
		}
		report.Matched++
		res := comparePair(rel, basePath, candPath, opts.diffDir, maxDeltaLimit, maxPctLimit)
		if res.ChangedPct > report.WorstChangedPct {
			report.WorstChangedPct = res.ChangedPct
		}
		if res.MaxDelta > report.WorstMaxDelta {
			report.WorstMaxDelta = res.MaxDelta
		}
		switch res.Status {
		case "pass":
			report.Passed++
		case "diff":
			report.Failed++
		case "dimension_mismatch":
			report.DimensionMismatch++
		case "decode_error":
			report.DecodeErrors++
		}
		report.Results = append(report.Results, res)
	}

	return report, nil
}

func collectPNGs(root string) (map[string]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", root)
	}
	files := map[string]string{}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = path
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func comparePair(rel, basePath, candPath, diffDir string, maxDeltaLimit int, maxPctLimit float64) pairResult {
	baseImg, err := decodePNG(basePath)
	if err != nil {
		return pairResult{Path: rel, Status: "decode_error", Error: fmt.Sprintf("baseline: %v", err)}
	}
	candImg, err := decodePNG(candPath)
	if err != nil {
		return pairResult{Path: rel, Status: "decode_error", Error: fmt.Sprintf("candidate: %v", err)}
	}

	baseBounds := baseImg.Bounds()
	candBounds := candImg.Bounds()
	bw, bh := baseBounds.Dx(), baseBounds.Dy()
	cw, ch := candBounds.Dx(), candBounds.Dy()

	res := pairResult{
		Path:            rel,
		BaselineWidth:   bw,
		BaselineHeight:  bh,
		CandidateWidth:  cw,
		CandidateHeight: ch,
	}
	if bw != cw || bh != ch {
		res.Status = "dimension_mismatch"
		return res
	}

	total := bw * bh
	res.TotalPixels = total
	if total == 0 {
		res.Status = "pass"
		return res
	}

	var changed int
	var maxDelta int
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			br, bg, bb, ba := pixelRGBA8(baseImg, baseBounds.Min.X+x, baseBounds.Min.Y+y)
			cr, cg, cb, ca := pixelRGBA8(candImg, candBounds.Min.X+x, candBounds.Min.Y+y)
			d := maxChannelDelta(br, bg, bb, ba, cr, cg, cb, ca)
			if d > 0 {
				changed++
				if d > maxDelta {
					maxDelta = d
				}
			}
		}
	}

	res.ChangedPixels = changed
	res.ChangedPct = float64(changed) * 100.0 / float64(total)
	res.MaxDelta = maxDelta

	exceeds := maxDelta > maxDeltaLimit || res.ChangedPct > maxPctLimit
	if !exceeds {
		res.Status = "pass"
		return res
	}

	res.Status = "diff"
	if diffDir != "" {
		outPath := filepath.Join(diffDir, filepath.FromSlash(rel))
		if err := writeDiffPNG(outPath, baseImg, candImg); err != nil {
			res.Error = fmt.Sprintf("write diff: %v", err)
		} else {
			res.DiffPath = outPath
		}
	}
	return res
}

func decodePNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

func pixelRGBA8(img image.Image, x, y int) (uint8, uint8, uint8, uint8) {
	switch src := img.(type) {
	case *image.RGBA:
		off := src.PixOffset(x, y)
		return src.Pix[off], src.Pix[off+1], src.Pix[off+2], src.Pix[off+3]
	case *image.NRGBA:
		off := src.PixOffset(x, y)
		a := src.Pix[off+3]
		if a == 255 {
			return src.Pix[off], src.Pix[off+1], src.Pix[off+2], 255
		}
		if a == 0 {
			return 0, 0, 0, 0
		}
		r := (uint32(src.Pix[off])*uint32(a) + 127) / 255
		g := (uint32(src.Pix[off+1])*uint32(a) + 127) / 255
		b := (uint32(src.Pix[off+2])*uint32(a) + 127) / 255
		return uint8(r), uint8(g), uint8(b), a
	default:
		r, g, b, a := img.At(x, y).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)
	}
}

func maxChannelDelta(r1, g1, b1, a1, r2, g2, b2, a2 uint8) int {
	d := absDiff(r1, r2)
	if g := absDiff(g1, g2); g > d {
		d = g
	}
	if b := absDiff(b1, b2); b > d {
		d = b
	}
	if a := absDiff(a1, a2); a > d {
		d = a
	}
	return d
}

func absDiff(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func writeDiffPNG(path string, baseImg, candImg image.Image) error {
	baseBounds := baseImg.Bounds()
	candBounds := candImg.Bounds()
	w, h := baseBounds.Dx(), baseBounds.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			br, bg, bb, ba := pixelRGBA8(baseImg, baseBounds.Min.X+x, baseBounds.Min.Y+y)
			cr, cg, cb, ca := pixelRGBA8(candImg, candBounds.Min.X+x, candBounds.Min.Y+y)
			d := maxChannelDelta(br, bg, bb, ba, cr, cg, cb, ca)
			if d == 0 {
				luma := uint8((299*uint32(br) + 587*uint32(bg) + 114*uint32(bb)) / 3000)
				out.SetNRGBA(x, y, color.NRGBA{R: luma, G: luma, B: luma, A: 255})
				continue
			}
			if d <= 8 {
				out.SetNRGBA(x, y, color.NRGBA{R: 255, G: 180, B: 0, A: 255})
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 80, A: 255})
		}
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, out); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeTextReport(w io.Writer, r summary) {
	fmt.Fprintf(w, "visual-diff: baseline=%s candidate=%s\n", r.BaselineDir, r.CandidateDir)
	fmt.Fprintf(w, "limits: max-delta=%d max-pct=%.4f%%\n", r.MaxDeltaLimit, r.MaxPctLimit)
	for _, m := range r.Missing {
		fmt.Fprintf(w, "MISSING  %s\n", m)
	}
	for _, e := range r.Extra {
		fmt.Fprintf(w, "EXTRA    %s\n", e)
	}
	for _, res := range r.Results {
		switch res.Status {
		case "pass":
			fmt.Fprintf(w, "PASS     %s (%dx%d changed=%.4f%% [%d/%d] max-delta=%d)\n",
				res.Path, res.BaselineWidth, res.BaselineHeight, res.ChangedPct, res.ChangedPixels, res.TotalPixels, res.MaxDelta)
		case "diff":
			if res.DiffPath != "" {
				fmt.Fprintf(w, "FAIL     %s (%dx%d changed=%.4f%% [%d/%d] max-delta=%d diff=%s)\n",
					res.Path, res.BaselineWidth, res.BaselineHeight, res.ChangedPct, res.ChangedPixels, res.TotalPixels, res.MaxDelta, res.DiffPath)
			} else if res.Error != "" {
				fmt.Fprintf(w, "FAIL     %s (%dx%d changed=%.4f%% [%d/%d] max-delta=%d error=%s)\n",
					res.Path, res.BaselineWidth, res.BaselineHeight, res.ChangedPct, res.ChangedPixels, res.TotalPixels, res.MaxDelta, res.Error)
			} else {
				fmt.Fprintf(w, "FAIL     %s (%dx%d changed=%.4f%% [%d/%d] max-delta=%d)\n",
					res.Path, res.BaselineWidth, res.BaselineHeight, res.ChangedPct, res.ChangedPixels, res.TotalPixels, res.MaxDelta)
			}
		case "dimension_mismatch":
			fmt.Fprintf(w, "SIZE     %s (baseline=%dx%d candidate=%dx%d)\n",
				res.Path, res.BaselineWidth, res.BaselineHeight, res.CandidateWidth, res.CandidateHeight)
		case "decode_error":
			fmt.Fprintf(w, "ERROR    %s (%s)\n", res.Path, res.Error)
		}
	}
	fmt.Fprintf(w, "summary: matched=%d passed=%d failed=%d size-mismatch=%d decode-error=%d missing=%d extra=%d worst-pct=%.4f%% worst-delta=%d\n",
		r.Matched, r.Passed, r.Failed, r.DimensionMismatch, r.DecodeErrors, len(r.Missing), len(r.Extra), r.WorstChangedPct, r.WorstMaxDelta)
}
