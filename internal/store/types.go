// Package store keeps videos, transcripts, notes, jobs and model usage in SQLite.
package store

import (
	"errors"
	"time"

	"github.com/Batu-Alp/Notewise/internal/transcript"
)

var (
	// ErrNotFound means that no row has the given ID.
	ErrNotFound = errors.New("not found")
	// ErrDuplicate means that the same video, language and detail level is
	// already queued or running.
	ErrDuplicate = errors.New("the same job is already queued or running")
	// ErrState means that the job's status does not allow the change.
	ErrState = errors.New("the job's status does not allow this")
)

// VideoSource says where a video comes from.
type VideoSource string

const (
	YouTube VideoSource = "youtube" // the ID is the 11-character YouTube ID
	File    VideoSource = "file"    // the ID is "file-" and 16 hex digits of the content's SHA-256
)

// Video describes a video. Imported transcripts have only an ID and a source.
type Video struct {
	ID       string
	Source   VideoSource
	Title    string
	Channel  string  // empty for files
	Duration float64 // seconds
}

// JobStatus is the state of a job.
//
//	queued -> running -> done | failed | cancelled | interrupted
//	queued -> cancelled
//	failed | cancelled | interrupted -> queued (retry)
type JobStatus string

const (
	Queued      JobStatus = "queued"
	Running     JobStatus = "running"
	Done        JobStatus = "done"
	Failed      JobStatus = "failed"
	Cancelled   JobStatus = "cancelled"
	Interrupted JobStatus = "interrupted" // the program stopped while the job was running
)

// Stage is what a running job is doing.
type Stage string

const (
	StageWaiting      Stage = "waiting"       // another Notewise process is working on a video
	StageMetadata     Stage = "metadata"      // reading the video's details
	StageSubtitles    Stage = "subtitles"     // downloading subtitles
	StageAudio        Stage = "audio"         // downloading or extracting audio
	StageLoadingModel Stage = "loading_model" // loading Whisper, which can take over 5 minutes
	StageTranscribing Stage = "transcribing"  // the only stage with a percentage
	StageWriting      Stage = "writing"       // the language model writes the notes
)

// NewJob is a request for notes.
type NewJob struct {
	VideoID    string
	Source     VideoSource
	Input      string // the YouTube link, or the original file name
	UploadPath string // files only: where the upload is stored
	Language   string
	Detail     string
}

// Job is a request for notes and its state.
type Job struct {
	ID int64
	NewJob
	Title      string // from the video; empty until its details are known
	Status     JobStatus
	Stage      Stage  // empty unless running
	Percent    *int   // 0 to 100; nil when unknown
	Error      string // for failed jobs
	NoteID     *int64 // for done jobs; nil after the note is deleted
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// Note is a finished document.
type Note struct {
	ID           int64
	Video        Video // read from the video's row; only the ID is used when creating
	Language     string
	Detail       string
	Transcript   transcript.Source // read from the transcript's row
	Model        string            // empty for imported notes
	Markdown     string            // empty in lists
	Path         string            // the .md file
	Pinned       bool              // not used when creating
	InputTokens  int64
	OutputTokens int64
	CostUSD      float64
	CreatedAt    time.Time
}

// UsageSummary is the model usage of one calendar month in local time.
type UsageSummary struct {
	Calls        int64
	InputTokens  int64
	OutputTokens int64
	CostUSD      float64 // includes reservations of calls that have not finished
}
