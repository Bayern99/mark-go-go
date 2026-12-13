package portrait

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestIconSheets(t *testing.T) {
	dir := os.Getenv("MGG_ICON_SHEET_DIR")
	t.Cleanup(func() { Use(DefaultSpace, false) })
	icons := duotoneIcons
	names := []string{"Folder", "Document", "Search", "Settings", "Delete", "Bookmark", "General", "Appearance", "Keyboard", "Plugins", "External Agents", "Diagnostics", "GenUI", "Feynman", "FolderOpen", "FolderPlus", "FolderMinus", "Copy", "Paperclip", "Pencil", "PushPin", "Lightbulb", "Eye", "PaperPlane", "Cube", "Export", "Note", "Clock", "Code", "Shortcuts"}
	tiles := []Icon{IconSlidersHorizontal, IconPalette, IconFileText, IconCommand, IconPuzzlePiece, IconExport, IconWrench, IconPlugs}
	tileNames := []string{"General", "Appearance", "Editor", "Shortcuts", "Plugins", "Export", "Diagnostics", "External Agents"}
	sizes := []float32{12, 14, 16, 20, 32}
	if len(icons) != len(names) || len(tiles) != len(tileNames) {
		t.Fatal("every icon sheet column needs a label")
	}
	small := renderSmallSheet(t, icons)
	Use(DefaultSpace, false)
	const firstIconX, firstIconY, iconSize = 178, 28, 64
	for row := range 2 {
		for i, name := range names {
			x, y := firstIconX+i*(iconSize+8), firstIconY+row*iconSize
			if coverage := contrastCoverage(small, x, y, iconSize, iconSize, Colors.Paper); coverage < .02 {
				t.Errorf("row %d, %s icon painted %.1f%% of its cell", row+1, name, coverage*100)
			}
		}
	}
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, dark := range []bool{false, true} {
		name := "duotone-light.png"
		if dark {
			name = "duotone-dark.png"
		}
		writeSheetPNG(t, dir, name, renderSpacesTable(t, icons, names, sizes, dark))
	}
	writeSheetPNG(t, dir, "duotone-small.png", small)
	for _, dark := range []bool{false, true} {
		name := "tiles-light.png"
		if dark {
			name = "tiles-dark.png"
		}
		writeSheetPNG(t, dir, name, renderTileSheet(t, tiles, tileNames, dark))
	}
}

func writeSheetPNG(t *testing.T, dir, name string, img *image.RGBA) {
	t.Helper()
	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("icon sheet: %s (%dx%d)", path, img.Bounds().Dx(), img.Bounds().Dy())
}

func renderSpacesTable(t *testing.T, icons []Icon, names []string, sizes []float32, dark bool) *image.RGBA {
	t.Helper()
	const labelW = 150
	cellW := float32(0)
	for _, s := range sizes {
		cellW += 2*s + 2
	}
	cellW += float32(len(sizes)-1) * 6
	const cellH = 64
	const gap = 8
	width := labelW + float32(len(icons))*cellW + float32(len(icons))*gap
	const legendH = 28
	const headerH = 24
	const rowGap = 4
	height := legendH + headerH + float32(len(Spaces))*(cellH+rowGap)
	sheet := image.NewRGBA(image.Rect(0, 0, int(width*2), int(height*2)))
	y := 0
	place := func(img *image.RGBA) {
		draw.Draw(sheet, image.Rect(0, y, img.Bounds().Dx(), y+img.Bounds().Dy()), img, image.Point{}, draw.Src)
		y += img.Bounds().Dy()
	}
	Use(DefaultSpace, dark)
	place(iconSheetImage(t, func(c *ui.Context) {
		ui.Box(c).Size(width, legendH).Background(Colors.Paper).Children(func() {
			Type.Meta.Apply(ui.Text(c, "每格内从左到右：12 / 14 / 16 / 20 / 32pt，每对左为新 Duotone、右为原 Phosphor 字形")).TextColor(Colors.Ink3).MaxLines(1)
		})
	}, int(width), legendH, 2, ui.TesterOptions{}))
	place(iconSheetImage(t, func(c *ui.Context) {
		ui.Box(c).Size(width, headerH).Background(Colors.Paper).Children(func() {
			ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(labelW, headerH)
				for _, name := range names {
					ui.Box(c).Size(cellW, headerH).Children(func() {
						Type.Meta.Apply(ui.Text(c, name)).TextColor(Colors.Ink2).MaxLines(1)
					})
				}
			})
		})
	}, int(width), headerH, 2, ui.TesterOptions{}))
	for _, space := range Spaces {
		Use(space, dark)
		place(iconSheetImage(t, func(c *ui.Context) {
			ui.Box(c).Size(width, cellH).Background(Colors.Paper).Children(func() {
				ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(labelW, cellH).Children(func() {
						Type.Meta.Apply(ui.Text(c, space.Element)).TextColor(Colors.Ink).MaxLines(1).Ellipsis("…")
					})
					for _, icon := range icons {
						ui.Box(c).Size(cellW, cellH).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								for _, size := range sizes {
									ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
										Glyph(c, icon, size, Colors.Ink2)
										icon.Apply(ui.Text(c, icon.Glyph), size).TextColor(Colors.Ink2).AccessHidden(true)
									})
								}
							})
						})
					}
				})
			})
		}, int(width), int(cellH), 2, ui.TesterOptions{}))

		draw.Draw(sheet, image.Rect(0, y, sheet.Bounds().Dx(), y+int(rowGap*2)), image.NewUniform(uiColorToRGBA(Colors.Paper)), image.Point{}, draw.Src)
		y += int(rowGap * 2)
	}
	return sheet
}

func renderSmallSheet(t *testing.T, icons []Icon) *image.RGBA {
	t.Helper()
	groups := []struct {
		space Space
		dark  bool
	}{
		{Spaces[0], false},
		{Spaces[0], true},
		{Spaces[1], false},
		{Spaces[1], true},
		{Spaces[5], false},
		{Spaces[5], true},
	}
	const iconPx = 64
	const labelW = 170
	const gap = 8
	width := labelW + gap + len(icons)*iconPx + (len(icons)-1)*gap
	const rowH = 64
	const groupGap = 16
	height := 28 + len(groups)*2*rowH + (len(groups)-1)*groupGap
	sheet := image.NewRGBA(image.Rect(0, 0, width, height))
	y := 0
	Use(DefaultSpace, false)
	legend := renderTextStrip(t, "16pt 放大：上行 1x 放大 4 倍，下行 2x 放大 2 倍")
	draw.Draw(sheet, image.Rect(0, y, width, y+28), image.NewUniform(uiColorToRGBA(Colors.Paper)), image.Point{}, draw.Src)
	draw.Draw(sheet, image.Rect(0, y, legend.Bounds().Dx(), y+legend.Bounds().Dy()), legend, image.Point{}, draw.Over)
	y += 28
	for _, g := range groups {
		Use(g.space, g.dark)
		paper := Colors.Paper
		for _, scale := range []struct {
			factor      int
			renderScale float32
			label       string
		}{{4, 1, "1x ×4"}, {2, 2, "2x ×2"}} {
			band := image.Rect(0, y, width, y+rowH)
			draw.Draw(sheet, band, image.NewUniform(uiColorToRGBA(paper)), image.Point{}, draw.Src)
			appearance := "浅色"
			if g.dark {
				appearance = "深色"
			}
			strip := renderTextStrip(t, g.space.Element+" "+appearance+" "+scale.label)
			draw.Draw(sheet, image.Rect(0, y+(rowH-strip.Bounds().Dy())/2, labelW, y+(rowH+strip.Bounds().Dy())/2), strip, image.Point{}, draw.Over)
			row := iconSheetImage(t, iconRowView(icons, 16, func(c *ui.Context, icon Icon) {
				Glyph(c, icon, 16, Colors.Ink2)
			}), len(icons)*16, 16, scale.renderScale, ui.TesterOptions{})
			up := nnUpscale(row, scale.factor)
			x := labelW + gap

			pitch := int(16 * scale.renderScale * float32(scale.factor))
			for i := range icons {
				cell := up.SubImage(image.Rect(i*pitch, 0, (i+1)*pitch, pitch)).(*image.RGBA)

				draw.Draw(sheet, image.Rect(x, y, x+iconPx, y+iconPx), cell, cell.Bounds().Min, draw.Src)
				x += iconPx + gap
			}
			y += rowH
		}

		draw.Draw(sheet, image.Rect(0, y, width, y+groupGap), image.NewUniform(uiColorToRGBA(paper)), image.Point{}, draw.Src)
		y += groupGap
	}
	return sheet
}

func nnUpscale(src *image.RGBA, factor int) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*factor, b.Dy()*factor))
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.Set(x, y, src.RGBAAt(b.Min.X+x/factor, b.Min.Y+y/factor))
		}
	}
	return out
}

func renderTextStrip(t *testing.T, s string) *image.RGBA {
	t.Helper()
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Size(400, 40).Background(Colors.Paper).Children(func() {
			Type.Meta.Apply(ui.Text(c, s)).TextColor(Colors.Ink)
		})
	}, 400, 40, ui.TesterOptions{})
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("text %q not found in its strip", s)
	}
	img := tt.Image()
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W+0.5), int(r.Y+r.H+0.5)
	return img.SubImage(image.Rect(x0, y0, x1, y1)).(*image.RGBA)
}

func tileSheetRow(t *testing.T, icons []Icon, names []string, state string) *image.RGBA {
	t.Helper()
	const cellW = 132
	const gap = 12
	const stateW = 64
	width := stateW + float32(len(icons))*cellW + float32(len(icons)-1)*gap
	height := Settings.NavRow
	opts := ui.TesterOptions{}
	if state == "high-contrast" {
		opts.Preferences.HighContrast = true
	}
	return iconSheetImage(t, func(c *ui.Context) {
		ui.Box(c).Size(width, height).Background(Colors.Paper).Children(func() {
			ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(stateW, height).Children(func() {
					label := state
					switch state {
					case "selected":
						label = "选中"
					case "disabled":
						label = "禁用"
					case "high-contrast":
						label = "高对比"
					}
					Type.Meta.Apply(ui.Text(c, label)).TextColor(Colors.Ink2).MaxLines(1)
				})
				for i, icon := range icons {
					cell := ui.Row(c).Size(cellW, height).Padding(0, Form.PadX).Gap(Settings.NavIconGap).Radius(Radii.M).AlignItems(ui.Center)
					ink := Colors.Ink2
					spec := TileSpec{Color: ink}
					switch state {
					case "selected":
						Materials.PaperCapsule.Apply(cell)
						ink = Colors.Ink
						spec.Color = Colors.Accent
						spec.Selected = true
					case "disabled":
						spec.Disabled = true
						cell.Disabled(true)
					}
					cell.Children(func() {
						TileGlyph(c, icon, spec).Shrink(0)
						text := Type.UI.Apply(ui.Text(c, names[i])).TextColor(ink).MaxLines(1).Ellipsis("…")
						if state == "selected" {
							text.FontWeight(500)
						}
					})
				}
			})
		})
	}, int(width), int(height), 2, opts)
}

func renderTileSheet(t *testing.T, icons []Icon, names []string, dark bool) *image.RGBA {
	t.Helper()
	const legendH = 28
	const spaceH = 20
	const rowGap = 4
	const sectionGap = 8
	const width = 64 + 8*132 + 7*12
	height := legendH + float32(len(Spaces))*(spaceH+4*Settings.NavRow+3*rowGap+sectionGap)
	sheet := image.NewRGBA(image.Rect(0, 0, int(width*2), int(height*2)))
	y := 0
	place := func(img *image.RGBA) {
		draw.Draw(sheet, image.Rect(0, y, img.Bounds().Dx(), y+img.Bounds().Dy()), img, image.Point{}, draw.Src)
		y += img.Bounds().Dy()
	}
	Use(DefaultSpace, dark)
	place(iconSheetImage(t, func(c *ui.Context) {
		ui.Box(c).Size(width, legendH).Background(Colors.Paper).Children(func() {
			Type.Meta.Apply(ui.Text(c, "方砖表：8 个设置导航 × 十六境，未选中、选中、禁用、高对比各一行；标签左缘统一后移 6pt（图标框 16→20，间距 6→8）")).TextColor(Colors.Ink3).MaxLines(1)
		})
	}, int(width), legendH, 2, ui.TesterOptions{}))
	for _, space := range Spaces {
		Use(space, dark)
		place(iconSheetImage(t, func(c *ui.Context) {
			ui.Box(c).Size(width, spaceH).Background(Colors.Paper).Children(func() {
				Type.Meta.Apply(ui.Text(c, space.Element)).TextColor(Colors.Ink).MaxLines(1)
			})
		}, int(width), spaceH, 2, ui.TesterOptions{}))
		for _, state := range []string{"unselected", "selected", "disabled", "high-contrast"} {
			place(tileSheetRow(t, icons, names, state))
			draw.Draw(sheet, image.Rect(0, y, sheet.Bounds().Dx(), y+int(rowGap*2)), image.NewUniform(uiColorToRGBA(Colors.Paper)), image.Point{}, draw.Src)
			y += int(rowGap * 2)
		}
		draw.Draw(sheet, image.Rect(0, y, sheet.Bounds().Dx(), y+int(sectionGap*2)), image.NewUniform(uiColorToRGBA(Colors.Paper)), image.Point{}, draw.Src)
		y += int(sectionGap * 2)
	}
	return sheet
}
