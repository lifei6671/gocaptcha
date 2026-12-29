package gocaptcha

import (
	"image"
	"image/color"
	"image/draw"
	"io"
	"math/rand"
	"sync"
	"testing"
)

var benchmarkFontOnce sync.Once

func ensureBenchmarkFonts(b *testing.B) {
	b.Helper()
	benchmarkFontOnce.Do(func() {
		if err := DefaultFontFamily.AddFontPath("./fonts"); err != nil {
			b.Fatalf("load benchmark fonts: %v", err)
		}
	})
}

func fillBenchmarkPattern(img *image.NRGBA) {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r := uint8((x * 255) / maxInt(1, bounds.Dx()))
			g := uint8((y * 255) / maxInt(1, bounds.Dy()))
			b := uint8((x + y) % 256)
			img.Set(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
}

func BenchmarkGaussianBlur(b *testing.B) {
	drawer := NewGaussianBlur()
	base := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	fillBenchmarkPattern(base)
	canvas := image.NewNRGBA(base.Bounds())

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), base, image.Point{}, draw.Src)
		if err := drawer.DrawBlur(canvas, 7, 1.2); err != nil {
			b.Fatalf("DrawBlur() failed: %v", err)
		}
	}
}

func BenchmarkTextDraw(b *testing.B) {
	ensureBenchmarkFonts(b)
	drawer := NewTextDrawer(DefaultDPI).(*textDrawer)
	drawer.r = rand.New(rand.NewSource(1))
	canvas := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	bg := image.NewUniform(color.NRGBA{R: 245, G: 245, B: 245, A: 255})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), bg, image.Point{}, draw.Src)
		if err := drawer.DrawString(canvas, "ABCD"); err != nil {
			b.Fatalf("DrawString() failed: %v", err)
		}
	}
}

func BenchmarkTwistTextDraw(b *testing.B) {
	ensureBenchmarkFonts(b)
	drawer := NewTwistTextDrawerWithModes(
		DefaultDPI,
		DefaultAmplitude,
		DefaultFrequency,
		WaveDistortionHorizontal,
		WaveDistortionVertical,
		WaveDistortionDual,
	).(*twistTextDrawer)
	drawer.r = rand.New(rand.NewSource(1))
	canvas := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	bg := image.NewUniform(color.NRGBA{R: 245, G: 245, B: 245, A: 255})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), bg, image.Point{}, draw.Src)
		if err := drawer.DrawString(canvas, "ABCD"); err != nil {
			b.Fatalf("DrawString() failed: %v", err)
		}
	}
}

func BenchmarkTextNoiseDraw(b *testing.B) {
	benchmarkTextNoise(b, 220, 80, NoiseConfig{Density: NoiseDensityHigh})
}

// 使用 example 中 ocr-hard 预设的尺寸和文字噪声参数。
func BenchmarkDenseTextNoiseDraw(b *testing.B) {
	benchmarkTextNoise(b, 180, 60, NoiseConfig{
		Density: NoiseDensityHigh, TextDensityDivisor: 16, TextLength: 2, FontSizeJitter: 8,
	})
}

// 每个并发任务使用独立画布和绘制器，共享同一个字体家族。
func BenchmarkLargeTextNoiseParallel(b *testing.B) {
	ensureBenchmarkFonts(b)
	config := NoiseConfig{TextDensityDivisor: 360, TextLength: 2, FontSizeJitter: 8}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		drawer := NewTextNoiseDrawer(300).(*textNoiseDrawer)
		canvas := image.NewNRGBA(image.Rect(0, 0, 540, 180))
		for pb.Next() {
			drawer.r.Seed(2)
			clear(canvas.Pix)
			if err := drawer.DrawNoiseWithConfig(canvas, config); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func benchmarkTextNoise(b *testing.B, width, height int, config NoiseConfig) {
	ensureBenchmarkFonts(b)
	drawer := NewTextNoiseDrawer(DefaultDPI).(*textNoiseDrawer)
	drawer.r = rand.New(rand.NewSource(2))
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
		if err := drawer.DrawNoiseWithConfig(canvas, config); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCaptchaPNG(b *testing.B) {
	ensureBenchmarkFonts(b)
	text := NewTwistTextDrawer(DefaultDPI, DefaultAmplitude, DefaultFrequency).(*twistTextDrawer)
	text.r = rand.New(rand.NewSource(1))
	noise := NewTextNoiseDrawer(DefaultDPI).(*textNoiseDrawer)
	noise.r = rand.New(rand.NewSource(2))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		img := New(220, 80, color.RGBA{245, 245, 245, 255}).
			DrawNoise(NoiseDensityHigh, noise).
			DrawText(text, "A7b9")
		if img.Error != nil {
			b.Fatal(img.Error)
		}
		if err := img.Encode(io.Discard, ImageFormatPng); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPointNoiseDraw(b *testing.B) {
	drawer := NewPointNoiseDrawer()
	canvas := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	bg := image.NewUniform(color.NRGBA{R: 245, G: 245, B: 245, A: 255})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), bg, image.Point{}, draw.Src)
		if err := drawer.DrawNoise(canvas, NoiseDensityHigh); err != nil {
			b.Fatalf("DrawNoise() failed: %v", err)
		}
	}
}

func BenchmarkPoissonNoiseDraw(b *testing.B) {
	drawer := NewPoissonPointNoiseDrawer()
	canvas := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	bg := image.NewUniform(color.NRGBA{R: 245, G: 245, B: 245, A: 255})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), bg, image.Point{}, draw.Src)
		if err := drawer.DrawNoise(canvas, NoiseDensityHigh); err != nil {
			b.Fatalf("DrawNoise() failed: %v", err)
		}
	}
}

func BenchmarkPerlinNoiseDraw(b *testing.B) {
	drawer := NewPerlinNoiseDrawer()
	canvas := image.NewNRGBA(image.Rect(0, 0, 220, 80))
	bg := image.NewUniform(color.NRGBA{R: 245, G: 245, B: 245, A: 255})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		draw.Draw(canvas, canvas.Bounds(), bg, image.Point{}, draw.Src)
		if err := drawer.DrawNoise(canvas, NoiseDensityMedium); err != nil {
			b.Fatalf("DrawNoise() failed: %v", err)
		}
	}
}
