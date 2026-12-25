package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type openingCrop struct {
	focalY, lightOpacity, darkOpacity float32
}

func openingCropFor(space Space) openingCrop {
	switch space.Name {
	case "FiveElements":
		return openingCrop{0.675, 0.89, 0.84}
	case "JiaWood":
		return openingCrop{0.36, 0.36, 0.52}
	case "BingFire":
		return openingCrop{0.54, 0.64, 0.55}
	case "WuEarth":
		return openingCrop{0.61, 0.47, 0.76}
	case "GengMetal":
		return openingCrop{0.29, 0.49, 0.54}
	case "RenWater":
		return openingCrop{0.69, 0.71, 0.69}
	case "YiWood":
		return openingCrop{0.32, 0.65, 0.63}
	case "DingFire":
		return openingCrop{0.22, 0.66, 0.69}
	case "JiEarth":
		return openingCrop{0.76, 0.53, 0.52}
	case "XinMetal":
		return openingCrop{0.34, 0.78, 0.64}
	case "GuiWater":
		return openingCrop{0.80, 0.59, 0.80}
	case "WaterWood":
		return openingCrop{0.46, 0.56, 0.63}
	case "WoodFire":
		return openingCrop{0.65, 0.55, 0.59}
	case "FireEarth":
		return openingCrop{0.66, 0.65, 0.82}
	case "EarthMetal":
		return openingCrop{0.74, 0.50, 0.55}
	case "MetalWater":
		return openingCrop{0.64, 0.59, 0.60}
	}
	return openingCrop{space.FocalY, 0.50, 0.44}
}

type OpeningTreatment struct {
	focalX, focalY float32
	bottom         float32
	underTitle     float32
	opacity        float32
	veil           s.Color
	down           ui.LinearGradient
}

type OpeningImage struct {
	plate *ui.Bitmap
	*OpeningTreatment
}

func NewOpeningImage(tok *Tokens, plate *ui.Bitmap) OpeningImage {
	if tok == nil {
		tok = defaultTokens(false)
	}
	return OpeningImage{plate, tok.Opening}
}

func (t *Tokens) OpeningImage(plate *ui.Bitmap) OpeningImage {
	return NewOpeningImage(t, plate)
}

func openingFor(space Space, dark bool) *OpeningTreatment {
	scheme := space.In(dark)
	paper := scheme.Paper
	crop := openingCropFor(space)
	opacity := crop.lightOpacity
	if dark {
		opacity = crop.darkOpacity
	}
	bottom, underTitle := float32(1), float32(0.06)
	switch space.Name {
	case "DingFire":
		bottom = 0.45
	case "FiveElements":
		underTitle = 0.21
	case "BingFire", "FireEarth":
		underTitle = 0.13
	}
	return &OpeningTreatment{
		focalX:     space.FocalX,
		focalY:     crop.focalY,
		bottom:     bottom,
		underTitle: underTitle,
		opacity:    opacity,
		veil:       paper.Mix(scheme.From, 0.12),
		down: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: paper},
			{Color: paper.Alpha(0.08), At: 0.28},
			{Color: paper.Alpha(0), At: 0.52},
			{Color: paper.Alpha(0.56), At: 0.80},
			{Color: paper, At: 1},
		}},
	}
}

func (art OpeningImage) Paint(p *ui.Painter, box ui.Rect, titleRight float32) {
	if art.plate == nil || art.OpeningTreatment == nil || box.W <= 0 || box.H <= 0 || p.Preferences().HighContrast {
		return
	}
	p.ImageRegion(art.plate, art.sourceRect(box), box, ui.ImageOptions{})
	art.paintTitleVeil(p, box, titleRight)
	p.FillGradient(box, art.down, 0)
}

func (art OpeningImage) paintTitleVeil(p *ui.Painter, box ui.Rect, titleRight float32) {
	edge := min(0.96, max(0.44, titleRight/box.W))
	reveal := min(1, (1-edge)/0.30)
	base := art.underTitle
	rangeX := min(1-edge, 0.34)
	boost := (art.opacity - base) * (0.24 + 0.76*reveal)
	p.FillGradient(box, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: art.veil.Alpha(1 - base), At: edge - 0.12},
		{Color: art.veil.Alpha(1 - base - 0.09*boost), At: edge},
		{Color: art.veil.Alpha(1 - base - 0.81*boost), At: edge + rangeX*0.67},
		{Color: art.veil.Alpha(1 - base - boost), At: edge + rangeX},
	}}, 0)
}

func (art OpeningImage) sourceRect(box ui.Rect) ui.Rect {
	w, h := art.plate.Size()
	width, height := float32(w), float32(h)
	bottom := height * art.bottom
	scale := max(box.W/width, box.H/bottom)
	sw, sh := min(width, box.W/scale), min(bottom, box.H/scale)
	return ui.Rect{
		X: (width - sw) * art.focalX,
		Y: min(bottom-sh, max(0, height*art.focalY-sh/2)),
		W: sw, H: sh,
	}
}
