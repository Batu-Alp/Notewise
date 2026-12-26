package notes

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// timePattern finds [12:34] outside inline code. A link target that the model
// added by mistake is matched too, so that it is replaced.
var timePattern = regexp.MustCompile("`[^`]*`" + `|\[(\d{1,3}(?::\d{2}){1,2})\](?:\([^)\s]*\))?`)

var sectionPattern = regexp.MustCompile(`(?m)^## \[\d{1,3}(?::\d{2}){1,2}\]`)

// headingPattern finds a heading that starts with a time from linkTimes.
var headingPattern = regexp.MustCompile(`^(#{2,6}) (?:(\[[\d:]+\]\([^)]*\))|\(([\d:]+)\)) +(.+)$`)

// render turns the model's text into the final document. It returns how many
// timestamps were removed because they are not in the transcript.
func render(m *youtube.Metadata, t *transcript.Transcript, language, text string) (string, int, error) {
	text = unwrap(text)
	if !sectionPattern.MatchString(text) {
		return "", 0, errors.New("the model did not return timestamped sections")
	}
	body, removed := linkTimes(text, m, knownTimes(m, t))

	l := labelsFor(language)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", transcript.CleanText(m.Title))
	source := transcript.CleanText(m.Title)
	if !m.LocalFile {
		source = fmt.Sprintf("[%s](%s)", transcript.CleanText(m.Channel), youtube.WatchURL(m.ID))
	}
	fmt.Fprintf(&b, "**%s:** %s (%s)  \n", l.source, source, transcript.Clock(int(m.Duration)))
	fmt.Fprintf(&b, "**%s:** %s (%s)\n\n", l.transcript, t.Source, t.Language)
	b.WriteString(body)
	b.WriteString("\n")
	return b.String(), removed, nil
}

// unwrap removes a code fence around the whole answer and a repeated title.
func unwrap(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if first, rest, ok := strings.Cut(text, "\n"); ok && (first == "```markdown" || first == "```md" || first == "```") {
		text = strings.TrimSpace(strings.TrimSuffix(rest, "```"))
	}
	if first, rest, ok := strings.Cut(text, "\n"); ok && strings.HasPrefix(first, "# ") {
		text = strings.TrimSpace(rest)
	}
	return text
}

// knownTimes returns the times, in seconds, that the model sees in the prompt:
// the starts of transcript blocks and of the uploader's chapters.
func knownTimes(m *youtube.Metadata, t *transcript.Transcript) map[int]bool {
	known := map[int]bool{}
	for _, b := range transcript.Blocks(t.Segments, blockSeconds) {
		known[int(b.Start)] = true
	}
	for _, c := range m.Chapters {
		known[int(c.Start)] = true
	}
	return known
}

// linkTimes replaces every [time] with a link into the video, or with (time)
// for a local file. Times that are
// not known were made up and are removed. In headings the time moves behind the
// title: "## Images ([1:05](link))".
func linkTimes(text string, m *youtube.Metadata, known map[int]bool) (string, int) {
	removed := 0
	lines := strings.Split(text, "\n")
	inCode := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		before := removed
		line = timePattern.ReplaceAllStringFunc(line, func(match string) string {
			if match[0] == '`' {
				return match
			}
			clock := timePattern.FindStringSubmatch(match)[1]
			seconds := parseClock(clock)
			if !known[seconds] {
				removed++
				return ""
			}
			if m.LocalFile {
				return "(" + transcript.Clock(seconds) + ")"
			}
			return fmt.Sprintf("[%s](%s)", transcript.Clock(seconds), youtube.TimestampURL(m.ID, seconds))
		})
		if removed > before {
			line = strings.TrimRight(strings.ReplaceAll(line, "##  ", "## "), " ")
		}
		lines[i] = headingPattern.ReplaceAllString(line, "$1 $4 ($2$3)")
	}
	return strings.Join(lines, "\n"), removed
}

func parseClock(clock string) int {
	seconds := 0
	for part := range slices.Values(strings.Split(clock, ":")) {
		n, _ := strconv.Atoi(part)
		seconds = seconds*60 + n
	}
	return seconds
}
