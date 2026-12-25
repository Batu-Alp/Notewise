// Package scripts embeds the Python helpers into the executable.
package scripts

import _ "embed"

// Transcribe is the source of transcribe.py.
//
//go:embed transcribe.py
var Transcribe []byte
