package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/config"
)

func TestParseServeArgs(t *testing.T) {
	if path, err := parseServeArgs([]string{"-config", "a.json"}, io.Discard); err != nil || path != "a.json" {
		t.Errorf("got %q, %v", path, err)
	}
	if _, err := parseServeArgs([]string{"link"}, io.Discard); err == nil {
		t.Error("expected an error for an extra argument")
	}
}

func TestServeUntilCancelled(t *testing.T) {
	t.Chdir(t.TempDir()) // without a .env file
	t.Setenv("ANTHROPIC_API_KEY", "")
	cfg := config.Default()
	cfg.DataDir = filepath.Join(t.TempDir(), "data")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveOn(ctx, cfg, listener) }()

	res, err := http.Get("http://" + listener.Addr().String() + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var settings struct {
		Model   string
		Ready   bool
		Problem string
	}
	if err := json.NewDecoder(res.Body).Decode(&settings); err != nil {
		t.Fatal(err)
	}
	// Without an API key the server still starts and says what is missing.
	if settings.Model != cfg.LLM.Model || settings.Ready || settings.Problem == "" {
		t.Errorf("got %+v", settings)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop")
	}
}
