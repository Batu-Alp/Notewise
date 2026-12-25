package main

import (
	"io"
	"testing"
)

func TestParseArgsAcceptsOptionsAroundLink(t *testing.T) {
	for _, args := range [][]string{
		{"-config", "a.json", "link"},
		{"link", "-config", "a.json"},
	} {
		opts, err := parseArgs(args, io.Discard)
		if err != nil || opts.link != "link" || opts.configPath != "a.json" {
			t.Errorf("parseArgs(%q) = %+v, %v", args, opts, err)
		}
	}
}

func TestParseArgsNeedsOneLink(t *testing.T) {
	for _, args := range [][]string{{}, {"a", "b"}} {
		if _, err := parseArgs(args, io.Discard); err == nil {
			t.Errorf("parseArgs(%q): expected an error", args)
		}
	}
}
