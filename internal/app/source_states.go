package app

import (
	"maps"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// Each source plugin is on, kept only for matching, or off, as the listener
// chose on its page (#655, after Folia's 设置 › 音源):
//
//   - on is a source as it always was;
//   - matching keeps it out of the search, the home page, the login window
//     and what plays, and asks it only for the words of a song of the
//     listener's own that has none (lyric_match.go);
//   - off never runs it: its songs stay in the queue and the playlists, and
//     play again once it is back on.
//
// Neither of the last two is among the sources, so nothing else asks them,
// and a plugin runs only once asked.
type sourceState string

const (
	stateOn       sourceState = ""
	stateMatching sourceState = "matching"
	stateOff      sourceState = "off"
)

// sourceStates are the settings' states, for the plugin workers to read as
// they load a plugin.
var sourceStates atomic.Pointer[map[string]string]

func sourceStateOf(id string) sourceState {
	if m := sourceStates.Load(); m != nil {
		return sourceState((*m)[id])
	}
	return stateOn
}

// canMatch says whether p could find words for a song: it searches, and has
// lyrics to give.
func canMatch(p *plugin.Plugin) bool { return p.Can("search") && p.Can("lyrics") }

func init() {
	music.WhyMissing = func(id string) string {
		// Also called by the workers, so it goes by the version alone.
		if isRelease(appVersion()) && (id == music.NetEase || sourceStateOf(id) == stateOn) {
			return "现在还不能使用"
		}
		switch sourceStateOf(id) {
		case stateOff:
			return "它的插件已停用"
		case stateMatching:
			return "它的插件只用于匹配歌词"
		}
		return ""
	}
}

// publishSourceStates hands the settings' states to the workers, and the
// plugins that find lyrics to what plays.
func (a *app) publishSourceStates() {
	m := maps.Clone(a.settings.SourceStates)
	sourceStates.Store(&m)
	var matchers []*plugin.Plugin
	for id, p := range a.plugins.installed {
		st := sourceStateOf(id)
		if canMatch(p) && (st == stateMatching || st == stateOn && pluginActive(p)) {
			matchers = append(matchers, p)
		}
	}
	// The main source's first, as most songs would be found there, then the others
	// as the plugin list has them.
	slices.SortFunc(matchers, func(x, y *plugin.Plugin) int {
		xn, yn := x.Info().ID == accountSource(), y.Info().ID == accountSource()
		if xn != yn {
			if xn {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Info().ID, y.Info().ID)
	})
	useLyricMatchers(matchers)
	// Once the plugins are known, as at startup, the account follows the
	// main source; the first time, it is yet to load.
	if old := accountSource(); a.settleMainSource() && a.plugins.mainSettled {
		a.mainSourceChanged(old)
	}
	a.plugins.mainSettled = a.plugins.installed != nil
}

// setSourceState switches the source of id to st. The plugin loads again,
// to run as st has it from the start: one turned off stops.
func (a *app) setSourceState(id string, st sourceState) error {
	m := &a.plugins
	p := m.installed[id]
	if p == nil {
		return music.ErrNoSource
	}
	if sourceStateOf(id) == st || st == stateMatching && !canMatch(p) {
		return nil
	}
	if m.busy || m.pending != nil {
		return errPluginBusy
	}
	a.keepSourceState(id, st)
	a.publishSourceStates() // before the worker loads it
	if st != stateOn {
		a.forgetPluginAccount(p)
	}
	return a.pluginJob(func() (func(), error) {
		p.StopAndWait()
		done, err := a.reloadPlugin(id, p.Dir(), nil)
		return func() {
			done()
			a.publishSourceStates()
		}, err
	})
}

// keepSourceState writes st into the settings: on is no entry at all.
func (a *app) keepSourceState(id string, st sourceState) {
	s := &a.settings
	if st == stateOn {
		if _, ok := s.SourceStates[id]; !ok {
			return
		}
		delete(s.SourceStates, id)
	} else {
		if s.SourceStates == nil {
			s.SourceStates = map[string]string{}
		}
		s.SourceStates[id] = string(st)
	}
	a.changed()
}

// sourceStateWords say how a source runs, where it isn't simply on.
func sourceStateWords(st sourceState) string {
	switch st {
	case stateMatching:
		return "只用于匹配歌词"
	case stateOff:
		return "已停用"
	}
	return ""
}
