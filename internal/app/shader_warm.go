package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui/shader"
)

// A shader takes Direct3D's compiler a third of a second and more the
// first time after an update, and what draws first with it waits for that:
// the cover opening into Now Playing stood still. The code is kept on disk
// after, but reading the shader's Go source takes milliseconds of the
// frame still. So warmShaders has those the app draws with everywhere ready
// before they are needed, one at a time, once the first page is up.
const (
	warmDelay = 3 * time.Second
	warmGap   = 150 * time.Millisecond
)

// sceneWarm has the shaders of the backdrops made ready off the main thread,
// which draws a scene only once they are (sceneReady): drawn before, each
// held the window still until it was compiled, ten of them for seconds on the
// first visit to 播放页 in the settings after an update (#732). Main thread
// only.
type sceneWarm struct {
	ready map[string]bool // the scenes that can be drawn, by id
	asked map[string]bool // those ready, being made so, or in next
	next  []string        // those to make ready, in order
	busy  int             // how many are being made ready
}

// sceneWorkers is how many scenes are made ready at once: compiling all of
// them on every core left none for the window.
const sceneWorkers = 2

// shaders are what draws the scene.
func (sc *backdropScene) shaders() []func() *shader.Shader {
	if sc.shader == nil {
		return []func() *shader.Shader{fogShader}
	}
	all := []func() *shader.Shader{sc.shader}
	if sc.latent {
		all = append(all, latentMeshShader)
	}
	if sc.over != nil {
		all = append(all, sc.over)
	}
	if sc.stars > 0 {
		all = append(all, starsOverShader)
	}
	return all
}

// sceneKey is id as sceneWarm keeps it: a scene's, or the cover's backdrop's.
func sceneKey(id string) string {
	if id == coverScene {
		return id
	}
	return backdropSceneOf(id).id
}

// sceneReady reports whether the scene of id can be drawn without waiting
// for its shaders. One that can't is made ready, and the app redraws then.
func (a *app) sceneReady(id string) bool {
	id = sceneKey(id)
	if a.win == nil || a.scenes.ready[id] {
		return true
	}
	a.warmScene(id)
	return false
}

// sceneReadyFirst is sceneReady for the scene chosen, which comes before the
// others still to be made ready.
func (a *app) sceneReadyFirst(id string) bool {
	if a.sceneReady(id) {
		return true
	}
	w := &a.scenes
	id = sceneKey(id)
	if i := slices.Index(w.next, id); i > 0 {
		w.next = slices.Insert(slices.Delete(w.next, i, i+1), 0, id)
	}
	return false
}

// warmScenes has all backdrops made ready, for their pictures in the
// settings.
func (a *app) warmScenes() {
	if a.win == nil {
		return
	}
	a.warmScene(coverScene)
	for i := range backdropScenes {
		a.warmScene(backdropScenes[i].id)
	}
}

// warmScene has the scene of id made ready, once.
func (a *app) warmScene(id string) {
	w := &a.scenes
	if w.asked[id] {
		return
	}
	if w.asked == nil {
		w.asked, w.ready = map[string]bool{}, map[string]bool{}
	}
	w.asked[id] = true
	w.next = append(w.next, id)
	a.warmNext()
}

// warmNext starts on the scenes to come, as many at once as may be.
func (a *app) warmNext() {
	w := &a.scenes
	for w.busy < sceneWorkers && len(w.next) > 0 {
		id := w.next[0]
		w.next = w.next[1:]
		w.busy++
		shaders := []func() *shader.Shader{coverShader}
		if id != coverScene {
			shaders = backdropSceneOf(id).shaders()
		}
		go func() {
			for _, sh := range shaders {
				sh().Wait()
			}
			a.post(func() {
				w.ready[id] = true
				w.busy--
				a.warmNext()
			})
		}()
	}
}

func (a *app) warmShaders() {
	all := []func() *shader.Shader{sweepShader, glareShader, barGlassShader, originalGlassShader, revealShader, nEdgeShader, burnShader, burnLightShader, wallSoftenShader, topVeilBlurShader}
	go func() {
		time.Sleep(warmDelay)
		a.post(func() {
			a.flatSoon = true
			a.readMaterial()
		})
		for _, sh := range all {
			sh().Wait()
			time.Sleep(warmGap)
		}
		a.post(func() {
			if a.settings.coverBack() != "" {
				a.warmScene(coverScene)
			}
			a.warmScene(backdropSceneOf(a.settings.FogStyle).id)
		})
	}()
}
