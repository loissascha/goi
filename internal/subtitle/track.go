// Package subtitle parses external timed text into immutable, seekable tracks.
package subtitle

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type cue struct {
	start, end, latestEnd time.Duration
	text                  string
}

type Track struct{ cues []cue }

// At uses half-open cue intervals. The second result is the time until the
// next change, or zero if nothing remains. Never depend on prior playback.
func (t *Track) At(pos time.Duration) (string, time.Duration) {
	if t == nil {
		return "", 0
	}
	i := sort.Search(len(t.cues), func(i int) bool { return t.cues[i].start > pos })
	var next time.Duration
	if i < len(t.cues) {
		next = t.cues[i].start
	}
	first := i
	for first > 0 && t.cues[first-1].latestEnd > pos {
		first--
	}
	var text strings.Builder
	for _, c := range t.cues[first:i] {
		if c.end <= pos {
			continue
		}
		if next == 0 || c.end < next {
			next = c.end
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(c.text)
	}
	return text.String(), max(0, next-pos)
}

var timestamp = regexp.MustCompile(`^(?:(\d{2,}):)?([0-5]\d):([0-5]\d)[.,](\d{3})$`)
var markup = regexp.MustCompile(`(?i)</?(?:b|i|u|s|font|c|v|lang|ruby|rt)(?:[. \t][^>]*)?>|<[\d:.]+>`)

func parseTime(s string) (time.Duration, bool) {
	m := timestamp.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.ParseUint(m[1], 10, 32)
	if h > 99999 {
		return 0, false
	}
	minutes, _ := strconv.Atoi(m[2])
	seconds, _ := strconv.Atoi(m[3])
	ms, _ := strconv.Atoi(m[4])
	return time.Duration(h)*time.Hour + time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second + time.Duration(ms)*time.Millisecond, true
}

// Parse accepts UTF-8 WebVTT and SubRip text. Cue placement and styling are
// ignored; labels and payloads are never interpreted as HTML by the renderer.
func Parse(data []byte) (*Track, error) {
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return nil, errors.New("subtitles: expected UTF-8 text")
	}
	s := strings.TrimPrefix(string(data), "\ufeff")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(s, "\n")
	t := &Track{}
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		block := lines[start:i]
		head := strings.Fields(block[0])[0]
		if head == "WEBVTT" || head == "NOTE" || head == "STYLE" || head == "REGION" {
			continue
		}
		if !strings.Contains(block[0], "-->") {
			block = block[1:]
		}
		bad := fmt.Errorf("subtitles: invalid cue at line %d", start+1)
		if len(block) < 2 {
			return nil, bad
		}
		fields := strings.Fields(block[0])
		if len(fields) < 3 || fields[1] != "-->" {
			return nil, bad
		}
		a, ok := parseTime(fields[0])
		b, valid := parseTime(fields[2])
		if !ok || !valid || b <= a {
			return nil, bad
		}
		body := strings.Join(block[1:], "\n")
		body = html.UnescapeString(markup.ReplaceAllString(body, ""))
		t.cues = append(t.cues, cue{start: a, end: b, text: body})
	}
	if len(t.cues) == 0 {
		return nil, errors.New("subtitles: no cues")
	}
	sort.SliceStable(t.cues, func(i, j int) bool { return t.cues[i].start < t.cues[j].start })
	var latest time.Duration
	for i, c := range t.cues {
		latest = max(latest, c.end)
		t.cues[i].latestEnd = latest
	}
	return t, nil
}
