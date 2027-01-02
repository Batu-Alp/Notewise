package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/jobs"
	"github.com/Batu-Alp/Notewise/internal/jobs/jobstest"
	"github.com/Batu-Alp/Notewise/internal/store"
	"github.com/Batu-Alp/Notewise/internal/transcript"
)

const testLink = "https://youtu.be/yw85ehdVWYg"

type env struct {
	store   *jobstest.Store
	manager *jobs.Manager // its worker does not run
	options Options
	log     *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, nil))
	s := &jobstest.Store{}
	dir := t.TempDir()
	m := jobs.New(s, nil, dir, logger)
	return &env{store: s, manager: m, log: log, options: Options{
		Jobs: m, Store: s, UploadDir: dir, Logger: logger, Export: &fakeExporter{}, Listen: &fakeListener{},
		Settings: Settings{
			Language: "tr", Detail: "normal", Provider: "claude", Model: "claude-haiku-5-5",
			Problem: "ANTHROPIC_API_KEY is empty in .env", MonthlyLimitUSD: 5,
		},
	}}
}

func request(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func (e *env) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	New(e.options).ServeHTTP(w, r)
	return w
}

func (e *env) do(method, path, body string) *httptest.ResponseRecorder {
	return e.serve(request(method, path, body))
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v in %q", err, w.Body)
	}
	return v
}

func wantOK(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d: %s", w.Code, status, w.Body)
	}
	return decode(t, w)
}

// wantError checks the status and the exact shape of an error and returns its message.
func wantError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) string {
	t.Helper()
	body := decode(t, w)
	e, _ := body["error"].(map[string]any)
	message, _ := e["message"].(string)
	if w.Code != status || e["code"] != code || message == "" || len(body) != 1 || len(e) != 2 {
		t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, status, code)
	}
	return message
}

// documented returns the example in docs/api.md that has the given key.
func documented(t *testing.T, key string) map[string]any {
	t.Helper()
	doc, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range regexp.MustCompile("(?s)```json\r?\n(.*?)```").FindAllSubmatch(doc, -1) {
		var v map[string]any
		if err := json.Unmarshal(block[1], &v); err != nil {
			t.Fatal(err)
		}
		if _, ok := v[key]; ok {
			return v
		}
	}
	t.Fatalf("docs/api.md has no example with %q", key)
	return nil
}

func wantKeys(t *testing.T, got, want map[string]any, extra ...string) {
	t.Helper()
	wanted := slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(want)), extra...)))
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, wanted) {
		t.Errorf("keys = %v, want %v", keys, wanted)
	}
}

func TestSettings(t *testing.T) {
	got := wantOK(t, newEnv(t).do("GET", "/api/settings", ""), 200)
	want := documented(t, "ready")
	wantKeys(t, got, want)
	for key := range want {
		a, _ := json.Marshal(got[key])
		b, _ := json.Marshal(want[key])
		if !bytes.Equal(a, b) {
			t.Errorf("%s = %s, want %s", key, a, b)
		}
	}
}

func TestCreateJob(t *testing.T) {
	e := newEnv(t)
	got := wantOK(t, e.do("POST", "/api/jobs", `{"url":" `+testLink+`?t=5 "}`), 201)
	wantKeys(t, got, documented(t, "stage"))
	for key, want := range map[string]any{
		"id": 1.0, "source": "youtube", "input": testLink + "?t=5", "video_id": "yw85ehdVWYg",
		"language": "tr", "detail": "normal", "status": "queued", "stage": "", "percent": nil,
		"error": "", "note_id": nil, "started_at": nil, "finished_at": nil,
	} {
		if got[key] != want {
			t.Errorf("%s = %v, want %v", key, got[key], want)
		}
	}
	if created, _ := got["created_at"].(string); !strings.HasSuffix(created, "Z") {
		t.Errorf("created_at = %q is not in UTC", created)
	}

	got = wantOK(t, e.do("POST", "/api/jobs", `{"url":"`+testLink+`","language":"EN","detail":"short"}`), 201)
	if got["language"] != "en" || got["detail"] != "short" {
		t.Errorf("options = %v, %v", got["language"], got["detail"])
	}
	wantError(t, e.do("POST", "/api/jobs", `{"url":"`+testLink+`"}`), 409, "duplicate")
}

func TestCreateJobRejectsBadRequests(t *testing.T) {
	for name, tt := range map[string]struct {
		body   string
		status int
		code   string
	}{
		"empty":          {" ", 400, "invalid_request"},
		"not JSON":       {"url=x", 400, "invalid_request"},
		"array":          {"[]", 400, "invalid_request"},
		"unknown field":  {`{"url":"` + testLink + `","model":"x"}`, 400, "invalid_request"},
		"two values":     {`{"url":"` + testLink + `"} {}`, 400, "invalid_request"},
		"trailing text":  {`{"url":"` + testLink + `"} x`, 400, "invalid_request"},
		"bad language":   {`{"url":"` + testLink + `","language":"turkish"}`, 400, "invalid_request"},
		"bad detail":     {`{"url":"` + testLink + `","detail":"long"}`, 400, "invalid_request"},
		"no link":        {`{}`, 400, "invalid_link"},
		"another site":   {`{"url":"https://example.com/watch?v=yw85ehdVWYg"}`, 400, "invalid_link"},
		"too large":      {`{"url":"` + strings.Repeat("x", maxJSONBytes) + `"}`, 413, "too_large"},
		"large trailing": {`{"url":"` + testLink + `"}` + strings.Repeat(" ", maxJSONBytes), 413, "too_large"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			wantError(t, e.do("POST", "/api/jobs", tt.body), tt.status, tt.code)
			if list, _ := e.store.Jobs(t.Context(), 1); len(list) != 0 {
				t.Error("a job was created")
			}
		})
	}
	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		r := request("POST", "/api/jobs", `{"url":"`+testLink+`"}`)
		r.Header.Set("Content-Type", contentType)
		wantError(t, newEnv(t).serve(r), 415, "unsupported_media_type")
	}
}

func TestListAndGetJobs(t *testing.T) {
	e := newEnv(t)
	if body := strings.TrimSpace(e.do("GET", "/api/jobs", "").Body.String()); body != `{"jobs":[]}` {
		t.Errorf("empty list = %s", body)
	}
	percent := 40
	zone := time.FixedZone("", 3*60*60)
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, zone)
	for range 105 {
		e.store.AddJob(store.Job{Status: store.Done, CreatedAt: at})
	}
	id := e.store.AddJob(store.Job{
		Status: store.Running, Stage: store.StageTranscribing, Percent: &percent, CreatedAt: at, StartedAt: &at,
	})
	list := wantOK(t, e.do("GET", "/api/jobs", ""), 200)["jobs"].([]any)
	if len(list) != 100 || list[0].(map[string]any)["id"] != float64(id) {
		t.Errorf("got %d jobs, first %v", len(list), list[0])
	}

	job := wantOK(t, e.do("GET", "/api/jobs/106", ""), 200)
	wantKeys(t, job, documented(t, "stage"))
	if job["stage"] != "transcribing" || job["percent"] != 40.0 || job["started_at"] != "2026-12-26T09:00:00Z" {
		t.Errorf("job = %v", job)
	}
	for _, path := range []string{"/api/jobs/999", "/api/jobs/0", "/api/jobs/x", "/api/jobs/99999999999999999999"} {
		wantError(t, e.do("GET", path, ""), 404, "not_found")
	}
}

func TestPercentOnlyWhileTranscribing(t *testing.T) {
	percent := 100
	for _, j := range []store.Job{
		{Status: store.Running, Stage: store.StageWriting, Percent: &percent},
		{Status: store.Failed, Stage: store.StageTranscribing, Percent: &percent},
	} {
		if got := newJobJSON(j); got.Percent != nil || (j.Status == store.Failed && got.Stage != "") {
			t.Errorf("%s: stage %q, percent %v", j.Status, got.Stage, got.Percent)
		}
	}
}

func TestCancelAndRetry(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/jobs", `{"url":"`+testLink+`"}`)
	wantError(t, e.do("POST", "/api/jobs/1/retry", ""), 409, "invalid_state")
	if job := wantOK(t, e.do("POST", "/api/jobs/1/cancel", ""), 202); job["status"] != "cancelled" {
		t.Errorf("status = %v", job["status"])
	}
	wantError(t, e.do("POST", "/api/jobs/1/cancel", ""), 409, "invalid_state")
	if job := wantOK(t, e.do("POST", "/api/jobs/1/retry", ""), 202); job["status"] != "queued" || job["id"] != 1.0 {
		t.Errorf("job = %v", job)
	}
	for _, path := range []string{"/api/jobs/9/cancel", "/api/jobs/9/retry", "/api/jobs/x/cancel", "/api/jobs/x/retry"} {
		wantError(t, e.do("POST", path, ""), 404, "not_found")
	}

	e.store.AddJob(store.Job{Status: store.Failed, NewJob: store.NewJob{
		VideoID: "yw85ehdVWYg", Source: store.YouTube, Language: "tr", Detail: "normal"}})
	wantError(t, e.do("POST", "/api/jobs/2/retry", ""), 409, "duplicate")

	e.store.AddJob(store.Job{Status: store.Failed, NewJob: store.NewJob{
		VideoID: "file-0123456789abcdef", Source: store.File, UploadPath: e.options.UploadDir + "/gone"}})
	if message := wantError(t, e.do("POST", "/api/jobs/3/retry", ""), 409, "invalid_state"); !strings.Contains(message, "upload it again") {
		t.Errorf("message = %q", message)
	}
}

func TestNotes(t *testing.T) {
	e := newEnv(t)
	if body := strings.TrimSpace(e.do("GET", "/api/notes", "").Body.String()); body != `{"notes":[]}` {
		t.Errorf("empty list = %s", body)
	}
	e.store.AddNote(store.Note{
		ID: 1, Video: store.Video{ID: "yw85ehdVWYg", Source: store.YouTube, Title: "Title", Duration: 522},
		Transcript: transcript.Whisper, Markdown: "# Title",
	})
	e.store.AddNote(store.Note{ID: 2, Video: store.Video{ID: "file-0123456789abcdef", Source: store.File}, Markdown: "x"})

	list := wantOK(t, e.do("GET", "/api/notes", ""), 200)["notes"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["id"] != 2.0 || list[0].(map[string]any)["url"] != "" {
		t.Errorf("notes = %v", list)
	}
	documentedNote := documented(t, "channel")
	wantKeys(t, list[1].(map[string]any), documentedNote)

	note := wantOK(t, e.do("GET", "/api/notes/1", ""), 200)
	wantKeys(t, note, documentedNote, "markdown")
	if note["markdown"] != "# Title" || note["url"] != "https://www.youtube.com/watch?v=yw85ehdVWYg" || note["duration"] != 522.0 {
		t.Errorf("note = %v", note)
	}

	for query, want := range map[string]string{
		"T%C4%B0TLE": `{"matches":[{"id":1,"excerpt":"Title"}]}`,
		"x":          `{"matches":[{"id":2,"excerpt":"x"}]}`,
		"none":       `{"matches":[]}`,
	} {
		if got := strings.TrimSpace(e.do("GET", "/api/notes/search?q="+query, "").Body.String()); got != want {
			t.Errorf("search %q = %s", query, got)
		}
	}
	for _, query := range []string{"", "+", strings.Repeat("a", 1001)} {
		wantError(t, e.do("GET", "/api/notes/search?q="+query, ""), 400, "invalid_request")
	}

	for method, first := range map[string]float64{"PUT": 1, "DELETE": 2} {
		e.do("DELETE", "/api/notes/1/pin", "")
		if w := e.do(method, "/api/notes/1/pin", ""); w.Code != 204 || w.Body.Len() != 0 {
			t.Errorf("%s pin = %d %s", method, w.Code, w.Body)
		}
		list := wantOK(t, e.do("GET", "/api/notes", ""), 200)["notes"].([]any)
		if top := list[0].(map[string]any); top["id"] != first || top["pinned"] != (method == "PUT") {
			t.Errorf("first after %s pin = %v", method, top)
		}
		wantError(t, e.do(method, "/api/notes/9/pin", ""), 404, "not_found")
	}

	if w := e.do("DELETE", "/api/notes/1", ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Errorf("delete = %d %s", w.Code, w.Body)
	}
	for _, method := range []string{"GET", "DELETE"} {
		wantError(t, e.do(method, "/api/notes/1", ""), 404, "not_found")
		wantError(t, e.do(method, "/api/notes/x", ""), 404, "not_found")
	}
}

func TestUsage(t *testing.T) {
	e := newEnv(t)
	e.store.SetUsage(store.UsageSummary{Calls: 8, InputTokens: 1, OutputTokens: 2, CostUSD: 0.5})
	// Around midnight the month depends on the time zone.
	now := time.Date(2026, 12, 1, 0, 30, 0, 0, time.Local)
	e.options.Now = func() time.Time { return now.UTC() }
	got := wantOK(t, e.do("GET", "/api/usage", ""), 200)
	wantKeys(t, got, documented(t, "limit_usd"))
	if got["month"] != "2026-12" || got["calls"] != 8.0 || got["cost_usd"] != 0.5 || got["limit_usd"] != 5.0 {
		t.Errorf("usage = %v", got)
	}
	if at := e.store.UsageTime(); !at.Equal(now) || at.Location() != time.Local {
		t.Errorf("Usage was called with %v", at)
	}
}

func TestInternalErrorsAreOnlyLogged(t *testing.T) {
	e := newEnv(t)
	e.store.Fail = func(string) error { return errors.New("secret path") }
	for _, r := range []*http.Request{
		request("GET", "/api/jobs", ""), request("GET", "/api/jobs/1", ""),
		request("POST", "/api/jobs", `{"url":"`+testLink+`"}`),
		request("POST", "/api/jobs/1/cancel", ""), request("POST", "/api/jobs/1/retry", ""),
		request("GET", "/api/notes", ""), request("GET", "/api/notes/1", ""), request("DELETE", "/api/notes/1", ""),
		request("GET", "/api/usage", ""),
	} {
		e.log.Reset()
		w := e.serve(r)
		wantError(t, w, 500, "internal")
		if strings.Contains(w.Body.String(), "secret") || !strings.Contains(e.log.String(), "secret path") {
			t.Errorf("%s %s: body %s, log %s", r.Method, r.URL.Path, w.Body, e.log)
		}
	}
}

func TestUnknownPathsAndMethods(t *testing.T) {
	e := newEnv(t)
	e.options.Web = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "web") })
	for _, path := range []string{"/api", "/api/", "/api/nothing", "/api/jobs/1/nothing", "/api/jobs/"} {
		wantError(t, e.do("GET", path, ""), 404, "not_found")
	}
	for path, allow := range map[string]string{
		"/api/settings": "GET, HEAD", "/api/jobs": "GET, HEAD, POST", "/api/jobs/1": "GET, HEAD",
		"/api/jobs/file": "GET, HEAD, POST", "/api/jobs/1/cancel": "POST", "/api/jobs/1/retry": "POST",
		"/api/notes": "GET, HEAD", "/api/notes/1": "DELETE, GET, HEAD", "/api/usage": "GET, HEAD",
	} {
		w := e.do("PUT", path, "")
		wantError(t, w, 405, "method_not_allowed")
		if got := w.Header().Get("Allow"); got != allow {
			t.Errorf("%s: Allow = %q, want %q", path, got, allow)
		}
	}
	for _, path := range []string{"/", "/apiary", "/notes/3"} {
		if w := e.do("GET", path, ""); w.Body.String() != "web" {
			t.Errorf("%s = %d %s", path, w.Code, w.Body)
		}
	}
	e.options.Web = nil
	wantError(t, e.do("GET", "/", ""), 404, "not_found")
}

func TestHeaders(t *testing.T) {
	e := newEnv(t)
	e.options.Web = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, path := range []string{"/", "/api/jobs", "/api/nothing"} {
		h := e.do("GET", path, "").Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" ||
			!strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s: headers = %v", path, h)
		}
		if noStore := h.Get("Cache-Control") == "no-store"; noStore != (path != "/") {
			t.Errorf("%s: Cache-Control = %q", path, h.Get("Cache-Control"))
		}
		if h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s has a CORS header", path)
		}
	}
}

func TestHostCheck(t *testing.T) {
	e := newEnv(t)
	e.options.Web = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for host, allowed := range map[string]bool{
		"127.0.0.1": true, "127.0.0.1:8765": true, "localhost": true, "LOCALHOST:5173": true, "[::1]": true, "[::1]:80": true,
		"": false, "example.com": false, "example.com:8765": false, "localhost.example.com": false,
		"127.0.0.1.example.com:8765": false, "192.168.1.5:8765": false, "0.0.0.0:8765": false, "localhost:80@example.com": false,
	} {
		for _, path := range []string{"/", "/api/jobs"} {
			r := request("GET", path, "")
			r.Host = host
			w := e.serve(r)
			if !allowed {
				wantError(t, w, 403, "forbidden")
			} else if w.Code != 200 {
				t.Errorf("%s with host %q = %d", path, host, w.Code)
			}
		}
	}
}

func TestCrossOriginWritesAreRejected(t *testing.T) {
	for _, header := range [][2]string{
		{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"},
		{"Origin", "https://example.com"}, {"Origin", "null"}, {"Origin", "http://127.0.0.1:3000"},
	} {
		e := newEnv(t)
		r := request("POST", "/api/jobs", `{"url":"`+testLink+`"}`)
		r.Header.Set(header[0], header[1])
		wantError(t, e.serve(r), 403, "forbidden")
		r = request("DELETE", "/api/notes/1", "")
		r.Header.Set(header[0], header[1])
		wantError(t, e.serve(r), 403, "forbidden")
	}
	r := request("POST", "/api/jobs", `{"url":"`+testLink+`"}`)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "http://127.0.0.1:8765")
	wantOK(t, newEnv(t).serve(r), 201)
}

// The whole path of a job, with the real manager and a running worker.
func TestCancelRunningJobOverHTTP(t *testing.T) {
	e := newEnv(t)
	started := make(chan struct{})
	m := jobs.New(e.store, processorFunc(func(ctx context.Context, _ store.Job, _ jobs.Report) (int64, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	}), e.options.UploadDir, slog.New(slog.DiscardHandler))
	e.options.Jobs = m
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Run(ctx)
	}()
	e.do("POST", "/api/jobs", `{"url":"`+testLink+`"}`)
	<-started
	if job := wantOK(t, e.do("POST", "/api/jobs/1/cancel", ""), 202); job["status"] != "running" {
		t.Errorf("status = %v", job["status"])
	}
	for wantOK(t, e.do("GET", "/api/jobs/1", ""), 200)["status"] != "cancelled" {
		time.Sleep(time.Millisecond)
	}
	stop()
	<-done
}

type processorFunc func(ctx context.Context, job store.Job, report jobs.Report) (int64, error)

func (f processorFunc) Process(ctx context.Context, job store.Job, report jobs.Report) (int64, error) {
	return f(ctx, job, report)
}
