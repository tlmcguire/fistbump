package plugins

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const previewBase = "https://raw.githubusercontent.com/tlmcguire/fistbump-plugins/main/"
const MaxPreviewSize = 128 << 10

//go:embed previews/*.jpg
var previewFiles embed.FS

func dataURI(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// sniffImage returns the MIME type of a small raster or plain SVG preview, or "" when it is neither.
func sniffImage(raw []byte) string {
	if len(raw) == 0 || len(raw) > MaxPreviewSize {
		return ""
	}
	head := bytes.TrimSpace(raw[:min(len(raw), 512)])
	if bytes.HasPrefix(head, []byte("<")) && bytes.Contains(bytes.ToLower(raw), []byte("<svg")) {
		lower := bytes.ToLower(raw)
		for _, bad := range []string{"<script", "<foreignobject", "onload", "onerror", "javascript:", "http://", "https://"} {
			if bytes.Contains(lower, []byte(bad)) && !(bad == "http://" && bytes.Contains(lower, []byte(`xmlns="http://www.w3.org/2000/svg"`)) && bytes.Count(lower, []byte("http://")) == 1) {
				return ""
			}
		}
		return "image/svg+xml"
	}
	switch mime := http.DetectContentType(raw); mime {
	case "image/png", "image/jpeg", "image/webp":
		return mime
	}
	return ""
}

// BundledPreview returns the preview shipped inside the app for an official plugin.
func BundledPreview(image string) string {
	raw, err := previewFiles.ReadFile(image)
	mime := sniffImage(raw)
	if err != nil || mime == "" {
		return ""
	}
	return dataURI(mime, raw)
}

// FetchPreview downloads one reviewed preview from the catalog repository and returns it as a data URI.
func FetchPreview(ctx context.Context, client *http.Client, image string) (string, error) {
	if !imagePath.MatchString(image) {
		return "", fmt.Errorf("invalid preview path")
	}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, previewBase+image, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("preview returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, MaxPreviewSize+1))
	if err != nil {
		return "", err
	}
	mime := sniffImage(raw)
	if mime == "" || strings.HasSuffix(image, ".svg") != (mime == "image/svg+xml") {
		return "", fmt.Errorf("preview is not a supported image")
	}
	return dataURI(mime, raw), nil
}
