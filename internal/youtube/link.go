// Package youtube parses YouTube links and wraps the yt-dlp command.
package youtube

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotVideoLink is returned for input that does not point to one YouTube video.
var ErrNotVideoLink = errors.New("not a YouTube video link")

var videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// ParseLink returns the video ID in a YouTube link. The rest of the link
// (playlist, start time, tracking parameters) is ignored.
func ParseLink(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: cannot parse URL", ErrNotVideoLink)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%w: unsupported scheme %q", ErrNotVideoLink, u.Scheme)
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var id string
	switch strings.ToLower(u.Hostname()) {
	case "youtu.be", "www.youtu.be":
		id = parts[0]
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com",
		"youtube-nocookie.com", "www.youtube-nocookie.com":
		switch parts[0] {
		case "watch":
			id = u.Query().Get("v")
		case "shorts", "live", "embed", "v":
			if len(parts) > 1 {
				id = parts[1]
			}
		}
	default:
		return "", fmt.Errorf("%w: unsupported host %q", ErrNotVideoLink, u.Hostname())
	}

	if !videoIDPattern.MatchString(id) {
		return "", fmt.Errorf("%w: no valid video ID found", ErrNotVideoLink)
	}
	return id, nil
}

// WatchURL returns the canonical link for a video ID.
func WatchURL(id string) string {
	return "https://www.youtube.com/watch?v=" + id
}

// TimestampURL returns a link that starts the video at the given second.
func TimestampURL(id string, seconds int) string {
	return fmt.Sprintf("%s&t=%ds", WatchURL(id), seconds)
}
