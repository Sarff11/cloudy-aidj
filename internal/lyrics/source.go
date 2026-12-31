package lyrics

import (
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// FromSource makes the lines to show from a source's lyrics: its timed
// lines where it has some, each word on its own time where it gives them,
// else its LRC; with the translation and the romanization of each.
func FromSource(l *music.Lyrics) []Line {
	if l == nil {
		return nil
	}
	// A plugin that shifts a song's lyrics may put the first before its start.
	ms := func(n int64) time.Duration { return time.Duration(max(n, 0)) * time.Millisecond }
	var lines []Line
	for _, s := range l.Lines {
		line := Line{At: ms(s.Start), End: ms(s.End), Text: s.Text, Translation: s.Translation}
		if len(s.Words) > 0 {
			line.Timed = true
			for _, w := range s.Words {
				line.Words = append(line.Words, Word{Text: w.Text, Start: ms(w.Start), End: ms(w.End)})
			}
		} else {
			line.Words = SpreadWords(line.Text, line.At, line.End)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = Build(l.LRC, l.Translation, "")
	}
	return AddRoman(lines, l.Roman)
}
