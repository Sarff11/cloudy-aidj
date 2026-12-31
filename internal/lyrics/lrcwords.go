package lyrics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Word-timed lyrics in a file of the listener's: enhanced LRC, as karaoke
// apps write it, each word after the time it is sung,
//
//	[00:12.00]<00:12.00>Why <00:12.40>do <00:12.80>the <00:13.10>stars<00:14.00>
//
// a time with nothing after it ending the word before; the same with every
// time in the line's own brackets,
//
//	[00:12.00]Why [00:12.40]do [00:12.80]the [00:13.10]stars[00:14.00]
//
// or NetEase's own
// word-timed lyrics (parseYRC), as saved from it. Lines with no word times
// read as LRC's do.

var lrcWordTime = regexp.MustCompile(`<(\d+):(\d+)(?:[.:](\d+))?>`)

// hasYRC reports whether text holds NetEase's word-timed lyrics.
func hasYRC(text string) bool {
	for _, raw := range strings.Split(text, "\n") {
		if yrcLine.MatchString(strings.TrimSpace(raw)) && yrcWord.MatchString(raw) {
			return true
		}
	}
	return false
}

// parseWordLRC reads the LRC of a file, enhanced or not: lines whose words
// carry times of their own are word-timed; the others share their time
// evenly, as LRC's do. A bilingual file's translation, at the same time as
// its line, goes with it (foldSameTime).
func parseWordLRC(text string) []Line {
	var out []tagged
	for _, raw := range strings.Split(text, "\n") {
		times := lrcTime.FindAllStringSubmatchIndex(raw, -1)
		if len(times) == 0 {
			continue
		}
		if l, ok := bracketWords(raw, times); ok {
			out = append(out, tagged{l.At, l})
			continue
		}
		body := raw[times[len(times)-1][1]:]
		for _, m := range times {
			at := clockAt(raw, m)
			l := Line{At: at}
			marks := lrcWordTime.FindAllStringSubmatchIndex(body, -1)
			if len(marks) == 0 {
				l.Text = strings.TrimSpace(body)
				out = append(out, tagged{at, l})
				continue
			}
			l.setWords(body, marks)
			out = append(out, tagged{at, l})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	lines := foldSameTime(out)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	for i := range lines {
		l := &lines[i]
		end := l.At + 6*time.Second
		if l.End > l.At {
			end = l.End
		}
		if i+1 < len(lines) {
			end = min(end, lines[i+1].At)
		}
		if !l.Timed {
			l.End = end
			l.Words = SpreadWords(l.Text, l.At, end)
			continue
		}
		// The last word, with no time after it, ends with the line.
		if n := len(l.Words); l.Words[n-1].End == 0 {
			l.Words[n-1].End = max(end, l.Words[n-1].Start)
		}
		l.End = l.Words[len(l.Words)-1].End
	}
	return lines
}

// bracketWords reads a line whose times stand between its words. ok is false
// for one whose times all come before the text, sung at each of them. A
// single text between two times, as a translation is written, is a line that
// says when it ends, not a word.
func bracketWords(raw string, times [][]int) (l Line, ok bool) {
	texts, last := 0, 0
	for k, m := range times {
		end := len(raw)
		if k+1 < len(times) {
			end = times[k+1][0]
		}
		if strings.TrimSpace(raw[m[1]:end]) != "" {
			texts, last = texts+1, k
		}
	}
	switch {
	case texts == 0 || texts == 1 && last == len(times)-1:
		return Line{}, false
	case texts == 1:
		return Line{
			At:   clockAt(raw, times[last]),
			End:  clockAt(raw, times[last+1]),
			Text: strings.TrimSpace(raw[times[last][1]:times[last+1][0]]),
		}, true
	}
	l.At = clockAt(raw, times[0])
	l.setWords(raw[times[0][0]:], lrcTime.FindAllStringSubmatchIndex(raw[times[0][0]:], -1))
	return l, true
}

// setWords gives l the words of body, each sung from the mark before it to
// the next one. Text before the first is sung from the line's start.
func (l *Line) setWords(body string, marks [][]int) {
	var all []Word
	if lead := body[:marks[0][0]]; strings.TrimSpace(lead) != "" {
		all = append(all, Word{Text: lead, Start: l.At})
	}
	for k, mk := range marks {
		start := clockAt(body, mk)
		if n := len(all); n > 0 && all[n-1].End == 0 {
			all[n-1].End = start
		}
		end := len(body)
		if k+1 < len(marks) {
			end = marks[k+1][0]
		}
		if word := body[mk[1]:end]; word != "" {
			all = append(all, Word{Text: word, Start: start})
		}
	}
	// Spaces between words go with the word before, as parseYRC has them.
	for _, w := range all {
		if strings.TrimSpace(w.Text) == "" {
			if n := len(l.Words); n > 0 {
				l.Words[n-1].Text += " "
			}
			continue
		}
		l.Words = append(l.Words, w)
	}
	for _, w := range l.Words {
		l.Text += w.Text
	}
	l.Text = strings.TrimSpace(l.Text)
	if len(l.Words) > 0 {
		l.Timed = true
		l.At = min(l.At, l.Words[0].Start)
	}
}

// tagged is a line with the time in brackets before it, which the line's
// first word may be sung ahead of.
type tagged struct {
	at time.Duration
	Line
}

// foldSameTime drops the empty lines, and folds the lines of a bilingual
// file that share a time into one, as LDDC and the like write them:
//
//	[01:44.32]出会った
//	[01:44.32]从相遇那一刻起
//
// The one with word times, else the first, is the line; where there are
// three, a Latin one under a line of another script is how it reads; the
// next is its translation. Only where most times have more than one line:
// a duet's two voices at once, in a file of one language, stay two lines.
// in is in the order of the times.
func foldSameTime(in []tagged) []Line {
	var groups [][]Line
	shared := 0
	for i, t := range in {
		if t.Text == "" {
			continue
		}
		if n := len(groups); n > 0 && i > 0 && in[i-1].at == t.at && in[i-1].Text != "" {
			groups[n-1] = append(groups[n-1], t.Line)
			if len(groups[n-1]) == 2 {
				shared++
			}
			continue
		}
		groups = append(groups, []Line{t.Line})
	}
	fold := shared*2 >= len(groups)
	var out []Line
	for _, g := range groups {
		if !fold || len(g) == 1 {
			out = append(out, g...)
			continue
		}
		first := 0
		for k, l := range g {
			if l.Timed {
				first = k
				break
			}
		}
		line := g[first]
		reads := len(g) > 2 && !latinOnly(line.Text)
		var more []Line
		for k, l := range g {
			switch {
			case k == first:
			case reads && line.Roman == "" && latinOnly(l.Text):
				line.Roman = l.Text
			case line.Translation == "":
				line.Translation = l.Text
			default:
				more = append(more, l)
			}
		}
		out = append(append(out, line), more...)
	}
	return out
}

// latinOnly reports whether the letters of s, of which there is one at
// least, are all Latin.
func latinOnly(s string) bool {
	letters := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if !unicode.Is(unicode.Latin, r) {
				return false
			}
			letters = true
		}
	}
	return letters
}

// clockAt returns the time of match m of lrcTime or lrcWordTime in s.
func clockAt(s string, m []int) time.Duration {
	min, _ := strconv.Atoi(s[m[2]:m[3]])
	sec, _ := strconv.Atoi(s[m[4]:m[5]])
	var frac time.Duration
	if m[6] >= 0 {
		f := s[m[6]:m[7]]
		n, _ := strconv.Atoi(f)
		frac = time.Duration(n) * time.Second
		for range len(f) {
			frac /= 10
		}
	}
	return time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + frac
}
