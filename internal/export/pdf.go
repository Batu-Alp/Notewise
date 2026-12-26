package export

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Batu-Alp/Notewise/internal/process"
	"github.com/Batu-Alp/Notewise/internal/store"
)

//go:embed page.html
var pageSource string

var page = template.Must(template.New("page").Parse(pageSource))

// findEdge looks where Windows installs Edge, which is not on PATH.
func findEdge(configured string) string {
	if configured != "" {
		return find(configured)
	}
	for _, folder := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if folder == "" {
			continue
		}
		if path := find(filepath.Join(folder, "Microsoft", "Edge", "Application", "msedge.exe")); path != "" {
			return path
		}
	}
	return find("msedge")
}

const profilePrefix = "notewise-edge-"

// removeOldProfiles deletes what killed exports have left. A new profile can
// belong to another Notewise that is running.
func removeOldProfiles() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), profilePrefix+"*"))
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.RemoveAll(dir)
		}
	}
}

func (e *Exporter) pdf(ctx context.Context, n store.Note, dir string) ([]byte, error) {
	body := filepath.Join(dir, "body.html")
	if err := e.runPandoc(ctx, n, dir, "--to=html5", "--syntax-highlighting=none", "--wrap=none", "--output="+body); err != nil {
		return nil, err
	}
	content, err := os.ReadFile(body)
	if err != nil {
		return nil, err
	}
	var html bytes.Buffer
	err = page.Execute(&html, map[string]any{
		"Language": n.Language, "Title": n.Video.Title,
		"Body": template.HTML(content), // the filter has removed all HTML of the note
	})
	if err != nil {
		return nil, err
	}
	source, out := filepath.Join(dir, "note.html"), filepath.Join(dir, "note.pdf")
	if err := os.WriteFile(source, html.Bytes(), 0o600); err != nil {
		return nil, err
	}

	// Edge writes hundreds of small files into a new profile. On a hard disk
	// that takes 20 seconds, so the profile goes to the system's folder and not
	// to the data folder.
	profile, err := os.MkdirTemp("", profilePrefix+"*")
	if err != nil {
		return nil, err
	}
	defer removeAll(profile)

	address := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(source), "/")}
	cmd := process.Command(ctx, e.edge,
		"--headless", "--disable-gpu",
		// An empty profile, so that nothing of the user's own browser is used.
		"--user-data-dir="+profile,
		"--no-first-run", "--disable-extensions", "--disable-sync", "--disable-background-networking",
		"--host-resolver-rules=MAP * ~NOTFOUND",
		"--no-pdf-header-footer", "--generate-pdf-document-outline",
		"--print-to-pdf="+out, address.String())
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("edge: %w: %s", err, bytes.TrimSpace(output))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("edge wrote no PDF: %w: %s", err, bytes.TrimSpace(output))
	}
	return data, nil
}
