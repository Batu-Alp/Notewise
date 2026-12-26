package export

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/store"
)

const sample = `# Işık hızı

Costs $5 or $10. <script>alert(1)</script>

<iframe src="https://example.com"></iframe>

## Kuyruk ([0:42](https://www.youtube.com/watch?v=a&t=42s))
- ![picture](https://example.com/a.png) and [bad](file:///C:/x)

| Yöntem | Bedeli |
|---|---|
| ` + "`queue`" + ` | az |
`

func newExporter(t *testing.T) *Exporter {
	t.Helper()
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("Pandoc is not on PATH")
	}
	return New(config.Default().Export, t.TempDir())
}

func TestWord(t *testing.T) {
	e := newExporter(t)
	data, err := e.File(t.Context(), store.Note{Markdown: sample, Language: "tr"}, Word)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		content, _ := io.ReadAll(f)
		return string(content)
	}
	document := read("word/document.xml")
	for _, want := range []string{"Işık hızı", "$5 or $10", "&lt;script&gt;", "&lt;iframe", "picture", "bad", "<w:tbl>", `w:val="Heading2"`} {
		if !strings.Contains(document, want) {
			t.Errorf("the document lacks %q", want)
		}
	}
	links := read("word/_rels/document.xml.rels")
	if !strings.Contains(links, "https://www.youtube.com/watch?v=a&amp;t=42s") || strings.Contains(links, "file:") || strings.Contains(links, "example.com") {
		t.Errorf("links: %s", links)
	}
	if left, _ := os.ReadDir(e.tempDir); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestPDF(t *testing.T) {
	e := newExporter(t)
	if e.edge == "" {
		t.Skip("Microsoft Edge is not installed")
	}
	data, err := e.File(t.Context(), store.Note{Markdown: sample, Language: "tr"}, PDF)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data, []byte("https://www.youtube.com/watch?v=a&t=42s")) {
		t.Errorf("got %d bytes without the link", len(data))
	}
	if left, _ := os.ReadDir(e.tempDir); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestMissingPandoc(t *testing.T) {
	e := New(config.Export{Pandoc: "no-such-program"}, t.TempDir())
	if len(e.Formats()) != 0 {
		t.Errorf("formats = %v", e.Formats())
	}
	if _, err := e.File(t.Context(), store.Note{}, Word); !errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v", err)
	}
}

func TestBaseName(t *testing.T) {
	for title, want := range map[string]string{
		"API'ler: ışık/hızı? #1 [HD]": "API'ler ışık hızı 1 HD",
		"..\\..\\x":                   "x",
		"  a\u202e\x00  b. ":          "a b",
		"":                            "notes",
		"???":                         "notes",
		"CON":                         "CON_",
		"nul.txt":                     "nul_txt_",
		strings.Repeat("ş", 150):      strings.Repeat("ş", 100),
	} {
		if got := BaseName(store.Note{Video: store.Video{Title: title}}); got != want {
			t.Errorf("BaseName(%q) = %q, want %q", title, got, want)
		}
	}
}
