package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/sfnt"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

func syntheticCover(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(30 + x*180/max(1, w)),
				G: uint8(70 + y*110/max(1, h)),
				B: uint8(190 - x*70/max(1, w)),
				A: 255,
			})
		}
	}
	return img
}

func decodeLyricCardPNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if !bytes.HasPrefix(data, pngSig) {
		t.Fatalf("output missing PNG signature: got %x", data[:min(8, len(data))])
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	return img
}

func TestLyricCardRenderThemes(t *testing.T) {
	cover := syntheticCover(240, 240)
	lines := []lyricCardLine{
		{Text: "夜空中最亮的星 能否听清", Translation: "Brightest star in the night sky, can you hear"},
		{Text: "那仰望的人 心底的孤独和叹息", Translation: "The loneliness and sighs of those looking up"},
	}

	themes := []lyricCardTheme{lyricCardLight, lyricCardDark, lyricCardCover}
	rendered := make([][]byte, len(themes))
	corners := make([]color.Color, len(themes))

	for i, theme := range themes {
		data, err := renderLyricCardPNG(lyricCardInput{
			Title:           "夜空中最亮的星",
			Artist:          "逃跑计划",
			Album:           "世界",
			Cover:           cover,
			Lines:           lines,
			ShowTranslation: true,
			Theme:           theme,
		})
		if err != nil {
			t.Fatalf("theme %s render failed: %v", theme, err)
		}
		img := decodeLyricCardPNG(t, data)
		b := img.Bounds()
		if b.Dx() != lyricCardDefaultWidth {
			t.Fatalf("theme %s width = %d, want %d", theme, b.Dx(), lyricCardDefaultWidth)
		}
		if b.Dy() < lyricCardDefaultWidth || b.Dy() > lyricCardMaxHeight {
			t.Fatalf("theme %s height = %d out of range", theme, b.Dy())
		}
		rendered[i] = data
		corners[i] = img.At(4, 4)
	}

	for i := range themes {
		for j := i + 1; j < len(themes); j++ {
			if bytes.Equal(rendered[i], rendered[j]) {
				t.Fatalf("themes %s and %s produced identical PNG bytes", themes[i], themes[j])
			}
			if corners[i] == corners[j] {
				t.Fatalf("themes %s and %s have identical background corner %v", themes[i], themes[j], corners[i])
			}
		}
	}
}

func TestLyricCardRenderNilCover(t *testing.T) {
	for _, theme := range []lyricCardTheme{lyricCardLight, lyricCardDark, lyricCardCover} {
		data, err := renderLyricCardPNG(lyricCardInput{
			Title:  "No Cover Track",
			Artist: "Test Artist",
			Cover:  nil,
			Lines:  []lyricCardLine{{Text: "没有封面也要好好渲染"}},
			Theme:  theme,
		})
		if err != nil {
			t.Fatalf("theme %s with nil cover failed: %v", theme, err)
		}
		img := decodeLyricCardPNG(t, data)
		if img.Bounds().Dx() != lyricCardDefaultWidth {
			t.Fatalf("unexpected width %d", img.Bounds().Dx())
		}
	}
}

func TestLyricCardRenderEmptyAndVeryLongLyrics(t *testing.T) {
	emptyData, err := renderLyricCardPNG(lyricCardInput{
		Title:  "Empty Lyrics",
		Artist: "Artist",
		Theme:  lyricCardLight,
	})
	if err != nil {
		t.Fatalf("empty lyrics failed: %v", err)
	}
	decodeLyricCardPNG(t, emptyData)

	longLines := make([]lyricCardLine, 40)
	for i := range longLines {
		longLines[i] = lyricCardLine{
			Text:        "这是一句非常非常长的测试歌词 Mixed With Long English Words And Supercalifragilisticexpialidocious 用来测试换行和高度限制",
			Translation: "This is a very long translation line intended to stress wrapping and height capping behavior.",
		}
	}
	longData, err := renderLyricCardPNG(lyricCardInput{
		Title:           "超长歌词测试曲目名称非常长非常长非常长",
		Artist:          "测试歌手 A / 测试歌手 B / 测试歌手 C",
		Cover:           syntheticCover(128, 128),
		Lines:           longLines,
		ShowTranslation: true,
		Theme:           lyricCardDark,
	})
	if err != nil {
		t.Fatalf("very long lyrics failed: %v", err)
	}
	img := decodeLyricCardPNG(t, longData)
	if img.Bounds().Dy() > lyricCardMaxHeight {
		t.Fatalf("height %d exceeded max %d", img.Bounds().Dy(), lyricCardMaxHeight)
	}
}

func TestLyricCardRenderTranslationsToggle(t *testing.T) {
	lines := []lyricCardLine{
		{Text: "Line one with translation", Translation: "第一行翻译"},
		{Text: "Line two with translation", Translation: "第二行翻译"},
		{Text: "Line three with translation", Translation: "第三行翻译"},
		{Text: "Line four with translation", Translation: "第四行翻译"},
		{Text: "Line five with translation", Translation: "第五行翻译"},
		{Text: "Line six with translation", Translation: "第六行翻译"},
	}
	withoutData, err := renderLyricCardPNG(lyricCardInput{
		Title: "Song", Artist: "Artist", Lines: lines, ShowTranslation: false, Theme: lyricCardLight,
	})
	if err != nil {
		t.Fatal(err)
	}
	withData, err := renderLyricCardPNG(lyricCardInput{
		Title: "Song", Artist: "Artist", Lines: lines, ShowTranslation: true, Theme: lyricCardLight,
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(withoutData, withData) {
		t.Fatal("expected toggling ShowTranslation to change rendered image")
	}
	hWithout := decodeLyricCardPNG(t, withoutData).Bounds().Dy()
	hWith := decodeLyricCardPNG(t, withData).Bounds().Dy()
	if hWith <= hWithout {
		t.Fatalf("expected height with translations (%d) > without (%d)", hWith, hWithout)
	}
}

func TestLyricCardWrapCJKAndLatin(t *testing.T) {
	face := basicfont.Face7x13
	cases := []struct {
		name     string
		text     string
		maxWidth int
	}{
		{"latin words", "hello world from cloudy lyric share card renderer", 120},
		{"cjk characters", "夜空中最亮的星能否听清那仰望的人", 90},
		{"mixed", "Cloudy 歌词卡片 supports CJK 与 Latin 自动换行", 140},
		{"unbroken token", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 70},
		{"newlines", "first line\nsecond line\r\nthird line", 200},
		{"narrow width", "abc def", 10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := wrapLyricCardText(tc.text, face, tc.maxWidth)
			if len(wrapped) == 0 {
				t.Fatal("expected non-empty wrapped lines")
			}
			for _, line := range wrapped {
				if w := font.MeasureString(face, line).Ceil(); w > tc.maxWidth && len([]rune(line)) > 1 {
					t.Errorf("wrapped line %q width %d > maxWidth %d", line, w, tc.maxWidth)
				}
			}
		})
	}
	if got := wrapLyricCardText("", face, 100); got != nil {
		t.Fatalf("expected nil for empty input, got %v", got)
	}
	if got := wrapLyricCardText("hello world", face, 120); len(got) != 1 || got[0] != "hello world" {
		t.Fatalf("unexpected wrap result: %v", got)
	}
	if got := wrapLyricCardText("alpha beta gamma", face, 80); len(got) < 2 || !strings.HasPrefix(got[0], "alpha") {
		t.Fatalf("expected word-boundary wrap, got %v", got)
	}
}

func TestLyricCardFontFallback(t *testing.T) {
	if f := loadLyricCardFontFromPaths([]string{filepath.Join(t.TempDir(), "missing.ttf")}); f != nil {
		t.Fatalf("expected nil font for missing path, got %v", f)
	}
	orig := lyricCardFontLoader
	lyricCardFontLoader = func() (*sfnt.Font, *sfnt.Font) { return nil, nil }
	t.Cleanup(func() { lyricCardFontLoader = orig })

	data, err := renderLyricCardPNG(lyricCardInput{
		Title:           "Fallback Font Test",
		Artist:          "CI Headless",
		Lines:           []lyricCardLine{{Text: "Graceful fallback works"}},
		ShowTranslation: true,
		Theme:           lyricCardLight,
	})
	if err != nil {
		t.Fatalf("fallback render failed: %v", err)
	}
	decodeLyricCardPNG(t, data)
}

func TestLyricCardSanitizeFilename(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"a<b>c:d\"e/f\\g|h?i*j", "a-b-c-d-e-f-g-h-i-j"},
		{"  ..hello\x00world..  ", "helloworld"},
		{"CON", "_CON"},
		{"nul.txt", "_nul.txt"},
		{"com9", "_com9"},
		{"", "未知歌曲"},
		{"///???***", "未知歌曲"},
		{strings.Repeat("歌", 80), strings.Repeat("歌", 64)},
	}
	for _, tc := range cases {
		got := sanitizeLyricCardFilename(tc.in)
		if got != tc.want {
			t.Errorf("sanitizeLyricCardFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if strings.ContainsAny(got, "<>:\"/\\|?*") {
			t.Errorf("sanitized filename %q still contains forbidden char", got)
		}
	}

	ts := time.Date(2027, 1, 2, 16, 30, 45, 0, time.UTC)
	name := lyricCardFileName("My:Song/Title", ts)
	want := "Cloudy-Lyric-My-Song-Title-20270102-163045.png"
	if name != want {
		t.Fatalf("lyricCardFileName = %q, want %q", name, want)
	}
}

func TestLyricCardSavePNG(t *testing.T) {
	data, err := renderLyricCardPNG(lyricCardInput{
		Title:  "Save/Test:Song",
		Artist: "Cloudy",
		Lines:  []lyricCardLine{{Text: "保存到临时目录"}},
		Theme:  lyricCardCover,
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ts := time.Date(2027, 1, 2, 16, 30, 45, 0, time.UTC)
	path, err := saveLyricCardPNG(dir, "Save/Test:Song", data, ts)
	if err != nil {
		t.Fatalf("saveLyricCardPNG failed: %v", err)
	}
	wantName := "Cloudy-Lyric-Save-Test-Song-20270102-163045.png"
	if filepath.Base(path) != wantName {
		t.Fatalf("saved base = %q, want %q", filepath.Base(path), wantName)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading saved file failed: %v", err)
	}
	if !bytes.Equal(saved, data) {
		t.Fatal("saved PNG bytes do not match rendered PNG bytes")
	}
	decodeLyricCardPNG(t, saved)
}

func TestLyricCardDefaultSelection(t *testing.T) {
	lines := make([]lyrics.Line, 6)
	for i := range lines {
		lines[i] = lyrics.Line{Text: "line"}
	}
	countSelected := func(sel []bool) (n int, first int) {
		first = -1
		for i, on := range sel {
			if on {
				if first < 0 {
					first = i
				}
				n++
			}
		}
		return n, first
	}
	if n, first := countSelected(defaultLyricCardSelection(lines, 0)); n != 4 || first != 0 {
		t.Fatalf("curIdx=0: got count=%d first=%d, want 4,0", n, first)
	}
	if n, first := countSelected(defaultLyricCardSelection(lines, 3)); n != 4 || first != 2 {
		t.Fatalf("curIdx=3: got count=%d first=%d, want 4,2", n, first)
	}
	if n, first := countSelected(defaultLyricCardSelection(lines, 5)); n != 4 || first != 2 {
		t.Fatalf("curIdx=5: got count=%d first=%d, want 4,2", n, first)
	}
	if sel := defaultLyricCardSelection(nil, 0); len(sel) != 0 {
		t.Fatalf("expected empty selection for nil lines, got %v", sel)
	}
}

func TestLyricCardEncodeDIB(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})    // top-left
	img.SetNRGBA(1, 0, color.NRGBA{R: 40, G: 50, B: 60, A: 255})    // top-right
	img.SetNRGBA(0, 1, color.NRGBA{R: 70, G: 80, B: 90, A: 255})    // bottom-left
	img.SetNRGBA(1, 1, color.NRGBA{R: 100, G: 110, B: 120, A: 255}) // bottom-right

	dib, err := encodeLyricCardDIB(img)
	if err != nil {
		t.Fatalf("encodeLyricCardDIB failed: %v", err)
	}
	if want := 40 + 2*2*4; len(dib) != want {
		t.Fatalf("len(dib) = %d, want %d", len(dib), want)
	}
	if size := binary.LittleEndian.Uint32(dib[0:4]); size != 40 {
		t.Fatalf("biSize = %d, want 40", size)
	}
	if w := int32(binary.LittleEndian.Uint32(dib[4:8])); w != 2 {
		t.Fatalf("biWidth = %d, want 2", w)
	}
	if h := int32(binary.LittleEndian.Uint32(dib[8:12])); h != 2 {
		t.Fatalf("biHeight = %d, want 2", h)
	}
	if bpp := binary.LittleEndian.Uint16(dib[14:16]); bpp != 32 {
		t.Fatalf("biBitCount = %d, want 32", bpp)
	}
	if comp := binary.LittleEndian.Uint32(dib[16:20]); comp != 0 {
		t.Fatalf("biCompression = %d, want 0", comp)
	}
	// Bottom-up: first stored pixel is (0,1) = BGRA(90, 80, 70, 255).
	gotBL := dib[40:44]
	if !bytes.Equal(gotBL, []byte{90, 80, 70, 255}) {
		t.Fatalf("bottom-left BGRA = %v, want [90 80 70 255]", gotBL)
	}
	// Last stored pixel is (1,0) = BGRA(60, 50, 40, 255).
	gotTR := dib[52:56]
	if !bytes.Equal(gotTR, []byte{60, 50, 40, 255}) {
		t.Fatalf("top-right BGRA = %v, want [60 50 40 255]", gotTR)
	}
}
