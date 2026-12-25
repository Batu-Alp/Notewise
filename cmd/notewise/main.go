// Command notewise turns a YouTube link into Markdown notes.
package main

import (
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
	"github.com/Batu-Alp/Notewise/internal/pipeline"
	"github.com/Batu-Alp/Notewise/internal/transcript"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

type options struct {
	link       string
	configPath string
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
	yt := &youtube.Client{Path: cfg.YtDlp.Path, JSRuntime: cfg.YtDlp.JSRuntime}

	meta, err := yt.Metadata(ctx, id)
	if err != nil {
		return err
	}
	length := time.Duration(meta.Duration * float64(time.Second)).Round(time.Second)
	fmt.Printf("%s (%s, %s)\n", meta.Title, meta.Channel, length)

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
	fmt.Printf("Transcript: %d segments from %s (%s)\n", len(tr.Segments), tr.Source, tr.Language)
	return nil
}

func logProgress(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}
