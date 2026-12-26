package youtube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

const maxThumbnailBytes = 1 << 20

var (
	// thumbnailClient has no cookie jar, so nothing identifies the user.
	thumbnailClient  = &http.Client{Timeout: 10 * time.Second}
	thumbnailBaseURL = "https://i.ytimg.com"
)

// Thumbnail downloads the 320x180 JPEG preview picture of a video.
func Thumbnail(ctx context.Context, id string) ([]byte, error) {
	if !videoIDPattern.MatchString(id) {
		return nil, fmt.Errorf("download thumbnail: %q is not a video ID", id)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, thumbnailBaseURL+"/vi/"+id+"/mqdefault.jpg", nil)
	if err != nil {
		return nil, err
	}
	res, err := thumbnailClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download thumbnail: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/jpeg" {
		return nil, fmt.Errorf("download thumbnail: got %s, %q", res.Status, res.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxThumbnailBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download thumbnail: %w", err)
	}
	if len(data) > maxThumbnailBytes {
		return nil, fmt.Errorf("download thumbnail: larger than %d bytes", maxThumbnailBytes)
	}
	return data, nil
}
