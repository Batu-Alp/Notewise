package export

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Batu-Alp/Notewise/internal/process"
	"github.com/Batu-Alp/Notewise/internal/store"
)

//go:embed safe.lua
var safeFilter []byte

func (e *Exporter) word(ctx context.Context, n store.Note, dir string) ([]byte, error) {
	out := filepath.Join(dir, "note.docx")
	if err := e.runPandoc(ctx, n, dir, "--to=docx", "--output="+out); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

// runPandoc converts the Markdown of a note. The sandbox keeps Pandoc from
// reading other files and from the network.
func (e *Exporter) runPandoc(ctx context.Context, n store.Note, dir string, args ...string) error {
	filter := filepath.Join(dir, "safe.lua")
	if err := os.WriteFile(filter, safeFilter, 0o600); err != nil {
		return err
	}
	args = append([]string{
		"--sandbox", "--from=commonmark+pipe_tables+strikeout",
		"--lua-filter=" + filter, "--metadata=lang:" + n.Language,
	}, args...)
	cmd := process.Command(ctx, e.pandoc, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(n.Markdown)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pandoc: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return nil
}
