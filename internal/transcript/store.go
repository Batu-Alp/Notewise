package transcript

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store keeps transcripts as JSON files so that no video is processed twice.
type Store struct {
	Dir string
}

// Load returns the saved transcript of a video, or nil if there is none.
func (s Store) Load(videoID string) (*Transcript, error) {
	data, err := os.ReadFile(s.path(videoID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t Transcript
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("read saved transcript %s: %w", s.path(videoID), err)
	}
	return &t, nil
}

// Save writes a transcript. It replaces the file in one step, so an
// interrupted write cannot leave a damaged transcript.
func (s Store) Save(t *Transcript) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(t, "", " ")
	if err != nil {
		return err
	}
	temp := s.path(t.VideoID) + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, s.path(t.VideoID))
}

// path adds a suffix that keeps IDs differing only in case apart on Windows.
func (s Store) path(videoID string) string {
	return filepath.Join(s.Dir, fmt.Sprintf("%s-%x.json", videoID, caseBits(videoID)))
}

// caseBits encodes which characters are upper case.
func caseBits(s string) uint32 {
	var bits uint32
	for i := range len(s) {
		bits <<= 1
		if s[i] >= 'A' && s[i] <= 'Z' {
			bits |= 1
		}
	}
	return bits
}
