// Command notewise turns a YouTube link into Markdown notes.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/pipeline"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

type options struct {
	link       string
	configPath string
	language   string // empty uses the settings file
	detail     string // empty uses the settings file
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	opts, err := parseArgs(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		err = run(ctx, opts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// parseArgs accepts options before or after the link.
func parseArgs(args []string, output io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("notewise", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.configPath, "config", "config.json", "settings `file`")
	flags.StringVar(&opts.language, "lang", "", "note language `code`, such as tr or en (default from the settings file)")
	flags.StringVar(&opts.detail, "detail", "", "detail `level`: short, normal or detailed (default from the settings file)")
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: notewise [options] <YouTube link>")
		flags.PrintDefaults()
	}

	var links []string
	for {
		if err := flags.Parse(args); err != nil {
			return opts, err
		}
		if flags.NArg() == 0 {
			break
		}
		links = append(links, flags.Arg(0))
		args = flags.Args()[1:]
	}
	if len(links) != 1 {
		return opts, errors.New("give exactly one YouTube link (use -h for help)")
	}
	opts.link = links[0]
	return opts, nil
}

func run(ctx context.Context, opts options) error {
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return err
	}
	id, err := youtube.ParseLink(opts.link)
	if err != nil {
		return err
	}
	language, err := notes.ParseLanguage(cmp.Or(opts.language, cfg.Notes.Language))
	if err != nil {
		return err
	}
	detail, err := notes.ParseDetail(cmp.Or(opts.detail, cfg.Notes.Detail))
	if err != nil {
		return err
	}
	// Check the model settings first. Transcription can take a long time.
	budget, err := newBudget(cfg)
	if err != nil {
		return err
	}

	started := time.Now()
	yt := &youtube.Client{Path: cfg.YtDlp.Path, JSRuntime: cfg.YtDlp.JSRuntime}

	meta, err := yt.Metadata(ctx, id)
	if err != nil {
		return err
	}
	length := time.Duration(meta.Duration * float64(time.Second)).Round(time.Second)
	logProgress("%s (%s, %s)", meta.Title, meta.Channel, length)

	p := &pipeline.Pipeline{
		Downloader: yt,
		Transcriber: &whisper.Runner{
			Python:      cfg.Whisper.Python,
			Model:       cfg.Whisper.Model,
			Device:      cfg.Whisper.Device,
			ComputeType: cfg.Whisper.ComputeType,
			CacheDir:    cfg.Whisper.CacheDir,
		},
		Transcripts: transcript.Store{Dir: filepath.Join(cfg.DataDir, "transcripts")},
		TempDir:     filepath.Join(cfg.DataDir, "tmp"),
		Log:         logProgress,
	}
	tr, err := p.Transcript(ctx, meta)
	if err != nil {
		return err
	}
	transcribed := time.Now()

	logProgress("Writing %s notes in %q with %s", detail, language, cfg.LLM.Model)
	n, call, err := notes.Write(ctx, budget, meta, tr, language, detail)
	if call.InputTokens > 0 {
		logProgress("Tokens: %d in, %d out. Estimated cost: $%.4f", call.InputTokens, call.OutputTokens, call.CostUSD)
	}
	if err != nil {
		return err
	}
	if n.RemovedTimes > 0 {
		logProgress("Removed %d timestamps that are not in the transcript", n.RemovedTimes)
	}
	path, err := notes.Save(filepath.Join(cfg.DataDir, "notes"), n, meta.Title, language, detail)
	if err != nil {
		return err
	}
	logProgress("Time: %s for the transcript, %s for the notes",
		transcribed.Sub(started).Round(time.Second), time.Since(transcribed).Round(time.Second))
	fmt.Println(path)
	return nil
}

func newBudget(cfg config.Config) (*llm.Budget, error) {
	budget := &llm.Budget{
		LimitUSD: cfg.LLM.MonthlyLimitUSD,
		LogPath:  filepath.Join(cfg.DataDir, "usage.jsonl"),
		Now:      time.Now,
	}
	switch cfg.LLM.Provider {
	case "claude":
		price, err := llm.ClaudePrice(cfg.LLM.Model)
		if err != nil {
			return nil, err
		}
		key, err := config.LoadAPIKey(".env")
		if err != nil {
			return nil, err
		}
		budget.Price = price
		budget.Client = llm.NewClaude(key, cfg.LLM.Model, cfg.LLM.Effort)
	case "ollama":
		budget.Client = &llm.Ollama{
			BaseURL: cfg.LLM.Ollama.URL, ModelName: cfg.LLM.Model, ContextTokens: cfg.LLM.Ollama.ContextTokens,
		}
	default:
		return nil, fmt.Errorf("unknown llm.provider %q: use claude or ollama", cfg.LLM.Provider)
	}
	return budget, nil
}

func logProgress(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}
