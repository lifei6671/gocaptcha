package gocaptcha

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/opentype"
)

func TestBundledFontGlyphs(t *testing.T) {
	paths, err := filepath.Glob("fonts/*.ttf")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no bundled fonts found: %v", err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			family := NewFontFamily()
			if err := family.AddFont(path); err != nil {
				t.Fatal(err)
			}
			if err := family.SetFontWeight(path, 2); err != nil {
				t.Fatal(err)
			}
			fonts, err := family.CachedFonts()
			if err != nil || len(fonts) != 1 {
				t.Fatalf("CachedFonts returned %d fonts, err %v", len(fonts), err)
			}
			f := fonts[0]
			weighted, err := family.WeightedCachedFonts()
			if err != nil || len(weighted) != 2 || weighted[0] != f || weighted[1] != f {
				t.Fatalf("expected two references to the cached font, err %v", err)
			}
			checkGlyphs(t, family, f, TextCharacters)
		})
	}
}

func TestFontFamilyCollection(t *testing.T) {
	family := NewFontFamily()
	if err := family.AddFont("./testdata/Hiragino Sans GB.ttc"); err != nil {
		t.Fatal(err)
	}
	f, err := family.Random()
	if err != nil {
		t.Fatal(err)
	}
	checkGlyphs(t, family, f, []rune("验证码"))
}

func checkGlyphs(t *testing.T, family *FontFamily, f *opentype.Font, chars []rune) {
	t.Helper()
	dst := image.NewAlpha(image.Rect(0, 0, 144, 144))
	empty := make([]byte, len(dst.Pix))
	renderer := family.newTextRenderer(dst, DefaultDPI)
	defer renderer.close()
	for _, r := range chars {
		if id, err := f.GlyphIndex(nil, r); err != nil || id == 0 {
			t.Fatalf("missing glyph %q, err %v", r, err)
		}
		clear(dst.Pix)
		if err := renderer.draw(f, 36, image.Pt(48, 80), color.Black, []rune{r}); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(dst.Pix, empty) {
			t.Fatalf("glyph %q rendered empty", r)
		}
	}
}

func TestWeightedFontsOrderAndFallback(t *testing.T) {
	family := NewFontFamily()
	const a, b = "fonts/3Dumb.ttf", "fonts/Comismsh.ttf"
	for _, path := range []string{a, b} {
		if err := family.AddFont(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := family.SetFallbackFonts(b); err != nil {
		t.Fatal(err)
	}
	if err := family.SetFontWeight(a, maxFontWeightMultiplier+1); err != nil {
		t.Fatal(err)
	}
	registered, err := family.CachedFonts()
	if err != nil {
		t.Fatal(err)
	}
	weighted, err := family.WeightedCachedFonts()
	if err != nil || len(weighted) != maxFontWeightMultiplier+1 || weighted[0] != registered[0] || weighted[len(weighted)-1] != registered[1] {
		t.Fatalf("unexpected font order or weight limit, err %v", err)
	}
	weighted[0] = nil
	if err := family.SetFontWeight(a, 1); err != nil {
		t.Fatal(err)
	}
	weighted, err = family.WeightedCachedFonts()
	if err != nil || len(weighted) != 2 || weighted[0] != registered[0] || weighted[1] != registered[1] {
		t.Fatalf("unexpected snapshot after weight change, err %v", err)
	}

	missing := NewFontFamily()
	missing.fonts = []string{"absent.ttf", "absent-fallback.ttf"}
	if err := missing.SetFallbackFonts(missing.fonts[1]); err != nil {
		t.Fatal(err)
	}
	_, err = missing.WeightedCachedFonts()
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != missing.fonts[1] {
		t.Fatalf("expected first fallback error, got %v", err)
	}
}

func invalidFontCollection(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "truncated.ttc")
	if err := os.WriteFile(path, []byte("ttcf"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFontFamily_Random(t *testing.T) {
	type args struct {
	}
	fontFamily := NewFontFamily()
	tests := []struct {
		name     string
		t        *FontFamily
		args     args
		fn       func(*FontFamily) error
		wantErr  bool
		wantFont bool
	}{
		{
			name: "test1",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				return nil
			},
			wantErr:  true,
			wantFont: false,
		},
		{
			name: "test2",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				family.fonts = append(family.fonts, invalidFontCollection(t))
				return nil
			},
			wantErr:  true,
			wantFont: false,
		},
		{
			name: "test3",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				family.fonts = []string{"./fonts/3Dumb.ttf"}
				return nil
			},
			wantErr:  false,
			wantFont: true,
		},
		{
			name: "test4",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				return family.AddFont("./fonts/3Dumb.ttf")
			},
			wantErr:  false,
			wantFont: true,
		},
		{
			name: "test5",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				return family.AddFont("./fonts/Comismsh.ttf")
			},
			wantErr:  false,
			wantFont: true,
		},
		{
			name: "test6",
			t:    fontFamily,
			args: args{},
			fn: func(family *FontFamily) error {
				return family.AddFont("./testdata/Hiragino Sans GB.ttc")
			},
			wantErr:  false,
			wantFont: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = tt.fn(tt.t)

			if font, err := tt.t.Random(); (font == nil) == tt.wantFont || (err != nil) != tt.wantErr {
				t.Errorf("FontFamily.Random() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSetFonts(t *testing.T) {
	type args struct {
		fonts []string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "test1",
			args: args{
				fonts: []string{"./fonts/3Dumb.ttf"},
			},
			wantErr: false,
		},
		{
			name: "test2",
			args: args{
				fonts: []string{invalidFontCollection(t)},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := SetFonts(tt.args.fonts...); (err != nil) != tt.wantErr {
				t.Errorf("SetFonts() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFontFamily_AddFontPath(t *testing.T) {
	type args struct {
		dirPath string
	}
	fontFamily := NewFontFamily()
	tests := []struct {
		name    string
		t       *FontFamily
		args    args
		wantErr bool
	}{
		{
			name:    "test1",
			t:       fontFamily,
			args:    args{dirPath: "./fonts"},
			wantErr: false,
		},
		{
			name:    "test2",
			t:       fontFamily,
			args:    args{dirPath: "./testdata/not_exist"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.t.AddFontPath(tt.args.dirPath); (err != nil) != tt.wantErr {
				t.Errorf("FontFamily.AddFontPath() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFontFamily_SetFontWeight(t *testing.T) {
	family := NewFontFamily()
	if err := family.AddFont("./fonts/3Dumb.ttf"); err != nil {
		t.Fatal(err)
	}

	if err := family.SetFontWeight("./fonts/3Dumb.ttf", 5); err != nil {
		t.Fatalf("SetFontWeight() error = %v", err)
	}
	if err := family.SetFontWeight("./fonts/not-exist.ttf", 2); err == nil {
		t.Fatal("SetFontWeight() expected error for missing font")
	}
	if err := family.SetFontWeight("./fonts/3Dumb.ttf", 0); err == nil {
		t.Fatal("SetFontWeight() expected error for non-positive weight")
	}
}

func TestFontFamily_RandomWithFallback(t *testing.T) {
	family := NewFontFamily()
	family.fonts = []string{"./testdata/not-exist.ttf", "./fonts/3Dumb.ttf"}
	family.weights["./testdata/not-exist.ttf"] = 100
	family.weights["./fonts/3Dumb.ttf"] = 1
	if err := family.SetFallbackFonts("./fonts/3Dumb.ttf"); err != nil {
		t.Fatalf("SetFallbackFonts() error = %v", err)
	}

	fontFace, err := family.RandomWithFallback()
	if err != nil {
		t.Fatalf("RandomWithFallback() error = %v", err)
	}
	if fontFace == nil {
		t.Fatal("RandomWithFallback() returned nil font")
	}
}
