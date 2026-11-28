// Package importer turns pasted data and web URLs into image files on disk,
// so they can be imported like any other file (projects reference files by
// path). Files are kept in the user's data folder, named by content hash so
// pasting the same image twice reuses one file.
package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"sheetsmith/internal/formats"
	"sheetsmith/internal/userdata"
)

// MaxBytes limits pasted/downloaded files.
const MaxBytes = 200 << 20

// Dir is where pasted and downloaded images are stored.
func Dir() (string, error) {
	d, err := userdata.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "imports"), nil
}

// SaveData stores bytes as an image file. name is a hint for the extension
// (e.g. "image.png"); the content is sniffed when it's missing or unknown.
func SaveData(name string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("the clipboard image is empty")
	}
	if len(data) > MaxBytes {
		return "", errors.New("image is too large")
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if !formats.Supported("x." + ext) {
		ext = sniffExt(data)
	}
	if ext == "" {
		return "", errors.New("that doesn't look like a supported image")
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	base = sanitize(base)
	if base == "" {
		base = "pasted"
	}
	p := filepath.Join(dir, fmt.Sprintf("%s-%s.%s", base, hex.EncodeToString(sum[:4]), ext))
	if _, err := os.Stat(p); err == nil {
		return p, nil // identical content already saved
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// Download fetches an image URL (http/https only) and saves it.
func Download(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("enter a web address starting with http:// or https://")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Sheetsmith/0.1 (image import)")
	req.Header.Set("Accept", "image/*,application/pdf,*/*;q=0.5")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	if len(data) > MaxBytes {
		return "", errors.New("that file is too large")
	}
	name := path.Base(u.Path)
	if !formats.Supported(name) {
		// Use the server's content type when the URL has no usable extension.
		if mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err == nil {
			if ext := extForMIME(mt); ext != "" {
				name = strings.TrimSuffix(name, path.Ext(name)) + "." + ext
			}
		}
	}
	if strings.HasPrefix(http.DetectContentType(data), "text/html") {
		return "", errors.New("that address is a web page, not an image; right-click the image and copy its image address")
	}
	return SaveData(name, data)
}

func extForMIME(mt string) string {
	switch mt {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "image/bmp":
		return "bmp"
	case "image/tiff":
		return "tif"
	case "image/svg+xml":
		return "svg"
	case "image/avif":
		return "avif"
	case "image/heic", "image/heif":
		return "heic"
	case "application/pdf":
		return "pdf"
	case "image/vnd.adobe.photoshop":
		return "psd"
	}
	return ""
}

// sniffExt guesses an extension from file content.
func sniffExt(b []byte) string {
	if ext := extForMIME(http.DetectContentType(b)); ext != "" {
		return ext
	}
	head := string(b[:min(len(b), 512)])
	switch {
	case len(b) > 12 && string(b[4:8]) == "ftyp" && strings.Contains(string(b[8:12]), "avi"):
		return "avif"
	case len(b) > 12 && string(b[4:8]) == "ftyp":
		return "heic"
	case strings.HasPrefix(head, "8BPS"):
		return "psd"
	case strings.Contains(head, "<svg"):
		return "svg"
	}
	return ""
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
		}
		if b.Len() >= 40 {
			break
		}
	}
	return b.String()
}
