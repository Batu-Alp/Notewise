package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Batu-Alp/Notewise/internal/jobs"
	"github.com/Batu-Alp/Notewise/internal/store"
)

const (
	maxFieldBytes    = 32       // language and detail
	maxFormOverhead  = 64 << 10 // everything in the form except the file
	maxFileNameRunes = 200
)

var errBadForm = errInvalid("the upload is incomplete or malformed")

// uploadJob streams the file to its place on disk. ParseMultipartForm would
// first write it to the system's temporary folder, which may be too small.
func (s *server) uploadJob(w http.ResponseWriter, r *http.Request) error {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "multipart/form-data" {
		return errMediaType("multipart/form-data")
	}
	if r.ContentLength > s.MaxUploadBytes+maxFormOverhead {
		return s.errUploadTooLarge()
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUploadBytes+maxFormOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return errBadForm
	}

	fields := make(map[string]string)
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			return errInvalid("the part file is missing")
		}
		if err != nil {
			return s.formError(err)
		}
		switch name := part.FormName(); name {
		case "language", "detail":
			if _, ok := fields[name]; ok {
				return errInvalid("the part " + name + " is repeated")
			}
			value, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
			if err != nil {
				return s.formError(err)
			}
			if len(value) > maxFieldBytes {
				return errInvalid("the part " + name + " is too long")
			}
			fields[name] = string(value)
		case "file":
			language, detail, err := s.noteOptions(fields["language"], fields["detail"])
			if err != nil {
				return err
			}
			return s.saveUpload(w, r, form, part, store.NewJob{Source: store.File, Language: language, Detail: detail})
		default:
			return errInvalid("the form may only have the parts language, detail and file")
		}
	}
}

// saveUpload stores the file part, which must be the last one, and creates the
// job. The file is deleted again if anything fails.
func (s *server) saveUpload(w http.ResponseWriter, r *http.Request, form *multipart.Reader, part *multipart.Part, job store.NewJob) (err error) {
	name := part.FileName()
	if name == "" {
		return errInvalid("choose a file")
	}
	job.Input = displayName(name)

	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		return err
	}
	job.UploadPath = filepath.Join(s.UploadDir, jobs.UploadPrefix+rand.Text()+extension(job.Input))
	f, err := os.OpenFile(job.UploadPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	created := false
	defer func() {
		if !created {
			f.Close() // Windows cannot delete an open file
			if err := os.Remove(job.UploadPath); err != nil {
				s.Logger.Warn("cannot delete a failed upload", "error", err)
			}
		}
	}()

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(part, s.MaxUploadBytes+1))
	if err != nil {
		return s.formError(err)
	}
	if size > s.MaxUploadBytes {
		return s.errUploadTooLarge()
	}
	if size == 0 {
		return errInvalid("the file is empty")
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := form.NextPart(); err == nil {
		return errInvalid("the part file must be the last one, and there can be only one")
	} else if err != io.EOF {
		return s.formError(err)
	}

	job.VideoID = "file-" + hex.EncodeToString(hash.Sum(nil))[:16]
	err = s.create(w, r, job)
	created = err == nil
	return err
}

func (s *server) errUploadTooLarge() error {
	const mib = 1 << 20
	if s.MaxUploadBytes < mib {
		return errTooLarge(fmt.Sprintf("the file is larger than %d bytes", s.MaxUploadBytes))
	}
	return errTooLarge(fmt.Sprintf("the file is larger than %d MiB", s.MaxUploadBytes/mib))
}

// formError tells a problem with the disk from one with the request.
func (s *server) formError(err error) error {
	if _, ok := errors.AsType[*fs.PathError](err); ok {
		return err
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return s.errUploadTooLarge()
	}
	return errBadForm
}

// displayName cleans the client's file name, which can be a path of any
// system. It is only shown to the user and never used on disk.
func displayName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	if runes := []rune(name); len(runes) > maxFileNameRunes {
		ext := []rune(extension(name))
		name = string(runes[:maxFileNameRunes-len(ext)]) + string(ext)
	}
	if name = strings.TrimSpace(name); name == "" {
		return "video"
	}
	return name
}

var safeExtension = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// extension returns the lower-case extension, or "" if it is unusual.
func extension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if !safeExtension.MatchString(ext) {
		return ""
	}
	return ext
}
