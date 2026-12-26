package store

import (
	"context"
	"errors"
)

var errTODO = errors.New("not implemented")

// Import copies the files that the first version of Notewise wrote into the
// database: dataDir/transcripts/*.json, dataDir/usage.jsonl and
// dataDir/notes/*.md. The files stay in place. It is called on every start, so
// it must not import anything twice, nor bring back a deleted note.
func (s *Store) Import(ctx context.Context, dataDir string) (skipped []error, err error) {
	return nil, errTODO
}
