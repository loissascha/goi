package goi

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Highlighter caches line-relative Go tokens and carries raw-string and
// block-comment state between lines. Scanned reports work in the last Update.
type Highlighter struct {
	text    string
	lines   []syntaxLine
	spare   []syntaxLine
	spans   []TextSpan
	Scanned int
	theme   Theme
}
type syntaxLine struct {
	text    string
	in, out byte
	tokens  []syntaxToken
}
type syntaxToken struct {
	start, end int
	kind       byte
}

func lexLine(text string, state byte) syntaxLine {
	l := syntaxLine{text: text, in: state}
	for i := 0; i < len(text); {
		a := i
		kind := state
		switch {
		case state != 0:
		case strings.HasPrefix(text[i:], "//"):
			kind = '/'
			i = len(text)
		case strings.HasPrefix(text[i:], "/*"):
			kind = '/'
			state = '/'
			i += 2
		case text[i] == '`':
			kind = '`'
			state = '`'
			i++
		case text[i] == '"' || text[i] == '\'':
			kind = '`'
			i++
			for i < len(text) {
				c := text[i]
				i++
				if c == text[a] {
					break
				}
				if c == '\\' && i < len(text) {
					i++
				}
			}
		default:
			r, n := utf8.DecodeRuneInString(text[i:])
			i += n
			if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
				num := unicode.IsDigit(r)
				for i < len(text) {
					r, n = utf8.DecodeRuneInString(text[i:])
					if !unicode.IsDigit(r) && !unicode.IsLetter(r) && r != '_' && !(num && r == '.') {
						break
					}
					i += n
				}
				if num {
					kind = '0'
				} else {
					switch text[a:i] {
					case "break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var":
						kind = 'k'
					case "nil", "true", "false", "int", "string", "float64", "bool", "error", "byte", "rune":
						kind = '0'
					}
				}
			}
		}
		if state != 0 {
			end := "*/"
			if state == '`' {
				end = "`"
			}
			if j := strings.Index(text[i:], end); j >= 0 {
				i += j + len(end)
				state = 0
			} else {
				i = len(text)
			}
		}
		if kind != 0 {
			l.tokens = append(l.tokens, syntaxToken{a, i, kind})
		}
	}
	l.out = state
	return l
}

// Update returns borrowed spans valid until the next call. Unchanged lines
// are reused when both their input state and source still match.
func (h *Highlighter) Update(text string, t Theme) []TextSpan {
	h.Scanned = 0
	if h.text == text && t == h.theme && len(h.lines) > 0 {
		return h.spans
	}
	old := h.lines
	count := strings.Count(text, "\n") + 1
	next := h.spare
	if cap(next) < count || cap(next) > 4*count {
		next = make([]syntaxLine, count)
	} else {
		next = next[:count]
	}
	delta := len(old) - count
	h.spans = h.spans[:0]
	var state byte
	at := 0
	i := 0
	for s := range strings.SplitSeq(text, "\n") {
		j := i
		if j >= len(old) || old[j].text != s {
			j += delta
		}
		var line syntaxLine
		if j >= 0 && j < len(old) && old[j].in == state && old[j].text == s {
			line = old[j]
			line.text = s
		} else {
			line = lexLine(s, state)
			h.Scanned++
		}
		next[i] = line
		state = line.out
		for _, tok := range line.tokens {
			color := t.Accent
			switch tok.kind {
			case '/':
				color = t.Muted
			case '`':
				color = t.Success
			case '0':
				color = t.Warning
			}
			h.spans = append(h.spans, TextSpan{Start: at + tok.start, End: at + tok.end, Text: color})
		}
		at += len(s) + 1
		i++
	}
	clear(old)
	h.spare = old
	h.lines, h.text, h.theme = next, text, t
	return h.spans
}

// GoHighlight is suitable for RichOptions.Highlight and short snippets.
func GoHighlight(language, source string, t Theme) []TextSpan {
	if language != "go" && language != "golang" {
		return nil
	}
	return new(Highlighter).Update(source, t)
}
