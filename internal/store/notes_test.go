package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

func testNote(videoID string) Note {
	return Note{
		Video: Video{ID: videoID}, Language: "tr", Detail: "normal", Model: "m", Markdown: "# Özet\n",
		Path: "notes-" + videoID + ".tr.normal.md", InputTokens: 10, OutputTokens: 20, CostUSD: 0.5,
		CreatedAt: time.Date(2026, 12, 26, 12, 0, 0, 5e6, time.FixedZone("TRT", 3*3600)),
	}
}

func TestUpsertVideoKeepsKnownDetails(t *testing.T) {
	s := openTest(t)
	_, err := s.Video(t.Context(), "a")
	wantErr(t, err, ErrNotFound)

	full := Video{ID: "a", Source: YouTube, Title: "Çay", Channel: "Kanal", Duration: 61.5}
	for _, step := range []struct{ save, want Video }{
		{Video{ID: "a", Source: YouTube}, Video{ID: "a", Source: YouTube}},
		{full, full},
		{Video{ID: "a", Source: YouTube}, full},
		{Video{ID: "a", Source: YouTube, Title: "Yeni"}, Video{ID: "a", Source: YouTube, Title: "Yeni", Channel: "Kanal", Duration: 61.5}},
	} {
		must(t, s.UpsertVideo(t.Context(), step.save))
		if got, err := s.Video(t.Context(), "a"); err != nil || got != step.want {
			t.Errorf("after %+v: got %+v, %v, want %+v", step.save, got, err, step.want)
		}
	}
}

func TestTranscripts(t *testing.T) {
	s := openTest(t)
	if got, err := s.LoadTranscript(t.Context(), "a"); got != nil || err != nil {
		t.Fatalf("got %v, %v for a missing transcript", got, err)
	}
	for id, source := range map[string]VideoSource{
		"yw85ehdVWYg":           YouTube,
		"YW85EHDvwyG":           YouTube, // differs only in case
		"file-abcdef":           YouTube, // 11 characters
		"file-0123456789abcdef": File,
	} {
		tr := &transcript.Transcript{VideoID: id, Language: "tr", Source: transcript.Whisper,
			Segments: []transcript.Segment{{Start: 0.5, End: 1.25, Text: id + ` "ığüşöç" <b>`}}}
		must(t, s.SaveTranscript(t.Context(), tr))
		tr.Source = transcript.HumanSubtitles
		must(t, s.SaveTranscript(t.Context(), tr)) // replaces it
		got, err := s.LoadTranscript(t.Context(), id)
		if err != nil || !reflect.DeepEqual(got, tr) {
			t.Errorf("got %+v, %v, want %+v", got, err, tr)
		}
		if v, err := s.Video(t.Context(), id); err != nil || v.Source != source {
			t.Errorf("video %s: got %+v, %v, want source %s", id, v, err, source)
		}
	}
}

func TestSaveTranscriptKeepsVideoDetails(t *testing.T) {
	s := openTest(t)
	want := Video{ID: "a", Source: YouTube, Title: "T", Channel: "C", Duration: 3}
	must(t, s.UpsertVideo(t.Context(), want))
	must(t, s.SaveTranscript(t.Context(), &transcript.Transcript{VideoID: "a", Source: transcript.Whisper}))
	if got, err := s.Video(t.Context(), "a"); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestNotes(t *testing.T) {
	s := openTest(t)
	n := testNote("a")
	_, err := s.CreateNote(t.Context(), n)
	wantErr(t, err, ErrNotFound) // no video yet

	n.Video = Video{ID: "a", Source: YouTube, Title: "T", Channel: "C", Duration: 3}
	must(t, s.UpsertVideo(t.Context(), n.Video))
	n.ID, err = s.CreateNote(t.Context(), n)
	must(t, err)
	n.CreatedAt = n.CreatedAt.UTC()
	if got, err := s.Note(t.Context(), n.ID); err != nil || got != n {
		t.Errorf("got %+v, %v, want %+v", got, err, n)
	}

	must(t, s.SaveTranscript(t.Context(), &transcript.Transcript{VideoID: "a", Source: transcript.Whisper}))
	n.Transcript, n.Markdown = transcript.Whisper, ""
	older, newer := testNote("a"), testNote("a") // the same path is allowed
	older.CreatedAt = n.CreatedAt.Add(-time.Hour)
	newer.CreatedAt = n.CreatedAt.Add(time.Hour)
	olderID, err := s.CreateNote(t.Context(), older)
	must(t, err)
	newerID, err := s.CreateNote(t.Context(), newer)
	must(t, err)
	list, err := s.Notes(t.Context())
	must(t, err)
	if len(list) != 3 || list[0].ID != newerID || list[1] != n || list[2].ID != olderID {
		t.Errorf("wrong list: %+v", list)
	}
	full, err := s.FullNotes(t.Context())
	must(t, err)
	if len(full) != 3 || full[0].ID != newerID || full[1].Markdown != testNote("a").Markdown {
		t.Errorf("wrong full list: %+v", full)
	}

	for _, pinned := range []bool{true, true, false} {
		must(t, s.PinNote(t.Context(), olderID, pinned))
		list, err := s.Notes(t.Context())
		must(t, err)
		want := []int64{newerID, n.ID, olderID}
		if pinned {
			want = []int64{olderID, newerID, n.ID}
		}
		for i, n := range list {
			if n.ID != want[i] || n.Pinned != (pinned && n.ID == olderID) {
				t.Errorf("pinned %v: note %d is %d, pinned %v", pinned, i, n.ID, n.Pinned)
			}
		}
	}

	must(t, s.DeleteNote(t.Context(), n.ID))
	wantErr(t, s.PinNote(t.Context(), n.ID, true), ErrNotFound)
	wantErr(t, s.DeleteNote(t.Context(), n.ID), ErrNotFound)
	_, err = s.Note(t.Context(), n.ID)
	wantErr(t, err, ErrNotFound)
}
