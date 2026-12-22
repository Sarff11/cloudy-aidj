package ui

import (
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/l10n"
)

// Locale returns the language the app shows (mygo.App.Locale), a BCP 47
// tag such as "en" or "zh-Hans", for what the view says in it. Text is in
// it unless an element says otherwise (Element.Lang). A frame follows its
// changes, as App.SetLocale makes them.
func (c *context) Locale() string { return c.rt.lang }

// Region returns the user's regional formats (mygo.App.Region): the
// locale of the formats, the first day of the week and the hour cycle,
// which dates and times follow. A frame follows their changes.
func (c *context) Region() i18n.Region { return c.rt.host.region() }

// texts returns MyGo's own strings (internal/l10n) in the language the
// window shows, which an app changes with keys "mygo.<key>" of its
// catalogs. Saying one again allocates nothing.
func (c *context) texts() l10n.Messages { return l10n.In(c.rt.lang) }

// fmtKey is a string the controls format, by locale, kind and value.
type fmtKey struct {
	locale string
	kind   uint8
	v      int64
}

// The kinds of fmtKey.
const (
	fmtColorValue uint8 = iota // a color picker's saturation*1000+brightness, in percents
	fmtColorName               // the name of a color picker's swatch v
)

// formatted returns the string of key, formatting it with make once: the
// controls write the same numbers frame after frame.
func (c *context) formatted(key fmtKey, make func() string) string {
	rt := c.rt
	if s, ok := rt.fmtCache[key]; ok {
		return s
	}
	if rt.fmtCache == nil || len(rt.fmtCache) >= 1024 {
		rt.fmtCache = map[fmtKey]string{}
	}
	s := make()
	rt.fmtCache[key] = s
	return s
}
