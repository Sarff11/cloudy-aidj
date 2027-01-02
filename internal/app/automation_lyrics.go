package app

import (
	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// automationLyricsInfo goes with the current track on every state poll.
// The listener's shift applies to position_ms, never to the line times.
type automationLyricsInfo struct {
	Status          string `json:"status"`
	Revision        uint64 `json:"revision"`
	HasWordTiming   bool   `json:"has_word_timing"`
	HasTranslation  bool   `json:"has_translation"`
	HasRomanization bool   `json:"has_romanization"`
	OffsetMS        int64  `json:"offset_ms"`
}

type automationLyrics struct {
	Plain bool                  `json:"plain,omitempty"`
	Lines []automationLyricLine `json:"lines"`
}

type automationLyricLine struct {
	StartMS     int64                 `json:"start_ms"`
	EndMS       int64                 `json:"end_ms"`
	Text        string                `json:"text"`
	Translation string                `json:"translation,omitempty"`
	Roman       string                `json:"roman,omitempty"`
	Timed       bool                  `json:"timed"`
	Words       []automationLyricWord `json:"words,omitempty"`
}

type automationLyricWord struct {
	Text    string `json:"text"`
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
}

// automationLyricsInfo scans the lines once when they change. The offset
// can change on its own, so each answer gets its own copy.
func (a *app) automationLyricsInfo(ref music.Ref) *automationLyricsInfo {
	lines, loaded := a.pl.Lyrics()
	offset := a.lyricShift(ref).Milliseconds()
	if !loaded {
		return &automationLyricsInfo{Status: "loading", OffsetMS: offset}
	}
	if rev := a.pl.LyricsRevision(); a.lyricInfo.Revision != rev {
		info := automationLyricsInfo{Revision: rev}
		switch {
		case a.pl.LyricsFailed():
			info.Status = "failed"
		case len(lines) == 0:
			info.Status = "none"
		case pureMusic(lines):
			info.Status = "instrumental"
		default:
			info.Status = "ready"
			for _, l := range lines {
				info.HasWordTiming = info.HasWordTiming || l.Timed && len(l.Words) > 0
				info.HasTranslation = info.HasTranslation || l.Translation != ""
				info.HasRomanization = info.HasRomanization || l.Roman != ""
			}
		}
		a.lyricInfo = info
	}
	info := a.lyricInfo
	info.OffsetMS = offset
	return &info
}

// automationGetLyrics reads the same snapshot as state, even in the tray.
// The lines are the player's, independent of what the view hides.
func (a *app) automationGetLyrics(req automationRequest) (*automationState, error) {
	if _, err := a.automationCurrent(req); err != nil {
		return nil, err
	}
	state := a.automationState()
	var lines []lyrics.Line
	if state.LyricsInfo.Status == "ready" {
		lines, _ = a.pl.Lyrics()
	}
	out := &automationLyrics{Plain: lyrics.IsPlain(lines), Lines: make([]automationLyricLine, len(lines))}
	for i, l := range lines {
		line := automationLyricLine{Text: l.Text, Translation: l.Translation, Roman: l.Roman}
		// Plain text has an internal sentinel time that no song reaches.
		if !out.Plain {
			line.StartMS, line.EndMS = l.At.Milliseconds(), l.End.Milliseconds()
		}
		// SpreadWords also gives line-timed lyrics words, at invented times.
		if l.Timed && len(l.Words) > 0 {
			line.Timed = true
			line.Words = make([]automationLyricWord, len(l.Words))
			for j, w := range l.Words {
				line.Words[j] = automationLyricWord{Text: w.Text, StartMS: w.Start.Milliseconds(), EndMS: w.End.Milliseconds()}
			}
		}
		out.Lines[i] = line
	}
	state.Lyrics = out
	return &state, nil
}
