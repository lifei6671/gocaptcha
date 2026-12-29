package gocaptcha

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math/rand"
	"sync"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestKerningScalesWithSizeAndDPI(t *testing.T) {
	family := NewFontFamily()
	if err := family.AddFont("fonts/actionj.ttf"); err != nil {
		t.Fatal(err)
	}
	f, err := family.Random()
	if err != nil {
		t.Fatal(err)
	}
	// actionj.ttf 的 OY 字距为 -103/1000 em。分别绘制两字，独立指定第二字的偏移。
	for _, tc := range []struct {
		size, dpi float64
		kern      int
	}{{30, 72, -3}, {60, 72, -6}, {30, 144, -6}, {60, 144, -12}} {
		pos := image.Pt(5, 130)
		got := image.NewRGBA(image.Rect(0, 0, 300, 160))
		want := image.NewRGBA(got.Bounds())
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: tc.size, DPI: tc.dpi, Hinting: font.HintingFull})
		if err != nil {
			t.Fatal(err)
		}
		d := font.Drawer{Dst: want, Src: image.Black, Face: face, Dot: fixed.P(pos.X, pos.Y)}
		d.DrawString("O")
		d.Dot.X += fixed.I(tc.kern)
		d.DrawString("Y")
		face.Close()
		renderer := family.newTextRenderer(got, tc.dpi)
		err = renderer.draw(f, tc.size, pos, color.Black, []rune("OY"))
		renderer.close()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%.0fpt at %.0f DPI: expected OY kerning of %dpx", tc.size, tc.dpi, tc.kern)
		}
	}
}

func TestLargeGlyphsMatchOpenTypeWithoutRetainingFaces(t *testing.T) {
	family := NewFontFamily()
	if err := family.AddFontPath("fonts"); err != nil {
		t.Fatal(err)
	}
	if err := family.AddFont("testdata/Hiragino Sans GB.ttc"); err != nil {
		t.Fatal(err)
	}
	fonts, err := family.CachedFonts()
	if err != nil {
		t.Fatal(err)
	}
	got := image.NewNRGBA(image.Rect(7, 9, 280, 200))
	want := image.NewNRGBA(got.Bounds())
	renderer := family.newTextRenderer(got, 300)
	defer renderer.close()
	ink := color.NRGBA{R: 120, B: 68, A: 179}
	for i, f := range fonts {
		size := 48.5 + float64(i)
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 300, Hinting: font.HintingFull})
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range "Wg3 验" {
			clear(got.Pix)
			clear(want.Pix)
			d := font.Drawer{Dst: want, Src: image.NewUniform(ink), Face: face, Dot: fixed.P(-3, 168)}
			d.DrawString(string(ch))
			if err := renderer.draw(f, size, image.Pt(-3, 168), ink, []rune{ch}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("font %d: pixels differ for %q", i, ch)
			}
		}
		face.Close()
	}
	if len(renderer.faces) != 0 {
		t.Fatalf("retained %d large faces during rendering", len(renderer.faces))
	}
}

func TestTextRenderingAtCanvasOrigin(t *testing.T) {
	if err := DefaultFontFamily.AddFontPath("./fonts"); err != nil {
		t.Fatal(err)
	}
	// 每个绘制器独立取随机数，相同种子应使平移前后的相对像素完全一致。
	for _, mode := range []string{"plain", "twist", "noise"} {
		t.Run(mode, func(t *testing.T) {
			render := func(origin image.Point) []byte {
				t.Helper()
				dst := image.NewRGBA(image.Rect(0, 0, 220, 80).Add(origin))
				r := rand.New(rand.NewSource(42))
				var err error
				switch mode {
				case "plain":
					err = (&textDrawer{r: r}).DrawString(dst, "A7b9")
				case "twist":
					err = (&twistTextDrawer{r: r, amplitude: 6, frequency: 0.05}).DrawString(dst, "A7b9")
				case "noise":
					err = (&textNoiseDrawer{r: r}).DrawNoiseWithConfig(dst, NoiseConfig{TextLength: 2})
				}
				if err != nil {
					t.Fatal(err)
				}
				return dst.Pix
			}
			want := render(image.Point{})
			if bytes.Equal(want, make([]byte, len(want))) {
				t.Fatal("empty rendering")
			}
			if !bytes.Equal(render(image.Pt(300, 125)), want) {
				t.Fatal("rendering changed when the canvas origin moved")
			}
		})
	}
}

func TestConcurrentTextRendering(t *testing.T) {
	if err := DefaultFontFamily.AddFontPath("./fonts"); err != nil {
		t.Fatal(err)
	}
	text := NewTextDrawer(DefaultDPI)
	noise := NewTextNoiseDrawer(DefaultDPI)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			img := image.NewRGBA(image.Rect(0, 0, 220, 80))
			if err := text.DrawString(img, "A7b9"); err != nil {
				t.Error(err)
			}
			if err := noise.DrawNoise(img, NoiseDensityHigh); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestFaceReusePreservesPixels(t *testing.T) {
	family := NewFontFamily()
	if err := family.AddFont("fonts/Comismsh.ttf"); err != nil {
		t.Fatal(err)
	}
	f, err := family.Random()
	if err != nil {
		t.Fatal(err)
	}
	render := func(size, dpi float64, s string, ink color.Color) []byte {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, 240, 120))
		renderer := family.newTextRenderer(img, dpi)
		defer renderer.close()
		if err := renderer.draw(f, size, image.Pt(5, 90), ink, []rune(s)); err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	want := render(36, 72, "a7", color.Black)
	key := faceKey{f, 36, 72}
	face := family.faces.idle[key]
	render(36, 72, "W", color.NRGBA{G: 180, A: 120})
	if bytes.Equal(render(36, 144, "a7", color.Black), want) {
		t.Fatal("different DPI produced identical pixels")
	}
	if !bytes.Equal(render(36, 72, "a7", color.Black), want) {
		t.Fatal("reused face changed the rendered pixels")
	}
	if face == nil || family.faces.idle[key] != face {
		t.Fatal("expected the same face to be reused")
	}
	render(maxCachedFacePixels+1, 72, "A", color.Black)
	if len(family.faces.idle) != 2 {
		t.Fatal("oversized face retained")
	}
	for i := range maxCachedFaces + 5 {
		render(10+float64(i)/10, 72, "A", color.Black)
	}
	if len(family.faces.idle) > maxCachedFaces {
		t.Fatal("idle face limit exceeded")
	}
}

func Test_textDrawer_DrawString(t *testing.T) {
	type args struct {
		canvas draw.Image
		text   string
	}
	tests := []struct {
		name    string
		t       *textDrawer
		args    args
		wantErr bool
	}{
		{
			name: "Successful DrawString",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "Hello, World!",
			},
			wantErr: false,
		},
		{
			name: "DrawString with empty text",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "",
			},
			wantErr: true,
		},
		{
			name: "DrawString with nil canvas",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: nil,
				text:   "Hello, World!",
			},
			wantErr: true,
		},
		{
			name: "DrawString with tiny canvas",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 1, 1)),
				text:   "A",
			},
			wantErr: false,
		},
		{
			name: "DrawString with unicode text",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "验证码A",
			},
			wantErr: false,
		},
		{
			name: "DrawString with zero size canvas",
			t:    &textDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 0, 0)),
				text:   "A",
			},
			wantErr: true,
		},
	}
	err := DefaultFontFamily.AddFontPath("./fonts")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.t.DrawString(tt.args.canvas, tt.args.text); (err != nil) != tt.wantErr {
				t.Errorf("textDrawer.DrawString() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_twistTextDrawer_DrawString(t *testing.T) {
	type args struct {
		canvas draw.Image
		text   string
	}
	tests := []struct {
		name    string
		t       *twistTextDrawer
		args    args
		wantErr bool
	}{
		{
			name: "Successful DrawString",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "Hello, World!",
			},
			wantErr: false,
		},
		{
			name: "DrawString with empty text",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "",
			},
			wantErr: true,
		},
		{
			name: "DrawString with nil canvas",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: nil,
				text:   "Hello, World!",
			},
			wantErr: true,
		},
		{
			name: "DrawString with tiny canvas",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 1, 1)),
				text:   "A",
			},
			wantErr: false,
		},
		{
			name: "DrawString with unicode text",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 100, 100)),
				text:   "验证码A",
			},
			wantErr: false,
		},
		{
			name: "DrawString with zero size canvas",
			t:    &twistTextDrawer{r: rand.New(rand.NewSource(1))},
			args: args{
				canvas: image.NewRGBA(image.Rect(0, 0, 0, 0)),
				text:   "A",
			},
			wantErr: true,
		},
	}
	err := DefaultFontFamily.AddFontPath("./fonts")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.t.DrawString(tt.args.canvas, tt.args.text); (err != nil) != tt.wantErr {
				t.Errorf("twistTextDrawer.DrawString() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewTwistTextDrawerWithModes(t *testing.T) {
	err := DefaultFontFamily.AddFontPath("./fonts")
	if err != nil {
		t.Fatal(err)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, 120, 50))
	drawer := NewTwistTextDrawerWithModes(72, 12, 0.05, WaveDistortionVertical)
	if err := drawer.DrawString(canvas, "Captcha"); err != nil {
		t.Fatalf("NewTwistTextDrawerWithModes DrawString() error = %v", err)
	}
}

func TestNewEffectTextDrawer(t *testing.T) {
	err := DefaultFontFamily.AddFontPath("./fonts")
	if err != nil {
		t.Fatal(err)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, 120, 50))
	drawer := NewEffectTextDrawer(
		72,
		NewWaveTextEffect(10, 0.05, WaveDistortionHorizontal),
		NewWaveTextEffect(6, 0.03, WaveDistortionVertical),
	)
	if err := drawer.DrawString(canvas, "Captcha"); err != nil {
		t.Fatalf("NewEffectTextDrawer DrawString() error = %v", err)
	}
}

func TestWaveTextEffect_Apply(t *testing.T) {
	effect := NewWaveTextEffect(10, 0.05, WaveDistortionHorizontal)

	src := image.NewRGBA(image.Rect(0, 0, 20, 20))
	dst := image.NewRGBA(image.Rect(0, 0, 10, 20))

	err := effect.Apply(src, dst)
	if !errors.Is(err, ErrInvalidEffectSize) {
		t.Fatalf("wave effect Apply() error = %v, want %v", err, ErrInvalidEffectSize)
	}
}
