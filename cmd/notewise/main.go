// Command notewise turns a YouTube link or a video file into Markdown notes.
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
	"syscall"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/pipeline"
	"github.com/Batu-Alp/Notewise/internal/process"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

type options struct {
	link       string
	configPath string
	language   string // empty uses the settings file
	detail     string // empty uses the settings file
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := process.StopChildrenOnExit(); err != nil {
		logProgress("Warning: %v", err)
	}
	if err := start(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func start(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "serve" {
		opts, err := parseServeArgs(args[1:], os.Stderr)
		if err != nil {
			return err
		}
		return serve(ctx, opts)
	}
	opts, err := parseArgs(args, os.Stderr)
	if err != nil {
		return err
	}
	return run(ctx, opts)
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
		fmt.Fprintln(output, "Usage: notewise [options] <YouTube link or video file>")
		fmt.Fprintln(output, "       notewise serve [-config file] [-open=false]")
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
		return opts, errors.New("give exactly one YouTube link or video file (use -h for help)")
	}
	opts.link = links[0]
	return opts, nil
}

func run(ctx context.Context, opts options) error {
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return err
	}
	req, err := newRequest(opts, cfg)
	if err != nil {
		return err
	}
	a, err := openApp(ctx, cfg)
	if err != nil {
		return err
	}
	defer a.Close()
	// Check the model settings first. Transcription can take a long time.
	if a.problem != nil {
		return a.problem
	}

	started := time.Now()
	logProgress("Writing %s notes in %q with %s", req.Detail, req.Language, cfg.LLM.Model)
	note, err := a.pipeline.Process(ctx, req, printStage())
	if err != nil {
		return err
	}
	logProgress("Tokens: %d in, %d out. Estimated cost: $%.4f", note.InputTokens, note.OutputTokens, note.CostUSD)
	logProgress("Time: %s", time.Since(started).Round(time.Second))
	fmt.Println(note.Path)
	return nil
}

// newRequest accepts a YouTube link or the path of a video file.
func newRequest(opts options, cfg config.Config) (pipeline.Request, error) {
	var req pipeline.Request
	var err error
	if req.Language, err = notes.ParseLanguage(cmp.Or(opts.language, cfg.Notes.Language)); err != nil {
		return req, err
	}
	if req.Detail, err = notes.ParseDetail(cmp.Or(opts.detail, cfg.Notes.Detail)); err != nil {
		return req, err
	}
	if info, statErr := os.Stat(opts.link); statErr == nil && info.Mode().IsRegular() {
		req.File, req.Name = opts.link, filepath.Base(opts.link)
		req.VideoID, err = pipeline.FileID(opts.link)
		return req, err
	}
	req.VideoID, err = youtube.ParseLink(opts.link)
	return req, err
}

var stageText = map[store.Stage]string{
	store.StageWaiting:      "Waiting for another Notewise run to finish",
	store.StageMetadata:     "Reading the video's details",
	store.StageSubtitles:    "Downloading subtitles",
	store.StageAudio:        "Downloading audio",
	store.StageLoadingModel: "Loading Whisper (the first load can take over 5 minutes)",
	store.StageWriting:      "Writing the notes",
}

// printStage prints each stage once and every tenth percent of a transcription.
func printStage() pipeline.Report {
	next := 0
	return func(stage store.Stage, percent *int) {
		if percent == nil {
			logProgress("%s", stageText[stage])
		} else if *percent >= next {
			logProgress("Transcribing: %d%%", *percent)
			next = *percent/10*10 + 10
		}
	}
}

func logProgress(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}
