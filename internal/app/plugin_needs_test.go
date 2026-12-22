package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

var (
	greenNeeds  = &music.Needs{Label: "绿钻", Name: "豪华绿钻", Color: "#31c27c", Plans: []string{"green", "super"}}
	masterNeeds = &music.Needs{Label: "超会", Color: "#f0c36b", Plans: []string{"super"}}
)

// memberSource is a source of three levels, two of them for members, whose
// listener holds plans.
type memberSource struct {
	testmusic.Source
	plans []music.MemberPlan
	none  bool // it tells no memberships
}

func (s *memberSource) Info() music.Info {
	return music.Info{ID: "other", Name: "别的音源", Qualities: []music.Quality{
		{ID: "lo", Label: "低"}, {ID: "hi", Label: "高", Needs: greenNeeds}, {ID: "top", Label: "母带", Needs: masterNeeds}}}
}

func (s *memberSource) Can(what string) bool { return what == "stream" }

func (s *memberSource) Ext() *music.Ext {
	if s.none {
		return &music.Ext{}
	}
	ext := testmusic.Ext()
	ext.Membership = s
	return &ext
}

func (s *memberSource) ImportCookie(context.Context, string) (*music.Account, error) {
	return nil, music.ErrUnsupported
}

func (s *memberSource) Memberships(context.Context) ([]music.MemberPlan, error) { return s.plans, nil }

// A plugin says which membership each of its levels needs, and what the
// listener's are, by IDs of its own: the levels theirs don't reach are
// locked, by the plugin's words for them.
func TestPluginLevelsNeedItsMembership(t *testing.T) {
	freshMain(t)
	src := &memberSource{Source: testmusic.Source{ID: "other"}}
	withSources(t, &neteaseStandIn{}, src)
	a := newTestApp()
	a.settings = defaultSettings()
	locks := func() (out [3]string) {
		for i, l := range a.qualityAction(&music.Track{Source: "other", ID: "1"}).sub[0] {
			out[i] = l.locked
		}
		return out
	}
	if got := locks(); got != [3]string{} {
		t.Errorf("not the main source, whose account is unknown: %q", got)
	}
	id := "other"
	mainSource.Store(&id)
	if got := locks(); got != [3]string{"", "登录并开通豪华绿钻后才能使用", "登录并开通超会后才能使用"} {
		t.Errorf("signed out: %q", got)
	}
	a.profile = &music.Account{ID: "1"}
	if got := locks(); got != [3]string{} {
		t.Errorf("before the plugin said what is held: %q", got)
	}
	for _, tc := range []struct {
		name  string
		plans []music.MemberPlan
		want  [3]string
	}{
		{"none", nil, [3]string{"", "开通豪华绿钻后才能使用", "开通超会后才能使用"}},
		{"绿钻", []music.MemberPlan{{ID: "green", Name: "豪华绿钻"}}, [3]string{"", "", "开通超会后才能使用"}},
		{"超会", []music.MemberPlan{{ID: "super", Name: "超级会员"}}, [3]string{}},
		{"one without an ID", []music.MemberPlan{{Name: "会员"}}, [3]string{}},
	} {
		a.vipKnown, a.vip = true, tc.plans
		if got := locks(); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	a.vip = nil
	a.qualitySources()[0].pick(2)
	if q := a.settings.SourceQuality["other"]; q != "" || a.toast != "开通超会后才能使用" {
		t.Errorf("picked a locked level in the settings: %q, said %q", q, a.toast)
	}
	src.none = true
	a.profile, a.vipKnown = nil, false
	if got := locks(); got != [3]string{} {
		t.Errorf("a plugin that tells no memberships: %q", got)
	}
}

// NetEase's levels need what its plugin says they do, and what they always
// did where a plugin from before says nothing.
func TestNetEaseLevelsNeedWhatItsPluginSays(t *testing.T) {
	freshMain(t)
	withSources(t, &neteaseStandIn{})
	old := levelsOf(music.NetEase)
	if old[2].Needs != nil || old[3].Needs.Label != "VIP" || old[5].Needs.Label != "SVIP" {
		t.Errorf("an older plugin: %+v", old)
	}
	withSources(t, &needyNetEase{})
	now := levelsOf(music.NetEase)
	if now[3].Needs != nil || now[5].Needs != masterNeeds || now[3].Label != "无损（FLAC）" {
		t.Errorf("the plugin's own: %+v", now)
	}
	plans := namedPlans([]music.MemberPlan{{Name: "黑胶SVIP"}, {ID: "x", Name: "黑胶VIP", Color: "#123456"}})
	if p := plans[0]; p.ID != "svip" || p.Color != vinylGold {
		t.Errorf("an older plugin's 黑胶SVIP: %+v", p)
	}
	if p := plans[1]; p.ID != "x" || p.Color != "#123456" {
		t.Errorf("the plugin's own ID and color went: %+v", p)
	}
}

type needyNetEase struct{ neteaseStandIn }

func (s *needyNetEase) Info() music.Info {
	return music.Info{ID: music.NetEase, Name: "网易云音乐", Qualities: []music.Quality{
		{ID: "lossless", Label: "无损"}, {ID: "jymaster", Label: "超清母带", Needs: masterNeeds}}}
}

// The words of a mark read on any color a plugin fills it with.
func TestPlanInkReads(t *testing.T) {
	for _, hex := range []string{vinylBlack, vinylGold, "#31c27c", "#f0c36b", "#ffffff", "#000000", "#e5484d", "#1677ff", "#808080", "#ff00ff", "#767676"} {
		bg := ui.Hex(hex)
		if r := contrast(planInk(bg), bg); r < 4 {
			t.Errorf("%s: contrast %.1f", hex, r)
		}
	}
}
