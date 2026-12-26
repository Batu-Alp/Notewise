package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/export"
	"github.com/Batu-Alp/Notewise/internal/jobs"
	"github.com/Batu-Alp/Notewise/internal/notes"
	"github.com/Batu-Alp/Notewise/internal/pipeline"
	"github.com/Batu-Alp/Notewise/internal/process"
	"github.com/Batu-Alp/Notewise/internal/server"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/youtube"
	webui "github.com/Batu-Alp/Notewise/web"
)

type serveOptions struct {
	configPath string
	open       bool
}

func parseServeArgs(args []string, output io.Writer) (serveOptions, error) {
	var opts serveOptions
	flags := flag.NewFlagSet("notewise serve", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.configPath, "config", "config.json", "settings `file`")
	flags.BoolVar(&opts.open, "open", true, "open the web interface in the browser")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return opts, nil
}

// serve runs the API and the web interface until ctx ends.
func serve(ctx context.Context, opts serveOptions) error {
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return err
	}
	// Take the port first. A second server must fail here, before it marks the
	// jobs of the first one as interrupted.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port)))
	if err != nil {
		return fmt.Errorf("start the server (is Notewise already running?): %w", err)
	}
	defer listener.Close()
	return serveOn(ctx, cfg, listener, func(url string) {
		if !opts.open {
			return
		}
		if err := process.OpenBrowser(url); err != nil {
			logProgress("Open the address above in your browser. It could not be opened automatically: %v", err)
		}
	})
}

// serveOn calls started with the address once requests are answered.
func serveOn(ctx context.Context, cfg config.Config, listener net.Listener, started func(url string)) error {
	a, err := openApp(ctx, cfg)
	if err != nil {
		return err
	}
	defer a.Close()

	settings := server.Settings{
		Language: cfg.Notes.Language, Detail: cfg.Notes.Detail,
		Provider: cfg.LLM.Provider, Model: cfg.LLM.Model,
		Ready: a.problem == nil, MonthlyLimitUSD: cfg.LLM.MonthlyLimitUSD,
	}
	if a.problem != nil {
		settings.Problem = a.problem.Error()
		logProgress("Notes cannot be written yet: %v", a.problem)
	}
	uploads := filepath.Join(cfg.DataDir, "tmp", "uploads")
	manager := jobs.New(a.Store, processor{a}, uploads, slog.Default())
	web := &http.Server{
		Handler: server.New(server.Options{
			Jobs: manager, Store: a.Store, Settings: settings, UploadDir: uploads, Web: webui.Handler(),
			FetchThumbnail: youtube.Thumbnail, ThumbnailDir: filepath.Join(cfg.DataDir, "thumbnails"),
			Export: export.New(cfg.Export, filepath.Join(cfg.DataDir, "tmp")),
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// A failing web server also has to stop the worker.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	worker := make(chan struct{})
	go func() {
		defer close(worker)
		manager.Run(ctx)
	}()
	served := make(chan error, 1)
	go func() {
		served <- web.Serve(listener)
		stop()
	}()
	url := "http://" + listener.Addr().String()
	logProgress("Notewise is running on %s. Press Ctrl+C to stop.", url)
	go started(url)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if web.Shutdown(shutdownCtx) != nil {
		web.Close() // an upload is still running
	}
	<-worker // the database is closed next
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// processor runs the pipeline for the job queue.
type processor struct{ *app }

func (p processor) Process(ctx context.Context, job store.Job, report jobs.Report) (int64, error) {
	if p.problem != nil {
		return 0, p.problem
	}
	req := pipeline.Request{VideoID: job.VideoID, Language: job.Language, Detail: notes.Detail(job.Detail)}
	if job.Source == store.File {
		req.File, req.Name = job.UploadPath, job.Input
	}
	note, err := p.pipeline.Process(ctx, req, pipeline.Report(report))
	return note.ID, err
}
