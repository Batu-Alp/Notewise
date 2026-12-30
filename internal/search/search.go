// Package search finds words in notes.
package search

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// excerptRunes is the length of an excerpt, without the ellipses.
const excerptRunes = 160

// Query is a list of folded words that must all be found.
type Query []string

// Parse returns an empty query if the text has no words.
func Parse(text string) Query {
	folded, _ := fold(text)
	return strings.Fields(folded)
}

// Match reports whether every word, or a longer word that starts with it, is in the heading (title and channel) or in
// the text of the note. The excerpt is the line of the text with the most
// words, or "" if only the heading matches.
func (q Query) Match(heading, markdown string) (excerpt string, ok bool) {
	if len(q) == 0 {
		return "", false
	}
	found := make([]bool, len(q))
	mark := func(folded string) (count, first int) {
		first = len(folded)
		for i, word := range q {
			if at := indexWord(folded, word); at >= 0 {
				found[i] = true
				count++
				first = min(first, at)
			}
		}
		return count, first
	}

	folded, _ := fold(heading)
	mark(folded)
	most := 0
	for line := range strings.Lines(body(markdown)) {
		line = plain(line)
		folded, origin := fold(line)
		if count, first := mark(folded); count > most {
			most, excerpt = count, cut([]rune(line), origin[first])
		}
	}
	for _, f := range found {
		if !f {
			return "", false
		}
	}
	return excerpt, true
}

// indexWord finds the first place where a word starts with the given one, so
// that "olay" finds "olaylar" but not "kolay".
func indexWord(text, word string) int {
	first, _ := utf8.DecodeRuneInString(word)
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return -1
		}
		at += from
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		if !isWordRune(first) || !isWordRune(before) {
			return at
		}
		from = at + len(word)
	}
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// fold ignores case, accents and the difference between the Turkish ı and i,
// like fold in web/src/lib/filter.js. origin has the index of the rune that
// each byte of the result comes from.
func fold(text string) (folded string, origin []int) {
	var b strings.Builder
	for i, r := range []rune(text) {
		for _, d := range norm.NFD.String(string(unicode.ToLower(r))) {
			if unicode.Is(unicode.M, d) {
				continue
			}
			if d == 'ı' {
				d = 'i'
			}
			n, _ := b.WriteRune(d)
			for range n {
				origin = append(origin, i)
			}
		}
	}
	return b.String(), origin
}

// body leaves out the title and the source, which every note starts with.
func body(markdown string) string {
	if _, after, ok := strings.Cut(markdown, "\n## "); ok {
		return after
	}
	return markdown
}

var (
	timePattern   = regexp.MustCompile(` ?\(?\[[\d:]+\]\([^)]*\)\)?`)
	linkPattern   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	prefixPattern = regexp.MustCompile(`^\s*(?:#{1,6}|[-*+>]|\d+\.)\s+`)
	markPattern   = regexp.MustCompile("\\*\\*|`")
	tablePattern  = regexp.MustCompile(`\s*\|\s*`)
)

// plain removes the times and the Markdown of a line, so that addresses are
// not searched.
func plain(line string) string {
	line = timePattern.ReplaceAllString(line, "")
	line = linkPattern.ReplaceAllString(line, "$1")
	line = prefixPattern.ReplaceAllString(line, "")
	line = markPattern.ReplaceAllString(line, "")
	if strings.HasPrefix(line, "|") {
		line = tablePattern.ReplaceAllString(strings.Trim(line, "| \r\n"), " · ")
	}
	return strings.TrimSpace(line)
}

// cut shortens a line to the part around a match, at the ends of words.
func cut(line []rune, match int) string {
	if len(line) <= excerptRunes {
		return string(line)
	}
	start := max(0, min(match-excerptRunes/3, len(line)-excerptRunes))
	end := start + excerptRunes
	before, after := "", ""
	if start > 0 {
		before = "…"
		for i := start; i < match; i++ {
			if unicode.IsSpace(line[i]) {
				start = i + 1
				break
			}
		}
	}
	if end < len(line) {
		after = "…"
		for i := end; i > match; i-- {
			if unicode.IsSpace(line[i]) {
				end = i
				break
			}
		}
	}
	return before + strings.TrimSpace(string(line[start:end])) + after
}
