package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/speech"
)

// The fonts on offer that no system has are not in the app's package, tens
// of MB for the few who read in them: they download from a release of the
// app, through the mirrors the models do, the first time one is chosen, and
// at a start that finds one chosen and its files gone, as after updating
// from a version that brought them. Text stays in the default font until
// they are in.
const fontsBase = "https://github.com/nya-owo/cloudy/releases/download/fonts-1/"

// LXGW WenKai (lxgw/LxgwWenKai, OFL 1.1), as its author releases it.
var wenkaiFiles = []speech.GzipFile{
	{Name: "LXGWWenKai-Regular.ttf", URL: fontsBase + "LXGWWenKai-Regular.ttf.gz",
		Size: 25928940, SHA256: "2d73eea94ad808999d90c0000c239a84a33b09d4bc6ab6c5b8bbf1eda8a7fc8b",
		GzSize: 13034309, GzSHA256: "c8d216051db9cf2ccd819ca8dc79154d2398a628e29facf46d356fa524ecb408"},
	{Name: "LXGWWenKai-Medium.ttf", URL: fontsBase + "LXGWWenKai-Medium.ttf.gz",
		Size: 25800076, SHA256: "f4b8a34d1f838fe411540cb7c97b1c384ac9738a876c4104500bc42508b2312a",
		GzSize: 13401962, GzSHA256: "8216af4d33d4bd5ac82ee141cd0204967ae39076251dd9e098b1e3828d003e4e"},
}

// These download a font's file and run what follows on the main thread;
// tests replace them.
var (
	fetchFontFile = speech.FetchGzip
	onMain        = mygo.RunOnMain
)

// readyFonts are the fonts with files that text can be drawn in, by id: a
// family no one has registered would be drawn in the system's fallback.
var readyFonts sync.Map

func fontReady(id string) bool {
	_, ok := readyFonts.Load(id)
	return ok
}

// A fontGet is the download of a font.
type fontGet struct {
	done, total int64
	failed      bool
}

// downloadedFontsDir is where the fonts download to, apart from those the
// listener imports.
func downloadedFontsDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "downloaded-fonts"), nil
}

// loadDownloadedFont has f drawn: from the system, if it is installed
// there, or from its files, downloading them first if they are not here.
func (a *app) loadDownloadedFont(f uiFont) {
	if systemHasFont(f.family) {
		a.fontIsReady(f)
		return
	}
	dir, err := downloadedFontsDir()
	if err != nil {
		log.Printf("font %s: %v", f.id, err)
		return
	}
	if fontFilesIn(dir, f) {
		files, err := readFontFiles(dir, f)
		if err == nil {
			err = registerFontFiles(files)
		}
		if err != nil {
			log.Printf("font %s: %v", f.id, err)
			return
		}
		a.fontIsReady(f)
		return
	}
	a.downloadFont(dir, f)
}

func (a *app) fontIsReady(f uiFont) {
	if a.fontsLoaded == nil {
		a.fontsLoaded = map[string]bool{}
	}
	a.fontsLoaded[f.id] = true
	readyFonts.Store(f.id, true)
	delete(a.fontGets, f.id)
	delete(a.fontsAway, f.id)
}

func systemHasFont(family string) bool {
	for _, f := range ui.FontFamilies() {
		if !f.Registered && strings.EqualFold(f.Name, family) {
			return true
		}
	}
	return false
}

// fontFilesIn reports whether f's files are in dir, whole.
func fontFilesIn(dir string, f uiFont) bool {
	for _, file := range f.files {
		info, err := os.Stat(filepath.Join(dir, file.Name))
		if err != nil || info.Size() != file.Size {
			return false
		}
	}
	return true
}

func readFontFiles(dir string, f uiFont) (files [][]byte, err error) {
	for _, file := range f.files {
		b, err := readFontFile(filepath.Join(dir, file.Name))
		if err != nil {
			return nil, err
		}
		files = append(files, b)
	}
	return files, nil
}

func registerFontFiles(files [][]byte) error {
	for _, b := range files {
		if err := ui.RegisterFont(b, ""); err != nil {
			return err
		}
	}
	return nil
}

// downloadFont downloads f into dir and has it drawn, unless it is on its
// way. What came in before a failure stays for the next try.
func (a *app) downloadFont(dir string, f uiFont) {
	if g := a.fontGets[f.id]; g != nil && !g.failed {
		return
	}
	g := &fontGet{}
	for _, file := range f.files {
		g.total += file.GzSize
	}
	if a.fontGets == nil {
		a.fontGets = map[string]*fontGet{}
	}
	a.fontGets[f.id] = g
	a.toast = "正在下载「" + f.label + "」，完成后自动换上"
	go func() {
		err := os.MkdirAll(dir, 0o755)
		var before, shown int64
		for _, file := range f.files {
			if err != nil {
				break
			}
			err = fetchFontFile(context.Background(), dir, file, func(n int64) {
				if done := before + n; done-shown >= g.total/100 {
					shown = done
					onMain(func() {
						g.done = done
						a.redraw()
					})
				}
			})
			before += file.GzSize
		}
		var files [][]byte
		if err == nil {
			files, err = readFontFiles(dir, f)
		}
		onMain(func() {
			defer a.redraw()
			chosen := slices.Contains(a.fontsChosen(), f.id)
			if err == nil && chosen {
				err = registerFontFiles(files)
			}
			switch {
			case err != nil:
				log.Printf("font %s: %v", f.id, err)
				g.failed = true
				a.toast = "「" + f.label + "」下载失败，请检查网络后重新选择"
			case chosen:
				a.fontIsReady(f)
				a.toast = "已换上「" + f.label + "」"
			default:
				// Another was chosen meanwhile: its files wait on the disk.
				delete(a.fontGets, f.id)
				delete(a.fontsAway, f.id)
			}
		})
	}()
}

// fontNote is what the lists of fonts say after f: how much it downloads,
// how far it is, or that it failed; "" for a font that is here.
func (a *app) fontNote(f uiFont) string {
	if g := a.fontGets[f.id]; g != nil {
		if g.failed {
			return "下载失败"
		}
		return fmt.Sprintf("下载中 %d%%", 100*g.done/max(g.total, 1))
	}
	if !a.fontsAway[f.id] {
		return ""
	}
	var n int64
	for _, file := range f.files {
		n += file.GzSize
	}
	return fmt.Sprintf("需下载 %d MB", (n+1<<19)>>20)
}
