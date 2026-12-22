package gputest

import (
	"math"

	"github.com/egoist/mygo/legacy/internal/scene"
)

// TransformedScene exercises all primitives and effects under affine
// composition, with nested transformed clips and an inline glyph transform.
func TransformedScene() *scene.Scene {
	s := Scene()
	s.Clear = scene.Color{R: 100, G: 120, B: 160, A: 80}
	m := scene.Translation(25, 20).Mul(scene.Rotation(4)).Mul(scene.Scaling(0.8, 0.9))
	for i := range s.Ops {
		s.Ops[i].Transform = m
	}
	if len(s.Glyphs) > 0 {
		s.Glyphs[0].Transform = scene.Rotation(15)
	}
	return s
}

// PerspectiveScene exercises all primitives and effects seen in
// perspective: the scene turned 20 degrees about its vertical center line,
// seen from 900 pixels, as RotationY and Perspective make it, with a
// skewed glyph and a nested clip turned the other way.
func PerspectiveScene() *scene.Scene {
	s := Scene()
	s.Clear = scene.Color{R: 100, G: 120, B: 160, A: 80}
	turn := func(degrees, d, cx, cy float32) scene.Affine {
		sin, cos := math.Sincos(float64(degrees) * math.Pi / 180)
		m := scene.Projective(float32(cos), 0, 0, 1, 0, 0, float32(sin)/d, 0)
		return scene.Translation(cx, cy).Mul(m).Mul(scene.Translation(-cx, -cy))
	}
	m := turn(20, 900, float32(s.Width)/2, float32(s.Height)/2)
	for i := range s.Ops {
		s.Ops[i].Transform = m
	}
	if len(s.Glyphs) > 0 {
		s.Glyphs[0].Transform = scene.Matrix(1, 0, 0.3, 1, 0, 0)
	}
	return s
}

// AxisClipScene is content under a hard clip that a pose scales and moves
// (a scroll view in a panel that is entering): the clip edges fall in the middle
// of pixels (the CPU renderer samples a pixel on a 4x4 grid, so its
// coverage is exact there).
func AxisClipScene() *scene.Scene {
	s := &scene.Scene{Width: 200, Height: 160, Clear: scene.Color{R: 246, G: 247, B: 249, A: 255}}
	m := scene.Translation(7.5, 5.5).Mul(scene.Scaling(.5, .5))
	red, blue := scene.Color{R: 220, G: 40, B: 40, A: 255}, scene.Color{R: 40, G: 60, B: 220, A: 255}
	s.Ops = []scene.Op{
		{Kind: scene.OpFill, Rect: scene.Rect{X: 5, Y: 5, W: 120, H: 100}, Radii: [4]float32{14, 14, 14, 14}, Color: blue, Transform: m},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 10, Y: 12, W: 80, H: 60}, Transform: m},
		{Kind: scene.OpFill, Rect: scene.Rect{W: 200, H: 160}, Color: red, Transform: m},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 40, Y: 30, W: 90, H: 70}, Radii: [4]float32{20, 20, 20, 20}, Color: blue, Transform: m},
		{Kind: scene.OpPopClip, Transform: m},
	}
	return s
}

// TurnedClipScene is content under hard clips turned and scaled, as a
// panel's cut that moves with it, within a straight one (renderers that
// cut them in the shader, gpu.Builder.TurnedClips): fills and a border
// crossing their edges, transformed and not, a clip that only scales and a
// rounded one.
func TurnedClipScene() *scene.Scene {
	s := &scene.Scene{Width: 220, Height: 170, Clear: scene.Color{R: 246, G: 247, B: 249, A: 255}}
	turn := scene.Translation(110, 85).Mul(scene.Rotation(-23)).Mul(scene.Scaling(1.15, 0.9))
	scale := scene.Translation(12.5, 104.25).Mul(scene.Scaling(0.75, 0.6))
	red, blue := scene.Color{R: 220, G: 40, B: 40, A: 255}, scene.Color{R: 40, G: 60, B: 220, A: 255}
	green := scene.Color{R: 30, G: 160, B: 90, A: 200}
	s.Ops = []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 6, Y: 4, W: 200, H: 150}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 20, Y: 20, W: 180, H: 120}, Radii: scene.Uniform(16), Color: blue},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: -70, Y: -26, W: 140, H: 52}, Transform: turn},
		{Kind: scene.OpFill, Rect: scene.Rect{W: 220, H: 170}, Color: red},
		{Kind: scene.OpFill, Rect: scene.Rect{X: -40, Y: -40, W: 60, H: 80}, Radii: scene.Uniform(10), Color: green, Transform: turn,
			Border: [4]float32{3, 3, 3, 3}, BorderColor: blue},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPushClip, Rect: scene.Rect{W: 120, H: 70}, Transform: scale},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 40, Y: 90, W: 160, H: 60}, Color: green},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: -30, Y: -14, W: 60, H: 28}, Radii: scene.Uniform(14),
			Transform: scene.Translation(160, 128).Mul(scene.Rotation(17)).Mul(scene.Scaling(1.3, 1.1))},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 120, Y: 100, W: 90, H: 60}, Color: red},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPopClip},
	}
	return s
}

// TranslatedScenes are the reference scene moved by translations, by
// whole pixels and between them (not by halves: the centers of pixels
// would fall on the seam of a conic gradient, which renderers round
// apart), which renderers fold into the geometry
// of its fills, shadows, images and (by whole pixels) glyphs, its clips
// and effects keeping theirs (scene.TranslationFolder).
func TranslatedScenes() []*scene.Scene {
	scene.FoldTranslations() // as package ui does
	var ss []*scene.Scene
	for _, m := range []scene.Affine{scene.Translation(12, 7), scene.Translation(-6.25, 4.25)} {
		s := Scene()
		s.Clear = scene.Color{R: 100, G: 120, B: 160, A: 80}
		for i := range s.Ops {
			s.Ops[i].Transform = m
		}
		ss = append(ss, s)
	}
	return ss
}
