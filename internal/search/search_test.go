package search

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const note = "# Başlık\n\n**Kaynak:** [Kanal](https://www.youtube.com/watch?v=a) (8:42)  \n**Transcript:** whisper (tr)\n\n" +
	"## Özet\nKuyruk işi erteler.\n\n" +
	"## Giriş ([0:42](https://www.youtube.com/watch?v=a&t=42s))\n" +
	"- **Işık** hızı `API` ile ölçülür. ([1:05](https://www.youtube.com/watch?v=a&t=65s))\n" +
	"- Kuyruk ve API birlikte\n" +
	"| Yöntem | Bedeli |\n|---|---|\n| Sıraya koy | Gecikme |\n"

func TestMatch(t *testing.T) {
	for query, want := range map[string]string{
		"ISIK":             "Işık hızı API ile ölçülür.",
		"olculur":          "Işık hızı API ile ölçülür.",
		"ölç":              "Işık hızı API ile ölçülür.",
		"api kuyruk":       "Kuyruk ve API birlikte", // the line with both words
		"kuyruk":           "Kuyruk işi erteler.",    // the first line
		"kanal erteler":    "Kuyruk işi erteler.",    // one word in the heading
		"SİRAYA":           "Sıraya koy · Gecikme",
		"giris":            "Giriş",
		"baslik":           "", // only in the heading
		"o\u0308zet":       "Özet",
		" \t kuyruk  api ": "Kuyruk ve API birlikte",
	} {
		if got, ok := Parse(query).Match("Başlık Kanal", note); !ok || got != want {
			t.Errorf("%q: got %q, %v, want %q", query, got, ok, want)
		}
	}
	// Addresses, the lines about the source and missing words do not match.
	for _, query := range []string{"", "  ", "youtube", "whisper", "kuyruk yok", "**", "uyruk"} {
		if got, ok := Parse(query).Match("Başlık Kanal", note); ok || got != "" {
			t.Errorf("%q: got %q, %v", query, got, ok)
		}
	}
}

func TestIndexWord(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       int
	}{
		{"kolay olaylar", "olay", 6}, {"kolay", "olay", -1}, {"olay", "olay", 0}, {"(olay)", "olay", 1},
		{"dosya.env", ".env", 5}, {"aaa aa", "aa", 0}, {"baa aa", "aa", 4}, {"", "a", -1},
	} {
		if got := indexWord(c.text, c.word); got != c.want {
			t.Errorf("%q in %q: got %d, want %d", c.word, c.text, got, c.want)
		}
	}
}

func TestExcerptOfALongLine(t *testing.T) {
	long := strings.Repeat("önce ", 100) + "iğne" + strings.Repeat(" sonra", 100)
	got, ok := Parse("igne").Match("", "## A\n"+long)
	if !ok || !strings.HasPrefix(got, "…önce ") || !strings.Contains(got, " iğne ") || !strings.HasSuffix(got, " sonra…") {
		t.Errorf("got %q", got)
	}
	if n := utf8.RuneCountInString(got); n > excerptRunes+2 {
		t.Errorf("%d characters", n)
	}
	for _, text := range []string{"iğne" + strings.Repeat(" sonra", 100), strings.Repeat("önce ", 100) + "iğne", strings.Repeat("x", 500) + "-iğne" + strings.Repeat("x", 500)} {
		if got, ok := Parse("igne").Match("", text); !ok || !strings.Contains(got, "iğne") {
			t.Errorf("got %q", got)
		}
	}
}
