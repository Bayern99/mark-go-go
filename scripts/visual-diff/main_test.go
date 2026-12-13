package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func solidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestIdenticalDirectoriesPass(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	cand := filepath.Join(tmp, "cand")
	diffDir := filepath.Join(tmp, "diff")

	img := solidNRGBA(10, 10, color.NRGBA{R: 120, G: 140, B: 160, A: 255})
	writeTestPNG(t, filepath.Join(base, "wuxing", "a.png"), img)
	writeTestPNG(t, filepath.Join(cand, "wuxing", "a.png"), img)
	writeTestPNG(t, filepath.Join(base, "readme", "b.png"), solidNRGBA(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255}))
	writeTestPNG(t, filepath.Join(cand, "readme", "b.png"), solidNRGBA(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255}))

	var stdout, stderr bytes.Buffer
	code := run([]string{"-diff-dir", diffDir, base, cand}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(diffDir); !os.IsNotExist(err) {
		t.Fatalf("expected no diff directory on identical images, stat err=%v", err)
	}
	if !strings.Contains(stdout.String(), "passed=2 failed=0") {
		t.Fatalf("unexpected stdout:\n%s", stdout.String())
	}
}

func TestDiffExceedsLimitsWritesHighlight(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	cand := filepath.Join(tmp, "cand")
	diffDir := filepath.Join(tmp, "diff")

	bImg := solidNRGBA(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	cImg := solidNRGBA(10, 10, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	cImg.SetNRGBA(2, 3, color.NRGBA{R: 120, G: 100, B: 100, A: 255})
	cImg.SetNRGBA(4, 5, color.NRGBA{R: 100, G: 105, B: 100, A: 255})

	writeTestPNG(t, filepath.Join(base, "sub", "scene.png"), bImg)
	writeTestPNG(t, filepath.Join(cand, "sub", "scene.png"), cImg)

	var stdout, stderr bytes.Buffer
	code := run([]string{"-max-delta", "10", "-max-pct", "5", "-diff-dir", diffDir, "-json", base, cand}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}

	var report summary
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if report.Failed != 1 || report.Passed != 0 || report.WorstMaxDelta != 20 || report.WorstChangedPct != 2.0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(report.Results) != 1 || report.Results[0].DiffPath == "" {
		t.Fatalf("expected diff path in results: %+v", report.Results)
	}

	diffImg, err := decodePNG(report.Results[0].DiffPath)
	if err != nil {
		t.Fatalf("decode diff png: %v", err)
	}
	if diffImg.Bounds().Dx() != 10 || diffImg.Bounds().Dy() != 10 {
		t.Fatalf("diff bounds = %v, want 10x10", diffImg.Bounds())
	}
	rBig, gBig, bBig, aBig := pixelRGBA8(diffImg, 2, 3)
	if rBig != 255 || gBig != 0 || bBig != 80 || aBig != 255 {
		t.Fatalf("large delta pixel = (%d,%d,%d,%d), want (255,0,80,255)", rBig, gBig, bBig, aBig)
	}
	rSmall, gSmall, bSmall, aSmall := pixelRGBA8(diffImg, 4, 5)
	if rSmall != 255 || gSmall != 180 || bSmall != 0 || aSmall != 255 {
		t.Fatalf("small delta pixel = (%d,%d,%d,%d), want (255,180,0,255)", rSmall, gSmall, bSmall, aSmall)
	}
	rSame, gSame, bSame, aSame := pixelRGBA8(diffImg, 0, 0)
	if rSame != gSame || gSame != bSame || aSame != 255 {
		t.Fatalf("unchanged pixel should be opaque grayscale, got (%d,%d,%d,%d)", rSame, gSame, bSame, aSame)
	}
}

func TestSingleLimitFlagsApplyIndependently(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	cand := filepath.Join(tmp, "cand")

	bImg := solidNRGBA(10, 10, color.NRGBA{R: 50, G: 50, B: 50, A: 255})
	cImg := solidNRGBA(10, 10, color.NRGBA{R: 52, G: 50, B: 50, A: 255})
	writeTestPNG(t, filepath.Join(base, "jitter.png"), bImg)
	writeTestPNG(t, filepath.Join(cand, "jitter.png"), cImg)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-max-delta", "2", base, cand}, &stdout, &stderr); code != 0 {
		t.Fatalf("-max-delta 2 exit code = %d, want 0; stdout=%s", code, stdout.String())
	}

	bImg2 := solidNRGBA(10, 10, color.NRGBA{R: 50, G: 50, B: 50, A: 255})
	cImg2 := solidNRGBA(10, 10, color.NRGBA{R: 50, G: 50, B: 50, A: 255})
	cImg2.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 50, B: 50, A: 255})
	writeTestPNG(t, filepath.Join(base, "jitter.png"), bImg2)
	writeTestPNG(t, filepath.Join(cand, "jitter.png"), cImg2)

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-max-pct", "1.0", base, cand}, &stdout, &stderr); code != 0 {
		t.Fatalf("-max-pct 1.0 exit code = %d, want 0; stdout=%s", code, stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-max-pct", "0.5", base, cand}, &stdout, &stderr); code != 1 {
		t.Fatalf("-max-pct 0.5 exit code = %d, want 1; stdout=%s", code, stdout.String())
	}
}

func TestMissingExtraDimensionMismatchAndDecodeError(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	cand := filepath.Join(tmp, "cand")

	writeTestPNG(t, filepath.Join(base, "missing.png"), solidNRGBA(2, 2, color.NRGBA{A: 255}))
	writeTestPNG(t, filepath.Join(cand, "extra.png"), solidNRGBA(2, 2, color.NRGBA{A: 255}))
	writeTestPNG(t, filepath.Join(base, "size.png"), solidNRGBA(2, 2, color.NRGBA{A: 255}))
	writeTestPNG(t, filepath.Join(cand, "size.png"), solidNRGBA(3, 2, color.NRGBA{A: 255}))
	writeTestPNG(t, filepath.Join(base, "bad.png"), solidNRGBA(2, 2, color.NRGBA{A: 255}))
	if err := os.WriteFile(filepath.Join(cand, "bad.png"), []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"-json", base, cand}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}

	var report summary
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if len(report.Missing) != 1 || report.Missing[0] != "missing.png" {
		t.Fatalf("missing = %v, want [missing.png]", report.Missing)
	}
	if len(report.Extra) != 1 || report.Extra[0] != "extra.png" {
		t.Fatalf("extra = %v, want [extra.png]", report.Extra)
	}
	if report.DimensionMismatch != 1 {
		t.Fatalf("dimension_mismatch = %d, want 1", report.DimensionMismatch)
	}
	if report.DecodeErrors != 1 {
		t.Fatalf("decode_errors = %d, want 1", report.DecodeErrors)
	}
}

func TestTransparentPixelsIgnoreInvisibleRGB(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "base")
	cand := filepath.Join(tmp, "cand")

	writeTestPNG(t, filepath.Join(base, "alpha.png"), solidNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 0}))
	writeTestPNG(t, filepath.Join(cand, "alpha.png"), solidNRGBA(4, 4, color.NRGBA{R: 0, G: 255, B: 0, A: 0}))

	var stdout, stderr bytes.Buffer
	if code := run([]string{base, cand}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout=%s", code, stdout.String())
	}
}

func TestInvalidArgumentsReturnExit2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-max-delta", "300", "a", "b"}, &stdout, &stderr); code != 2 {
		t.Fatalf("out-of-range max-delta exit code = %d, want 2", code)
	}
	if code := run([]string{"only-one-arg"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing arg exit code = %d, want 2", code)
	}
}
