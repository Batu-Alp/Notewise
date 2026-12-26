package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
	"github.com/Batu-Alp/Notewise/internal/llm"
	"github.com/Batu-Alp/Notewise/internal/pipeline"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/whisper"
	"github.com/Batu-Alp/Notewise/internal/youtube"
)

// app holds what the command line and the server have in common.
type app struct {
	*store.Store
	pipeline *pipeline.Pipeline
	problem  error // why no notes can be written, such as a missing API key
}

func openApp(ctx context.Context, cfg config.Config) (*app, error) {
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "notewise.db"))
	if err != nil {
		return nil, err
	}
	skipped, err := db.Import(ctx, cfg.DataDir)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("import earlier files: %w", err)
	}
	for _, problem := range skipped {
		logProgress("Not imported: %v", problem)
	}
	budget := &llm.Budget{LimitUSD: cfg.LLM.MonthlyLimitUSD, Ledger: db, Now: time.Now}
	problem := chooseModel(cfg.LLM, budget)
	a := &app{
		Store:   db,
		problem: problem,
		pipeline: &pipeline.Pipeline{
			Downloader: &youtube.Client{Path: cfg.YtDlp.Path, JSRuntime: cfg.YtDlp.JSRuntime},
			Transcriber: &whisper.Runner{
				Python:      cfg.Whisper.Python,
				Model:       cfg.Whisper.Model,
				Device:      cfg.Whisper.Device,
				ComputeType: cfg.Whisper.ComputeType,
				CacheDir:    cfg.Whisper.CacheDir,
			},
			Generator: budget,
			Store:     db,
			NotesDir:  filepath.Join(cfg.DataDir, "notes"),
			TempDir:   filepath.Join(cfg.DataDir, "tmp"),
			Log:       logProgress,
		},
	}
	if err := a.pipeline.RemoveLeftovers(); err != nil {
		logProgress("Cannot delete old temporary files: %v", err)
	}
	return a, nil
}

// chooseModel sets the client and the price from the settings.
func chooseModel(cfg config.LLM, budget *llm.Budget) error {
	switch cfg.Provider {
	case "claude":
		price, err := llm.ClaudePrice(cfg.Model)
		if err != nil {
			return err
		}
		key, err := config.LoadAPIKey(".env")
		if err != nil {
			return err
		}
		budget.Price = price
		budget.Client = llm.NewClaude(key, cfg.Model, cfg.Effort)
	case "ollama":
		budget.Client = &llm.Ollama{
			BaseURL: cfg.Ollama.URL, ModelName: cfg.Model, ContextTokens: cfg.Ollama.ContextTokens,
		}
	default:
		return fmt.Errorf("unknown llm.provider %q: use claude or ollama", cfg.Provider)
	}
	return nil
}
