package gocaptcha

import (
	"image"
	"image/draw"
	"slices"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// 一次绘制复用字形查询缓冲区，只有大字号才分配光栅化缓冲区和掩码。
type glyphBuffer struct {
	buf  sfnt.Buffer
	rast vector.Rasterizer
	mask image.Alpha
}

// drawLarge 用 x/image 的底层接口逐字绘制，避免为每种字体和字号保留大块缓冲区。
func (g *glyphBuffer) drawLarge(
	dst draw.Image, src *image.Uniform, f *opentype.Font,
	id sfnt.GlyphIndex, ppem fixed.Int26_6, dot fixed.Point26_6,
) (fixed.Int26_6, error) {
	advance, err := f.GlyphAdvance(&g.buf, id, ppem, font.HintingFull)
	if err != nil {
		return 0, err
	}
	path, err := f.LoadGlyph(&g.buf, id, ppem, nil)
	if err != nil {
		return 0, err
	}
	b := path.Bounds().Add(dot)
	rect := image.Rect(b.Min.X.Floor(), b.Min.Y.Floor(), b.Max.X.Ceil(), b.Max.Y.Ceil())
	if !rect.Overlaps(dst.Bounds()) {
		return advance, nil
	}

	// 将轮廓平移到掩码原点，保留亚像素坐标。裁切交给 DrawMask。
	offset := dot.Sub(fixed.P(rect.Min.X, rect.Min.Y))
	point := func(p fixed.Point26_6) (float32, float32) {
		return float32(p.X+offset.X) / 64, float32(p.Y+offset.Y) / 64
	}
	g.rast.Reset(rect.Dx(), rect.Dy())
	for _, seg := range path {
		x, y := point(seg.Args[0])
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			g.rast.MoveTo(x, y)
		case sfnt.SegmentOpLineTo:
			g.rast.LineTo(x, y)
		case sfnt.SegmentOpQuadTo:
			x1, y1 := point(seg.Args[1])
			g.rast.QuadTo(x, y, x1, y1)
		case sfnt.SegmentOpCubeTo:
			x1, y1 := point(seg.Args[1])
			x2, y2 := point(seg.Args[2])
			g.rast.CubeTo(x, y, x1, y1, x2, y2)
		}
	}
	n := rect.Dx() * rect.Dy()
	g.mask.Pix = slices.Grow(g.mask.Pix[:0], n)[:n]
	g.mask.Rect = g.rast.Bounds()
	g.mask.Stride = rect.Dx()
	g.rast.DrawOp = draw.Src
	g.rast.Draw(&g.mask, g.mask.Rect, image.Opaque, image.Point{})
	draw.DrawMask(dst, rect, src, image.Point{}, &g.mask, image.Point{}, draw.Over)
	return advance, nil
}
