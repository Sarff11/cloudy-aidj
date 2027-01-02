package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// lyricCardTheme picks the visual preset for a rendered lyric share card.
type lyricCardTheme int

const (
	lyricCardLight lyricCardTheme = iota // 浅色
	lyricCardDark                        // 深色
	lyricCardCover                       // 封面色
)

var lyricCardThemeLabels = []string{"浅色", "深色", "封面色"}

func (t lyricCardTheme) String() string {
	if int(t) >= 0 && int(t) < len(lyricCardThemeLabels) {
		return lyricCardThemeLabels[t]
	}
	return lyricCardThemeLabels[0]
}

// lyricCardLine is one rendered lyric entry with its optional translation.
type lyricCardLine struct {
	Text        string
	Translation string
}

// lyricCardInput describes the content and styling for renderLyricCardPNG.
type lyricCardInput struct {
	Title           string
	Artist          string
	Album           string
	Cover           image.Image // optional; omitted gracefully when nil
	Lines           []lyricCardLine
	ShowTranslation bool
	Theme           lyricCardTheme
	Width           int // optional; defaults to lyricCardDefaultWidth
}

const (
	lyricCardDefaultWidth = 1080
	lyricCardMinWidth     = 360
	lyricCardMaxWidth     = 1600
	lyricCardMaxHeight    = 4096
	lyricCardMaxSelect    = 12
	lyricCardDefaultPick  = 4
)

// copyLyricCardPNG copies a rendered PNG image to the system clipboard; tests replace it.
var copyLyricCardPNG = copyLyricCardImage

// lyricCardFontLoader returns parsed regular and bold SFNT fonts, or nil to fall back to basicfont.
var lyricCardFontLoader = loadSystemLyricCardFonts

var (
	lyricCardFontOnce sync.Once
	lyricCardRegFont  *sfnt.Font
	lyricCardBoldFont *sfnt.Font
)

func loadSystemLyricCardFonts() (regular, bold *sfnt.Font) {
	lyricCardFontOnce.Do(func() {
		regPaths, boldPaths := lyricCardFontCandidates()
		lyricCardRegFont = loadLyricCardFontFromPaths(regPaths)
		lyricCardBoldFont = loadLyricCardFontFromPaths(boldPaths)
		if lyricCardBoldFont == nil {
			lyricCardBoldFont = lyricCardRegFont
		}
		if lyricCardRegFont == nil {
			lyricCardRegFont = lyricCardBoldFont
		}
	})
	return lyricCardRegFont, lyricCardBoldFont
}

func lyricCardFontCandidates() (regular, bold []string) {
	addDir := func(dir string, regNames, boldNames []string) {
		if dir == "" {
			return
		}
		for _, name := range regNames {
			regular = append(regular, filepath.Join(dir, name))
		}
		for _, name := range boldNames {
			bold = append(bold, filepath.Join(dir, name))
		}
	}

	// 1. Executable-relative fonts directory (portable installs / bundled fonts).
	if exe, err := os.Executable(); err == nil && exe != "" {
		dir := filepath.Join(filepath.Dir(exe), "fonts")
		addDir(dir,
			[]string{"LXGWWenKai-Regular.ttf", "NotoSansSC-Regular.ttf", "NotoSansSC-Regular.otf"},
			[]string{"LXGWWenKai-Medium.ttf", "LXGWWenKai-Bold.ttf", "NotoSansSC-Bold.ttf", "NotoSansSC-Medium.otf"},
		)
	}

	// 2. Standard Cloudy Windows fonts directory.
	if runtime.GOOS == "windows" {
		addDir(`E:\Cloudy\fonts`,
			[]string{"LXGWWenKai-Regular.ttf", "NotoSansSC-Regular.ttf"},
			[]string{"LXGWWenKai-Medium.ttf", "LXGWWenKai-Bold.ttf", "NotoSansSC-Bold.ttf"},
		)
	}

	// 3. OS CJK font fallbacks.
	switch runtime.GOOS {
	case "windows":
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		fontsDir := filepath.Join(winDir, "Fonts")
		addDir(fontsDir,
			[]string{"msyh.ttc", "msyhl.ttc", "Deng.ttf", "simhei.ttf", "simsun.ttc"},
			[]string{"msyhbd.ttc", "msyh.ttc", "Dengb.ttf", "simhei.ttf", "simsun.ttc"},
		)
	case "darwin":
		regular = append(regular,
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/STHeiti Light.ttc",
			"/Library/Fonts/Arial Unicode.ttf",
		)
		bold = append(bold,
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/Library/Fonts/Arial Unicode.ttf",
		)
	default:
		regular = append(regular,
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		)
		bold = append(bold,
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		)
	}
	return regular, bold
}

// loadLyricCardFontFromPaths returns the first parseable SFNT font in paths, or nil.
func loadLyricCardFontFromPaths(paths []string) *sfnt.Font {
	for _, p := range paths {
		if f := parseLyricCardFontFile(p); f != nil {
			return f
		}
	}
	return nil
}

func parseLyricCardFontFile(path string) *sfnt.Font {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".ttc" || ext == ".otc" {
		col, err := opentype.ParseCollection(data)
		if err != nil || col.NumFonts() == 0 {
			return nil
		}
		f, err := col.Font(0)
		if err != nil {
			return nil
		}
		return f
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil
	}
	return f
}

func newLyricCardFace(f *sfnt.Font, size float64) (face font.Face, closeFn func()) {
	if f != nil {
		if of, err := opentype.NewFace(f, &opentype.FaceOptions{
			Size:    size,
			DPI:     72,
			Hinting: font.HintingFull,
		}); err == nil {
			return of, func() { _ = of.Close() }
		}
	}
	return basicfont.Face7x13, func() {}
}

type lyricCardPalette struct {
	bgTop      color.RGBA
	bgBottom   color.RGBA
	cardFill   color.RGBA
	cardBorder color.RGBA
	shadow     color.RGBA
	glow       color.RGBA
	ink        color.RGBA
	muted      color.RGBA
	faint      color.RGBA
	divider    color.RGBA
	accent     color.RGBA
}

func buildLyricCardPalette(theme lyricCardTheme, cover image.Image) lyricCardPalette {
	hasCover := cover != nil && !cover.Bounds().Empty()
	accent := color.RGBA{R: 214, G: 75, B: 69, A: 255}
	if hasCover {
		accent = extractLyricCardAccent(cover)
	}

	switch theme {
	case lyricCardDark:
		glow := liftColor(accent, 0.08)
		glow.A = 78
		return lyricCardPalette{
			bgTop:      color.RGBA{R: 26, G: 27, B: 33, A: 255},
			bgBottom:   color.RGBA{R: 13, G: 14, B: 18, A: 255},
			cardFill:   color.RGBA{R: 32, G: 34, B: 41, A: 240},
			cardBorder: color.RGBA{R: 255, G: 255, B: 255, A: 24},
			shadow:     color.RGBA{R: 0, G: 0, B: 0, A: 110},
			glow:       glow,
			ink:        color.RGBA{R: 245, G: 245, B: 248, A: 255},
			muted:      color.RGBA{R: 205, G: 207, B: 218, A: 255},
			faint:      color.RGBA{R: 146, G: 149, B: 162, A: 255},
			divider:    color.RGBA{R: 255, G: 255, B: 255, A: 26},
			accent:     ensureVisibleAccent(accent, true),
		}
	case lyricCardCover:
		base := color.RGBA{R: 54, G: 66, B: 88, A: 255}
		if hasCover {
			base = clampLuminance(accent, 0.14, 0.40)
		}
		top := mixRGBA(base, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.10)
		bottom := mixRGBA(base, color.RGBA{R: 10, G: 12, B: 18, A: 255}, 0.48)
		glow := liftColor(base, 0.22)
		glow.A = 95
		return lyricCardPalette{
			bgTop:      top,
			bgBottom:   bottom,
			cardFill:   color.RGBA{R: 255, G: 255, B: 255, A: 26},
			cardBorder: color.RGBA{R: 255, G: 255, B: 255, A: 54},
			shadow:     color.RGBA{R: 0, G: 0, B: 0, A: 86},
			glow:       glow,
			ink:        color.RGBA{R: 252, G: 252, B: 255, A: 255},
			muted:      color.RGBA{R: 232, G: 234, B: 242, A: 230},
			faint:      color.RGBA{R: 212, G: 216, B: 228, A: 188},
			divider:    color.RGBA{R: 255, G: 255, B: 255, A: 42},
			accent:     color.RGBA{R: 255, G: 255, B: 255, A: 196},
		}
	default: // lyricCardLight
		glow := mixRGBA(accent, color.RGBA{R: 255, G: 255, B: 255, A: 255}, 0.55)
		glow.A = 64
		return lyricCardPalette{
			bgTop:      color.RGBA{R: 250, G: 248, B: 244, A: 255},
			bgBottom:   color.RGBA{R: 236, G: 232, B: 225, A: 255},
			cardFill:   color.RGBA{R: 255, G: 255, B: 255, A: 250},
			cardBorder: color.RGBA{R: 228, G: 223, B: 216, A: 255},
			shadow:     color.RGBA{R: 32, G: 26, B: 20, A: 34},
			glow:       glow,
			ink:        color.RGBA{R: 28, G: 27, B: 31, A: 255},
			muted:      color.RGBA{R: 102, G: 98, B: 94, A: 255},
			faint:      color.RGBA{R: 148, G: 142, B: 136, A: 255},
			divider:    color.RGBA{R: 228, G: 223, B: 216, A: 255},
			accent:     ensureVisibleAccent(accent, false),
		}
	}
}

func renderLyricCardPNG(in lyricCardInput) ([]byte, error) {
	img, err := renderLyricCardImage(in)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderLyricCardImage(in lyricCardInput) (*image.RGBA, error) {
	w := in.Width
	if w <= 0 {
		w = lyricCardDefaultWidth
	}
	w = max(lyricCardMinWidth, min(lyricCardMaxWidth, w))
	scale := float64(w) / float64(lyricCardDefaultWidth)
	px := func(v float64) int { return int(math.Round(v * scale)) }

	regFont, boldFont := lyricCardFontLoader()
	titleFace, closeTitle := newLyricCardFace(boldFont, 38*scale)
	defer closeTitle()
	artistFace, closeArtist := newLyricCardFace(regFont, 24*scale)
	defer closeArtist()
	lyricFace, closeLyric := newLyricCardFace(boldFont, 40*scale)
	defer closeLyric()
	transFace, closeTrans := newLyricCardFace(regFont, 25*scale)
	defer closeTrans()
	footerFace, closeFooter := newLyricCardFace(regFont, 22*scale)
	defer closeFooter()
	brandFace, closeBrand := newLyricCardFace(boldFont, 23*scale)
	defer closeBrand()

	outerPad := px(68)
	cardPadX := px(64)
	cardPadTop := px(60)
	cardPadBottom := px(52)
	cardRadius := 42 * scale
	cardWidth := w - outerPad*2
	innerW := cardWidth - cardPadX*2

	hasCover := in.Cover != nil && !in.Cover.Bounds().Empty()
	coverSize := px(152)
	coverGap := px(34)

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "未知歌曲"
	}
	artist := strings.TrimSpace(in.Artist)
	if artist == "" {
		artist = "未知歌手"
	}
	album := strings.TrimSpace(in.Album)

	metaMaxW := innerW
	if hasCover {
		metaMaxW = max(px(120), innerW-coverSize-coverGap)
	} else {
		metaMaxW = max(px(120), innerW-px(22))
	}
	titleLines := wrapLyricCardText(title, titleFace, metaMaxW)
	if len(titleLines) > 2 {
		titleLines = titleLines[:2]
		titleLines[1] = truncateWithEllipsis(titleLines[1], titleFace, metaMaxW)
	}
	artistLines := wrapLyricCardText(artist, artistFace, metaMaxW)
	if len(artistLines) > 2 {
		artistLines = artistLines[:2]
		artistLines[1] = truncateWithEllipsis(artistLines[1], artistFace, metaMaxW)
	}
	albumLine := ""
	if album != "" && album != title {
		albumLines := wrapLyricCardText(album, artistFace, metaMaxW)
		if len(albumLines) > 0 {
			albumLine = truncateWithEllipsis(albumLines[0], artistFace, metaMaxW)
		}
	}

	titleLH := max(faceLineHeight(titleFace), px(50))
	artistLH := max(faceLineHeight(artistFace), px(34))
	metaH := len(titleLines)*titleLH + px(10) + len(artistLines)*artistLH
	if albumLine != "" {
		metaH += px(8) + artistLH
	}
	headerH := metaH
	if hasCover && coverSize > headerH {
		headerH = coverSize
	}

	// Prepare lyric entries (skip completely empty entries).
	type wrappedEntry struct {
		text  []string
		trans []string
	}
	lyricLH := max(faceLineHeight(lyricFace), px(60))
	transLH := max(faceLineHeight(transFace), px(38))
	entryGap := px(30)
	transGap := px(10)

	var entries []wrappedEntry
	for _, line := range in.Lines {
		t := strings.TrimSpace(line.Text)
		if t == "" {
			continue
		}
		e := wrappedEntry{text: wrapLyricCardText(t, lyricFace, innerW)}
		if in.ShowTranslation {
			if tr := strings.TrimSpace(line.Translation); tr != "" {
				e.trans = wrapLyricCardText(tr, transFace, innerW)
			}
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		entries = []wrappedEntry{{text: []string{"暂无选中歌词"}}}
	}

	dividerGap := px(42)
	quoteH := px(40)
	footerH := px(58)
	minLyricsH := px(260)

	// Measure lyrics height and cap gracefully to lyricCardMaxHeight.
	maxCanvasH := int(math.Round(float64(lyricCardMaxHeight) * scale))
	if maxCanvasH < px(900) {
		maxCanvasH = px(900)
	}
	fixedH := outerPad*2 + cardPadTop + cardPadBottom + headerH + dividerGap*2 + quoteH + footerH
	maxLyricsH := max(minLyricsH, maxCanvasH-fixedH)

	lyricsH := 0
	var drawnEntries []wrappedEntry
	truncated := false
	for i, e := range entries {
		eh := len(e.text) * lyricLH
		if len(e.trans) > 0 {
			eh += transGap + len(e.trans)*transLH
		}
		add := eh
		if i > 0 {
			add += entryGap
		}
		if len(drawnEntries) > 0 && lyricsH+add > maxLyricsH {
			truncated = true
			break
		}
		lyricsH += add
		drawnEntries = append(drawnEntries, e)
	}
	if truncated && len(drawnEntries) > 0 {
		last := &drawnEntries[len(drawnEntries)-1]
		if len(last.text) > 0 {
			last.text[len(last.text)-1] = truncateWithEllipsis(last.text[len(last.text)-1], lyricFace, innerW)
		}
	}
	contentLyricsH := max(lyricsH, minLyricsH)
	totalH := fixedH + contentLyricsH
	if totalH < w {
		totalH = w
	}

	p := buildLyricCardPalette(in.Theme, in.Cover)
	dst := image.NewRGBA(image.Rect(0, 0, w, totalH))
	drawDiagonalGradient(dst, p.bgTop, p.bgBottom)
	drawSoftGlow(dst, float64(w)*0.18, float64(totalH)*0.14, float64(w)*0.56, p.glow)
	drawSoftGlow(dst, float64(w)*0.86, float64(totalH)*0.82, float64(w)*0.48, p.glow)

	cardRect := image.Rect(outerPad, outerPad, w-outerPad, totalH-outerPad)
	drawSoftShadow(dst, cardRect, cardRadius, 36*scale, px(14), p.shadow)
	fillRoundedRect(dst, cardRect, cardRadius, p.cardFill)
	strokeRoundedRect(dst, cardRect, cardRadius, math.Max(1, scale), p.cardBorder)

	x0 := cardRect.Min.X + cardPadX
	y := cardRect.Min.Y + cardPadTop

	// Header: rounded cover (optional) + song title / artist / album.
	textX := x0
	if hasCover {
		coverRect := image.Rect(x0, y+(headerH-coverSize)/2, x0+coverSize, y+(headerH-coverSize)/2+coverSize)
		drawSoftShadow(dst, coverRect, 22*scale, 18*scale, px(8), color.RGBA{R: 0, G: 0, B: 0, A: 58})
		drawRoundedCover(dst, in.Cover, coverRect, 22*scale)
		textX = x0 + coverSize + coverGap
	} else {
		barW := max(4, px(6))
		barRect := image.Rect(x0, y+px(4), x0+barW, y+headerH-px(4))
		fillRoundedRect(dst, barRect, float64(barW)/2, p.accent)
		textX = x0 + barW + px(16)
	}

	my := y + (headerH-metaH)/2
	for _, tl := range titleLines {
		drawTextLine(dst, titleFace, textX, my+faceAscent(titleFace), tl, p.ink)
		my += titleLH
	}
	my += px(10)
	for _, al := range artistLines {
		drawTextLine(dst, artistFace, textX, my+faceAscent(artistFace), al, p.muted)
		my += artistLH
	}
	if albumLine != "" {
		my += px(8)
		drawTextLine(dst, artistFace, textX, my+faceAscent(artistFace), albumLine, p.faint)
	}

	y += headerH + dividerGap/2
	fillRect(dst, image.Rect(x0, y, x0+innerW, y+max(1, px(1.5))), p.divider)
	y += dividerGap / 2

	// Drawn opening quote mark (avoids missing glyph boxes in fallback fonts).
	drawQuoteMark(dst, x0, y+px(4), scale, p.accent)
	y += quoteH

	// Center lyrics vertically within contentLyricsH when short.
	ly := y + (contentLyricsH-lyricsH)/2
	for i, e := range drawnEntries {
		if i > 0 {
			ly += entryGap
		}
		for _, line := range e.text {
			drawTextLine(dst, lyricFace, x0, ly+faceAscent(lyricFace), line, p.ink)
			ly += lyricLH
		}
		if len(e.trans) > 0 {
			ly += transGap
			for _, tr := range e.trans {
				drawTextLine(dst, transFace, x0, ly+faceAscent(transFace), tr, p.muted)
				ly += transLH
			}
		}
	}

	// Footer divider and subtle "Cloudy" branding.
	fy := cardRect.Max.Y - cardPadBottom - footerH
	fillRect(dst, image.Rect(x0, fy, x0+innerW, fy+max(1, px(1.5))), p.divider)

	midY := fy + footerH/2 + px(8)
	markR := math.Max(6, 11*scale)
	markCX := float64(x0) + markR
	markCY := float64(midY)
	drawBrandDot(dst, markCX, markCY, markR, p.accent, p.cardFill)

	brandX := x0 + int(math.Round(markR*2)) + px(12)
	brandAsc := faceAscent(brandFace)
	brandDesc := faceDescent(brandFace)
	drawTextLine(dst, brandFace, brandX, midY+(brandAsc-brandDesc)/2, "Cloudy", p.muted)

	tag := "歌词卡片"
	if in.Theme == lyricCardCover {
		tag = "Cloudy Lyrics"
	}
	tagW := font.MeasureString(footerFace, tag).Ceil()
	footAsc := faceAscent(footerFace)
	footDesc := faceDescent(footerFace)
	if tagW < innerW-px(120) {
		drawTextLine(dst, footerFace, x0+innerW-tagW, midY+(footAsc-footDesc)/2, tag, p.faint)
	}

	return dst, nil
}

// wrapLyricCardText wraps text to maxWidth pixels using face, preserving
// explicit newlines, breaking Latin on whitespace when possible, and breaking
// CJK or overlong single tokens rune-by-rune so no line overflows maxWidth.
func wrapLyricCardText(text string, face font.Face, maxWidth int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text == "" {
		return nil
	}
	if maxWidth <= 0 {
		maxWidth = 1
	}
	measure := func(s string) int {
		if face == nil {
			return utf8.RuneCountInString(s) * 8
		}
		return font.MeasureString(face, s).Ceil()
	}

	var out []string
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimRight(para, " \t")
		if para == "" {
			continue
		}
		if measure(para) <= maxWidth {
			out = append(out, para)
			continue
		}
		tokens := splitWrapTokens(para)
		cur := ""
		for _, tok := range tokens {
			if tok == "" {
				continue
			}
			cand := cur + tok
			if cur == "" {
				if measure(tok) <= maxWidth {
					cur = tok
					continue
				}
				// Token itself is wider than maxWidth: break by rune.
				for _, r := range tok {
					rs := string(r)
					if cur != "" && measure(cur+rs) > maxWidth {
						out = append(out, strings.TrimRight(cur, " \t"))
						cur = strings.TrimLeft(rs, " \t")
					} else {
						cur += rs
					}
				}
				continue
			}
			if measure(cand) <= maxWidth {
				cur = cand
				continue
			}
			out = append(out, strings.TrimRight(cur, " \t"))
			tok = strings.TrimLeft(tok, " \t")
			if tok == "" {
				cur = ""
				continue
			}
			if measure(tok) <= maxWidth {
				cur = tok
				continue
			}
			cur = ""
			for _, r := range tok {
				rs := string(r)
				if cur != "" && measure(cur+rs) > maxWidth {
					out = append(out, strings.TrimRight(cur, " \t"))
					cur = strings.TrimLeft(rs, " \t")
				} else {
					cur += rs
				}
			}
		}
		if trimmed := strings.TrimRight(cur, " \t"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// splitWrapTokens separates CJK runes (individually breakable), whitespace
// runs, and Latin/symbol runs (kept together until forced to split).
func splitWrapTokens(s string) []string {
	var out []string
	var buf strings.Builder
	mode := 0 // 0 none, 1 space, 2 word
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, buf.String())
			buf.Reset()
		}
		mode = 0
	}
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			if mode != 1 {
				flush()
				mode = 1
			}
			buf.WriteRune(r)
		case isWrapCJK(r):
			flush()
			out = append(out, string(r))
		default:
			if mode != 2 {
				flush()
				mode = 2
			}
			buf.WriteRune(r)
		}
	}
	flush()
	return out
}

func isWrapCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		strings.ContainsRune("，。！？；：、（）【】《》“”‘’—…", r)
}

func truncateWithEllipsis(s string, face font.Face, maxWidth int) string {
	ellipsis := "..."
	if face != nil {
		if _, ok := face.GlyphAdvance('…'); ok {
			ellipsis = "…"
		}
	}
	if font.MeasureString(face, s).Ceil() <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		cand := strings.TrimRight(string(runes), " \t") + ellipsis
		if font.MeasureString(face, cand).Ceil() <= maxWidth {
			return cand
		}
	}
	return ellipsis
}

func faceLineHeight(face font.Face) int {
	m := face.Metrics()
	return (m.Ascent + m.Descent).Ceil()
}

func faceAscent(face font.Face) int {
	return face.Metrics().Ascent.Ceil()
}

func faceDescent(face font.Face) int {
	return face.Metrics().Descent.Ceil()
}

func drawTextLine(dst *image.RGBA, face font.Face, x, baselineY int, text string, c color.RGBA) {
	if text == "" {
		return
	}
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, baselineY),
	}
	d.DrawString(text)
}

func drawDiagonalGradient(dst *image.RGBA, top, bottom color.RGBA) {
	b := dst.Bounds()
	w := float64(max(1, b.Dx()-1))
	h := float64(max(1, b.Dy()-1))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		ty := float64(y-b.Min.Y) / h
		row := y - dst.Rect.Min.Y
		for x := b.Min.X; x < b.Max.X; x++ {
			tx := float64(x-b.Min.X) / w
			t := clampF64(0.75*ty+0.25*tx, 0, 1)
			c := mixRGBA(top, bottom, t)
			off := row*dst.Stride + (x-dst.Rect.Min.X)*4
			dst.Pix[off+0] = c.R
			dst.Pix[off+1] = c.G
			dst.Pix[off+2] = c.B
			dst.Pix[off+3] = 255
		}
	}
}

func drawSoftGlow(dst *image.RGBA, cx, cy, radius float64, c color.RGBA) {
	if radius <= 1 || c.A == 0 {
		return
	}
	b := dst.Bounds()
	x0 := max(b.Min.X, int(math.Floor(cx-radius)))
	x1 := min(b.Max.X, int(math.Ceil(cx+radius)))
	y0 := max(b.Min.Y, int(math.Floor(cy-radius)))
	y1 := min(b.Max.Y, int(math.Ceil(cy+radius)))
	invR := 1.0 / radius
	baseA := float64(c.A) / 255.0
	for y := y0; y < y1; y++ {
		dy := float64(y) - cy
		for x := x0; x < x1; x++ {
			dx := float64(x) - cx
			d := math.Hypot(dx, dy) * invR
			if d >= 1 {
				continue
			}
			f := (1 - d)
			alpha := baseA * f * f
			blendPixel(dst, x, y, c.R, c.G, c.B, alpha)
		}
	}
}

func drawSoftShadow(dst *image.RGBA, r image.Rectangle, radius, spread float64, offsetY int, c color.RGBA) {
	if spread <= 0 || c.A == 0 {
		return
	}
	sr := r.Add(image.Pt(0, offsetY))
	pad := int(math.Ceil(spread))
	b := dst.Bounds().Intersect(image.Rect(sr.Min.X-pad, sr.Min.Y-pad, sr.Max.X+pad, sr.Max.Y+pad))
	baseA := float64(c.A) / 255.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dist := roundedRectSDF(float64(x)+0.5, float64(y)+0.5, sr, radius)
			if dist >= spread {
				continue
			}
			if dist <= 0 {
				blendPixel(dst, x, y, c.R, c.G, c.B, baseA)
				continue
			}
			t := 1 - dist/spread
			blendPixel(dst, x, y, c.R, c.G, c.B, baseA*t*t)
		}
	}
}

func fillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = dst.Bounds().Intersect(r)
	if r.Empty() || c.A == 0 {
		return
	}
	a := float64(c.A) / 255.0
	if c.A == 255 {
		draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			blendPixel(dst, x, y, c.R, c.G, c.B, a)
		}
	}
}

func fillRoundedRect(dst *image.RGBA, r image.Rectangle, radius float64, c color.RGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	b := dst.Bounds().Intersect(r.Inset(-1))
	baseA := float64(c.A) / 255.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dist := roundedRectSDF(float64(x)+0.5, float64(y)+0.5, r, radius)
			cov := clampF64(0.5-dist, 0, 1)
			if cov <= 0 {
				continue
			}
			blendPixel(dst, x, y, c.R, c.G, c.B, baseA*cov)
		}
	}
}

func strokeRoundedRect(dst *image.RGBA, r image.Rectangle, radius, width float64, c color.RGBA) {
	if r.Empty() || c.A == 0 || width <= 0 {
		return
	}
	b := dst.Bounds().Intersect(r.Inset(-int(math.Ceil(width)) - 1))
	half := width * 0.5
	baseA := float64(c.A) / 255.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dist := math.Abs(roundedRectSDF(float64(x)+0.5, float64(y)+0.5, r, radius))
			cov := clampF64(half+0.5-dist, 0, 1)
			if cov <= 0 {
				continue
			}
			blendPixel(dst, x, y, c.R, c.G, c.B, baseA*cov)
		}
	}
}

func drawRoundedCover(dst *image.RGBA, cover image.Image, r image.Rectangle, radius float64) {
	if cover == nil || cover.Bounds().Empty() || r.Empty() {
		return
	}
	// Center-crop cover into a square matching r's aspect ratio.
	sb := cover.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	side := min(sw, sh)
	srcRect := image.Rect(
		sb.Min.X+(sw-side)/2,
		sb.Min.Y+(sh-side)/2,
		sb.Min.X+(sw-side)/2+side,
		sb.Min.Y+(sh-side)/2+side,
	)
	scaled := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), cover, srcRect, xdraw.Src, nil)

	b := dst.Bounds().Intersect(r)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dist := roundedRectSDF(float64(x)+0.5, float64(y)+0.5, r, radius)
			cov := clampF64(0.5-dist, 0, 1)
			if cov <= 0 {
				continue
			}
			off := (y-r.Min.Y)*scaled.Stride + (x-r.Min.X)*4
			sr, sg, sbv, sa := scaled.Pix[off], scaled.Pix[off+1], scaled.Pix[off+2], scaled.Pix[off+3]
			a := (float64(sa) / 255.0) * cov
			if sa > 0 && sa < 255 {
				// scaled is premultiplied RGBA; convert back to straight RGB for blendPixel.
				f := 255.0 / float64(sa)
				sr = uint8(min(255, float64(sr)*f))
				sg = uint8(min(255, float64(sg)*f))
				sbv = uint8(min(255, float64(sbv)*f))
			}
			blendPixel(dst, x, y, sr, sg, sbv, a)
		}
	}
}

// drawQuoteMark draws a crisp minimalist double opening quote using circles and wedges.
func drawQuoteMark(dst *image.RGBA, x, y int, scale float64, c color.RGBA) {
	r := math.Max(3, 6.2*scale)
	gap := r * 3.0
	for i := range 2 {
		cx := float64(x) + r + float64(i)*gap
		cy := float64(y) + r + 8*scale
		// Round bowl
		drawCircle(dst, cx, cy, r, c)
		// Subtle upward stem
		stem := image.Rect(int(math.Round(cx-r)), int(math.Round(cy-r*2.1)), int(math.Round(cx-r*0.25)), int(math.Round(cy)))
		fillRoundedRect(dst, stem, r*0.35, c)
	}
}

func drawBrandDot(dst *image.RGBA, cx, cy, r float64, ring, hole color.RGBA) {
	drawCircle(dst, cx, cy, r, ring)
	drawCircle(dst, cx, cy, r*0.42, hole)
}

func drawCircle(dst *image.RGBA, cx, cy, r float64, c color.RGBA) {
	if r <= 0 || c.A == 0 {
		return
	}
	b := dst.Bounds().Intersect(image.Rect(int(math.Floor(cx-r-1)), int(math.Floor(cy-r-1)), int(math.Ceil(cx+r+1)), int(math.Ceil(cy+r+1))))
	baseA := float64(c.A) / 255.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dist := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) - r
			cov := clampF64(0.5-dist, 0, 1)
			if cov <= 0 {
				continue
			}
			blendPixel(dst, x, y, c.R, c.G, c.B, baseA*cov)
		}
	}
}

func roundedRectSDF(px, py float64, r image.Rectangle, radius float64) float64 {
	cx := float64(r.Min.X+r.Max.X) * 0.5
	cy := float64(r.Min.Y+r.Max.Y) * 0.5
	hx := float64(r.Dx()) * 0.5
	hy := float64(r.Dy()) * 0.5
	rad := clampF64(radius, 0, min(hx, hy))
	dx := math.Abs(px-cx) - (hx - rad)
	dy := math.Abs(py-cy) - (hy - rad)
	outside := math.Hypot(max(dx, 0), max(dy, 0))
	inside := min(max(dx, dy), 0)
	return outside + inside - rad
}

func blendPixel(dst *image.RGBA, x, y int, r, g, b uint8, alpha float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	off := (y-dst.Rect.Min.Y)*dst.Stride + (x-dst.Rect.Min.X)*4
	inv := 1 - alpha
	dst.Pix[off+0] = uint8(float64(r)*alpha + float64(dst.Pix[off+0])*inv + 0.5)
	dst.Pix[off+1] = uint8(float64(g)*alpha + float64(dst.Pix[off+1])*inv + 0.5)
	dst.Pix[off+2] = uint8(float64(b)*alpha + float64(dst.Pix[off+2])*inv + 0.5)
	dst.Pix[off+3] = 255
}

func extractLyricCardAccent(img image.Image) color.RGBA {
	if img == nil || img.Bounds().Empty() {
		return color.RGBA{R: 72, G: 92, B: 124, A: 255}
	}
	const n = 24
	small := image.NewRGBA(image.Rect(0, 0, n, n))
	xdraw.BiLinear.Scale(small, small.Bounds(), img, img.Bounds(), xdraw.Src, nil)

	const buckets = 18
	var weight [buckets]float64
	var sum [buckets][3]float64
	var avg [3]float64
	count := 0
	for i := 0; i < len(small.Pix); i += 4 {
		if small.Pix[i+3] < 32 {
			continue
		}
		r, g, b := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
		avg[0], avg[1], avg[2] = avg[0]+r, avg[1]+g, avg[2]+b
		count++
		h, sat, val := rgbToHSV(r, g, b)
		if sat < 0.16 || val < 0.14 {
			continue
		}
		w := sat * sat * val
		k := int(h/360*buckets) % buckets
		weight[k] += w
		sum[k][0] += r * w
		sum[k][1] += g * w
		sum[k][2] += b * w
	}
	best := 0
	for k := range weight {
		if weight[k] > weight[best] {
			best = k
		}
	}
	if weight[best] >= 1.5 {
		w := weight[best]
		return color.RGBA{
			R: uint8(clampF64(sum[best][0]/w*255, 0, 255) + 0.5),
			G: uint8(clampF64(sum[best][1]/w*255, 0, 255) + 0.5),
			B: uint8(clampF64(sum[best][2]/w*255, 0, 255) + 0.5),
			A: 255,
		}
	}
	if count == 0 {
		return color.RGBA{R: 72, G: 92, B: 124, A: 255}
	}
	return color.RGBA{
		R: uint8(clampF64(avg[0]/float64(count)*255, 0, 255) + 0.5),
		G: uint8(clampF64(avg[1]/float64(count)*255, 0, 255) + 0.5),
		B: uint8(clampF64(avg[2]/float64(count)*255, 0, 255) + 0.5),
		A: 255,
	}
}

func rgbToHSV(r, g, b float64) (h, s, v float64) {
	mx := max(r, g, b)
	mn := min(r, g, b)
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	d := mx - mn
	s = d / mx
	if d == 0 {
		return 0, 0, v
	}
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6) * 60
	case g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func relLuminance(c color.RGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255.0
}

func clampLuminance(c color.RGBA, lo, hi float64) color.RGBA {
	lum := relLuminance(c)
	if lum > hi {
		return mixRGBA(c, color.RGBA{R: 16, G: 18, B: 26, A: 255}, clampF64((lum-hi)/(lum+0.01), 0.18, 0.72))
	}
	if lum < lo {
		return mixRGBA(c, color.RGBA{R: 110, G: 122, B: 148, A: 255}, clampF64((lo-lum)/(lo+0.25), 0.15, 0.55))
	}
	return c
}

func ensureVisibleAccent(c color.RGBA, onDark bool) color.RGBA {
	if onDark {
		return clampLuminance(c, 0.42, 0.85)
	}
	return clampLuminance(c, 0.22, 0.62)
}

func liftColor(c color.RGBA, t float64) color.RGBA {
	return mixRGBA(c, color.RGBA{R: 255, G: 255, B: 255, A: 255}, t)
}

func mixRGBA(a, b color.RGBA, t float64) color.RGBA {
	t = clampF64(t, 0, 1)
	inv := 1 - t
	return color.RGBA{
		R: uint8(float64(a.R)*inv + float64(b.R)*t + 0.5),
		G: uint8(float64(a.G)*inv + float64(b.G)*t + 0.5),
		B: uint8(float64(a.B)*inv + float64(b.B)*t + 0.5),
		A: uint8(float64(a.A)*inv + float64(b.A)*t + 0.5),
	}
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// encodeLyricCardDIB encodes img as a 32-bit BI_RGB bottom-up Windows DIB
// (BITMAPINFOHEADER + BGRA pixels, without the 14-byte BMP file header).
func encodeLyricCardDIB(img image.Image) ([]byte, error) {
	if img == nil || img.Bounds().Empty() {
		return nil, errors.New("图片为空")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)

	const headerSize = 40
	pixelBytes := w * h * 4
	out := make([]byte, headerSize+pixelBytes)
	binary.LittleEndian.PutUint32(out[0:4], headerSize)
	binary.LittleEndian.PutUint32(out[4:8], uint32(int32(w)))
	binary.LittleEndian.PutUint32(out[8:12], uint32(int32(h))) // positive = bottom-up
	binary.LittleEndian.PutUint16(out[12:14], 1)               // biPlanes
	binary.LittleEndian.PutUint16(out[14:16], 32)              // biBitCount
	binary.LittleEndian.PutUint32(out[16:20], 0)               // BI_RGB
	binary.LittleEndian.PutUint32(out[20:24], uint32(pixelBytes))

	dst := headerSize
	for y := h - 1; y >= 0; y-- {
		row := y * nrgba.Stride
		for x := range w {
			off := row + x*4
			out[dst+0] = nrgba.Pix[off+2] // B
			out[dst+1] = nrgba.Pix[off+1] // G
			out[dst+2] = nrgba.Pix[off+0] // R
			out[dst+3] = nrgba.Pix[off+3] // A
			dst += 4
		}
	}
	return out, nil
}

// sanitizeLyricCardFilename cleans a song title for Windows, macOS, and Linux filenames.
func sanitizeLyricCardFilename(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(title) {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		if r == '-' {
			if lastDash {
				continue
			}
			lastDash = true
		} else {
			lastDash = false
		}
		b.WriteRune(r)
	}
	s := strings.Trim(b.String(), " ._-\t")
	if s == "" {
		return "未知歌曲"
	}
	if isWindowsReservedName(s) {
		s = "_" + s
	}
	if utf8.RuneCountInString(s) > 64 {
		runes := []rune(s)
		s = strings.Trim(string(runes[:64]), " ._-\t")
		if s == "" {
			return "未知歌曲"
		}
	}
	return s
}

func isWindowsReservedName(s string) bool {
	base := s
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	upper := strings.ToUpper(strings.TrimSpace(base))
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) {
		d := upper[3]
		return d >= '1' && d <= '9'
	}
	return false
}

func lyricCardFileName(title string, now time.Time) string {
	return fmt.Sprintf("Cloudy-Lyric-%s-%s.png", sanitizeLyricCardFilename(title), now.Format("20060102-150405"))
}

func lyricCardSaveDir() (string, error) {
	if dir, err := mygo.App.Path(mygo.PathPictures); err == nil && dir != "" {
		return dir, nil
	}
	if dir, err := mygo.App.Path(mygo.PathDownloads); err == nil && dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("无法定位图片保存目录")
	}
	for _, sub := range []string{"Pictures", "Downloads"} {
		candidate := filepath.Join(home, sub)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return home, nil
}

func saveLyricCardPNG(dir, title string, pngBytes []byte, now time.Time) (string, error) {
	if len(pngBytes) == 0 {
		return "", errors.New("图片数据为空")
	}
	if dir == "" {
		var err error
		if dir, err = lyricCardSaveDir(); err != nil {
			return "", err
		}
	}
	path := filepath.Join(dir, lyricCardFileName(title, now))
	if err := writeFileAtomic(path, pngBytes, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// filterLyricCardLines drops empty lyric entries so the dialog only shows selectable lines.
func filterLyricCardLines(lines []lyrics.Line) []lyrics.Line {
	out := make([]lyrics.Line, 0, len(lines))
	for _, l := range lines {
		if strings.TrimSpace(l.Text) == "" {
			continue
		}
		out = append(out, l)
	}
	return out
}

// defaultLyricCardSelection pre-selects up to lyricCardDefaultPick lines around curIdx.
func defaultLyricCardSelection(lines []lyrics.Line, curIdx int) []bool {
	sel := make([]bool, len(lines))
	if len(lines) == 0 {
		return sel
	}
	count := min(lyricCardDefaultPick, len(lines))
	if curIdx < 0 {
		curIdx = 0
	}
	if curIdx >= len(lines) {
		curIdx = len(lines) - 1
	}
	start := curIdx - 1
	if start < 0 {
		start = 0
	}
	if start+count > len(lines) {
		start = len(lines) - count
	}
	for i := start; i < start+count; i++ {
		sel[i] = true
	}
	return sel
}

func hasLyricCardTranslation(lines []lyrics.Line) bool {
	for _, l := range lines {
		if strings.TrimSpace(l.Translation) != "" {
			return true
		}
	}
	return false
}
