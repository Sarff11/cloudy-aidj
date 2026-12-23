package app

import (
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

// warmScenes has the shaders of all backdrops ready, for their pictures in
// the settings.
func (a *app) warmScenes() {
	if a.win == nil || a.scenesWarm {
		return
	}
	a.scenesWarm = true
	go func() {
		latentMeshShader()
		starsOverShader()
		for i := range backdropScenes {
			for _, sh := range []func() *shader.Shader{backdropScenes[i].shader, backdropScenes[i].over} {
				if sh != nil {
					sh()
				}
			}
		}
	}()
}

func (a *app) warmShaders() {
	all := []func() *shader.Shader{sweepShader, glareShader, barGlassShader, revealShader, nEdgeShader, burnShader, burnLightShader}
	if sc := backdropSceneOf(a.settings.FogStyle); sc.shader == nil {
		all = append(all, fogShader)
	} else {
		all = append(all, sc.shader)
		if sc.latent {
			all = append(all, latentMeshShader)
		}
		if sc.over != nil {
			all = append(all, sc.over)
		}
		if sc.stars > 0 {
			all = append(all, starsOverShader)
		}
	}
	go func() {
		time.Sleep(warmDelay)
		a.post(func() {
			a.flatSoon = true
			a.readMaterial()
		})
		for _, sh := range all {
			sh()
			time.Sleep(warmGap)
		}
	}()
}
