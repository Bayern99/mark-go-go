// Command genplates normalizes the locked Wu Xing source plates and creates
// the full-size and thumbnail JPEG resources. It uses only the Go standard
// library so the asset pipeline does not depend on installed image codecs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

const (
	thumbWidth  = 640
	thumbHeight = 360
)

type manifestEntry struct {
	ID    string `json:"id"`
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

func main() {
	log.SetFlags(0)
	manifest := flag.String("manifest", "", "path to the locked 32-image manifest.json")
	out := flag.String("out", filepath.Join("resources", "plates"), "output directory for the 64 JPEG derivatives")
	flag.Parse()
	if *manifest == "" {
		log.Fatal("genplates: -manifest is required")
	}
	if err := generate(*manifest, *out); err != nil {
		log.Fatal(err)
	}
}

func generate(manifestPath, outDir string) error {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var entries []manifestEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("decode manifest: %w", err)
	}
	if len(entries) != 16 {
		return fmt.Errorf("manifest has %d Spaces, want 16 (32 source images)", len(entries))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	seen := make(map[string]bool, len(entries))
	var total int64
	for _, entry := range entries {
		if entry.ID == "" || seen[entry.ID] {
			return fmt.Errorf("manifest contains an empty or duplicate id %q", entry.ID)
		}
		seen[entry.ID] = true
		for _, variant := range []struct {
			name string
			path string
		}{{"light", entry.Light}, {"dark", entry.Dark}} {
			img, err := normalize(entry.ID, variant.name, variant.path)
			if err != nil {
				return err
			}
			base := filepath.Join(outDir, entry.ID+"_"+variant.name)
			size, err := writeJPEG(base+".jpg", img, 88)
			if err != nil {
				return err
			}
			total += size
			thumb := resizeCatmullRom(img, thumbWidth, thumbHeight)
			size, err = writeJPEG(base+"_thumb.jpg", thumb, 85)
			if err != nil {
				return err
			}
			total += size
		}
	}
	log.Printf("generated 64 JPEG plates in %s (%d bytes)", outDir, total)
	return nil
}

func normalize(id, appearance, sourcePath string) (*image.NRGBA, error) {
	f, err := os.Open(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("open %s %s: %w", id, appearance, err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s %s: %w", id, appearance, err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	if id == "ding_fire" {
		if w != 1536 || h != 1024 {
			return nil, fmt.Errorf("%s %s is %dx%d, want 1536x1024", id, appearance, w, h)
		}
		// Preserve the full width and the central vertical light opening:
		// removing 80 pixels from each edge leaves exactly 16:9.
		dst := image.NewNRGBA(image.Rect(0, 0, 1536, 864))
		draw.Draw(dst, dst.Bounds(), src, b.Min.Add(image.Pt(0, 80)), draw.Src)
		return dst, nil
	}
	if id == "wood_fire" && appearance == "dark" {
		if w != 1671 || h != 941 {
			return nil, fmt.Errorf("%s %s is %dx%d, want 1671x941", id, appearance, w, h)
		}
		dst := image.NewNRGBA(image.Rect(0, 0, 1672, 941))
		draw.Draw(dst, image.Rect(0, 0, 1671, 941), src, b.Min, draw.Src)
		for y := 0; y < h; y++ {
			dst.SetNRGBA(1671, y, dst.NRGBAAt(1670, y))
		}
		return dst, nil
	}
	if w != 1672 || h != 941 {
		return nil, fmt.Errorf("%s %s is %dx%d, want 1672x941", id, appearance, w, h)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst, nil
}

func writeJPEG(name string, img image.Image, quality int) (int64, error) {
	f, err := os.Create(name)
	if err != nil {
		return 0, fmt.Errorf("create %s: %w", name, err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: quality}); err != nil {
		_ = f.Close()
		return 0, fmt.Errorf("encode %s: %w", name, err)
	}
	if err := f.Close(); err != nil {
		return 0, fmt.Errorf("close %s: %w", name, err)
	}
	info, err := os.Stat(name)
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", name, err)
	}
	return info.Size(), nil
}

// contribution is one output pixel's normalized, edge-replicated filter
// weights. Downsampling widens the Catmull-Rom kernel to avoid aliasing.
type contribution struct {
	indices []int
	weights []float64
}

func resizeCatmullRom(src *image.NRGBA, width, height int) *image.NRGBA {
	if width <= 0 || height <= 0 {
		panic("genplates: invalid thumbnail size")
	}
	xfilter := contributions(src.Bounds().Dx(), width)
	yfilter := contributions(src.Bounds().Dy(), height)

	// Filter horizontally first, retaining source rows for the vertical pass.
	intermediate := make([]float64, 4*width*src.Bounds().Dy())
	for y := 0; y < src.Bounds().Dy(); y++ {
		row := src.Pix[y*src.Stride:]
		for x, c := range xfilter {
			var sums [4]float64
			for i, sx := range c.indices {
				w := c.weights[i]
				for channel := 0; channel < 4; channel++ {
					sums[channel] += float64(row[4*sx+channel]) * w
				}
			}
			copy(intermediate[4*(y*width+x):4*(y*width+x)+4], sums[:])
		}
	}

	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y, c := range yfilter {
		for x := 0; x < width; x++ {
			var sums [4]float64
			for i, sy := range c.indices {
				w := c.weights[i]
				offset := 4 * (sy*width + x)
				for channel := 0; channel < 4; channel++ {
					sums[channel] += intermediate[offset+channel] * w
				}
			}
			offset := 4 * (y*width + x)
			for channel, value := range sums {
				dst.Pix[offset+channel] = uint8(min(max(math.Round(value), 0), 255))
			}
		}
	}
	return dst
}

func contributions(sourceSize, destinationSize int) []contribution {
	scale := float64(destinationSize) / float64(sourceSize)
	filterScale := math.Max(1, 1/scale)
	support := 2 * filterScale
	result := make([]contribution, destinationSize)
	for x := range result {
		center := (float64(x)+0.5)/scale - 0.5
		left := int(math.Ceil(center - support))
		right := int(math.Floor(center + support))
		c := contribution{
			indices: make([]int, 0, right-left+1),
			weights: make([]float64, 0, right-left+1),
		}
		var sum float64
		for sx := left; sx <= right; sx++ {
			weight := catmullRom((float64(sx) - center) / filterScale)
			if weight == 0 {
				continue
			}
			c.indices = append(c.indices, min(max(sx, 0), sourceSize-1))
			c.weights = append(c.weights, weight)
			sum += weight
		}
		for i := range c.weights {
			c.weights[i] /= sum
		}
		result[x] = c
	}
	return result
}

func catmullRom(x float64) float64 {
	x = math.Abs(x)
	switch {
	case x < 1:
		return (1.5*x-2.5)*x*x + 1
	case x < 2:
		return ((-0.5*x+2.5)*x-4)*x + 2
	default:
		return 0
	}
}
