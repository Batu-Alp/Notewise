package store

import (
	"testing"
	"time"
)

func TestListening(t *testing.T) {
	s := openTest(t)
	want := Listening{NoteID: 1, Script: "Işık", Model: "m", InputTokens: 1, OutputTokens: 2, CostUSD: 0.5, CreatedAt: time.UnixMilli(5).UTC()}
	wantErr(t, s.SaveListening(t.Context(), want), ErrNotFound) // no note yet

	must(t, s.UpsertVideo(t.Context(), Video{ID: "a", Source: YouTube}))
	id, err := s.CreateNote(t.Context(), testNote("a"))
	must(t, err)
	want.NoteID = id
	_, err = s.Listening(t.Context(), id)
	wantErr(t, err, ErrNotFound)
	must(t, s.SaveListening(t.Context(), want))
	want.Script = "Yeni"
	must(t, s.SaveListening(t.Context(), want))
	if got, err := s.Listening(t.Context(), id); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}

	must(t, s.DeleteNote(t.Context(), id))
	_, err = s.Listening(t.Context(), id)
	wantErr(t, err, ErrNotFound)
}
