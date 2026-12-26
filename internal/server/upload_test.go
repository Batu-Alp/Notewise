package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Batu-Alp/Notewise/internal/jobs"
)

// part is a form field, or a file if fileName is set.
type part struct{ name, fileName, content string }

func uploadRequest(t *testing.T, parts ...part) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, p := range parts {
		var w io.Writer
		var err error
		if p.fileName == "" {
			w, err = form.CreateFormField(p.name)
		} else {
			w, err = form.CreateFormFile(p.name, p.fileName)
		}
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, p.content)
	}
	form.Close()
	r := httptest.NewRequest("POST", "http://127.0.0.1:8765/api/jobs/file", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	return r
}

func (e *env) uploads(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(e.options.UploadDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestUpload(t *testing.T) {
	e := newEnv(t)
	e.options.UploadDir = filepath.Join(e.options.UploadDir, "data", "uploads") // does not exist
	content := strings.Repeat("video", 100_000)
	got := wantOK(t, e.serve(uploadRequest(t,
		part{"language", "", "en"}, part{"detail", "", "short"}, part{"file", "Ders 1.MP4", content})), 201)
	wantKeys(t, got, documented(t, "stage"))
	sum := sha256.Sum256([]byte(content))
	for key, want := range map[string]any{
		"source": "file", "input": "Ders 1.MP4", "video_id": "file-" + hex.EncodeToString(sum[:])[:16],
		"language": "en", "detail": "short", "status": "queued",
	} {
		if got[key] != want {
			t.Errorf("%s = %v, want %v", key, got[key], want)
		}
	}
	job, err := e.store.Job(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := os.ReadFile(job.UploadPath); err != nil || string(saved) != content {
		t.Errorf("saved %d bytes, error %v", len(saved), err)
	}
	name := filepath.Base(job.UploadPath)
	if !strings.HasPrefix(name, jobs.UploadPrefix) || !strings.HasSuffix(name, ".mp4") || strings.Contains(name, "Ders") {
		t.Errorf("file name on disk = %q", name)
	}

	// A duplicate must delete its own file and not the one of the first job.
	wantError(t, e.serve(uploadRequest(t,
		part{"language", "", "en"}, part{"detail", "", "short"}, part{"file", "copy.mp4", content})), 409, "duplicate")
	if files := e.uploads(t); len(files) != 1 || files[0] != name {
		t.Errorf("files = %v, want only %s", files, name)
	}
}

func TestUploadDefaults(t *testing.T) {
	got := wantOK(t, newEnv(t).serve(uploadRequest(t, part{"file", "a.mp4", "x"})), 201)
	if got["language"] != "tr" || got["detail"] != "normal" {
		t.Errorf("options = %v, %v", got["language"], got["detail"])
	}
}

func TestUploadRejectsBadForms(t *testing.T) {
	file := part{"file", "a.mp4", "x"}
	for name, parts := range map[string][]part{
		"no parts":            nil,
		"no file":             {{"language", "", "en"}},
		"file without a name": {{"file", "", "x"}},
		"empty file":          {{"file", "a.mp4", ""}},
		"unknown part":        {{"model", "", "x"}, file},
		"repeated part":       {{"language", "", "en"}, {"language", "", "tr"}, file},
		"part after the file": {file, {"language", "", "en"}},
		"two files":           {file, file},
		"bad language":        {{"language", "", "english"}, file},
		"bad detail":          {{"detail", "", "long"}, file},
		"long part":           {{"detail", "", strings.Repeat("x", 100_000)}, file},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			w := e.serve(uploadRequest(t, parts...))
			wantError(t, w, 400, "invalid_request")
			if files := e.uploads(t); len(files) != 0 {
				t.Errorf("files left: %v", files)
			}
		})
	}
}

func TestUploadContentType(t *testing.T) {
	for contentType, want := range map[string]int{
		"": 415, "application/json": 415, "multipart/mixed; boundary=x": 415, "multipart/form-data": 400,
	} {
		r := httptest.NewRequest("POST", "http://127.0.0.1/api/jobs/file", strings.NewReader("x"))
		r.Header.Set("Content-Type", contentType)
		code := "unsupported_media_type"
		if want == 400 {
			code = "invalid_request"
		}
		wantError(t, newEnv(t).serve(r), want, code)
	}
}

func TestUploadSizeLimit(t *testing.T) {
	e := newEnv(t)
	e.options.MaxUploadBytes = 1000
	wantOK(t, e.serve(uploadRequest(t, part{"file", "a.mp4", strings.Repeat("x", 1000)})), 201)
	before := len(e.uploads(t))

	for _, size := range []int{1001, 200_000} {
		for _, knownLength := range []bool{true, false} {
			r := uploadRequest(t, part{"file", "a.mp4", strings.Repeat("y", size)})
			if !knownLength {
				r.ContentLength = -1
			}
			wantError(t, e.serve(r), 413, "too_large")
		}
	}
	if after := len(e.uploads(t)); after != before {
		t.Errorf("%d files, want %d", after, before)
	}
}

func TestFailedUploadLeavesNoFile(t *testing.T) {
	t.Run("job not created", func(t *testing.T) {
		e := newEnv(t)
		e.store.Fail = func(string) error { return errors.New("disk error") }
		wantError(t, e.serve(uploadRequest(t, part{"file", "a.mp4", "x"})), 500, "internal")
		if files := e.uploads(t); len(files) != 0 {
			t.Errorf("files left: %v", files)
		}
	})
	t.Run("cut off", func(t *testing.T) {
		e := newEnv(t)
		r := uploadRequest(t, part{"file", "a.mp4", strings.Repeat("x", 100_000)})
		body, _ := io.ReadAll(r.Body)
		// Without the last bytes the closing boundary is incomplete.
		for _, size := range []int{len(body) / 2, len(body) - 6} {
			r.Body = io.NopCloser(bytes.NewReader(body[:size]))
			wantError(t, e.serve(r), 400, "invalid_request")
			if files := e.uploads(t); len(files) != 0 {
				t.Errorf("files left: %v", files)
			}
		}
	})
	t.Run("upload folder unusable", func(t *testing.T) {
		e := newEnv(t)
		path := filepath.Join(e.options.UploadDir, "file")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		e.options.UploadDir = path
		wantError(t, e.serve(uploadRequest(t, part{"file", "a.mp4", "x"})), 500, "internal")
	})
}

// A client that disconnects during the upload, over a real connection.
func TestAbortedUpload(t *testing.T) {
	e := newEnv(t)
	handled := make(chan struct{})
	h := New(e.options)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handled)
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	body, client := io.Pipe()
	form := multipart.NewWriter(client)
	go func() {
		w, _ := form.CreateFormFile("file", "a.mp4")
		w.Write(bytes.Repeat([]byte("x"), 1<<20))
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if entries, _ := os.ReadDir(e.options.UploadDir); len(entries) > 0 {
				break
			}
		}
		client.CloseWithError(errors.New("the user closed the page"))
	}()
	if resp, err := http.Post(srv.URL+"/api/jobs/file", form.FormDataContentType(), body); err == nil {
		resp.Body.Close()
		t.Fatalf("status = %s, want a broken connection", resp.Status)
	}
	<-handled
	if files := e.uploads(t); len(files) != 0 {
		t.Errorf("files left: %v", files)
	}
	if list, _ := e.store.Jobs(t.Context(), 1); len(list) != 0 {
		t.Error("a job was created")
	}
}

func TestDisplayName(t *testing.T) {
	long := strings.Repeat("ş", 300)
	for in, want := range map[string]string{
		"video.mp4": "video.mp4", `C:\Users\me\Ders 1.mp4`: "Ders 1.mp4", "../../etc/passwd": "passwd",
		"a\r\n\x00b\u0085.mp4": "ab.mp4", "\x01": "video", `C:\dir\`: "video", " a.mkv ": "a.mkv", "a\xff.mp4": "a.mp4",
		long + ".mp4": strings.Repeat("ş", 196) + ".mp4", long: strings.Repeat("ş", 200),
	} {
		if got := displayName(in); got != want {
			t.Errorf("displayName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExtension(t *testing.T) {
	for in, want := range map[string]string{
		"a.MP4": ".mp4", "a.tar.gz": ".gz", "a": "", "a.": "", "a.m p": "", "a.şey": "", "a.mp4:stream": "", "a.verylongextension": "",
	} {
		if got := extension(in); got != want {
			t.Errorf("extension(%q) = %q, want %q", in, got, want)
		}
	}
}
