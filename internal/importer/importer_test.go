package importer

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func pngBytes() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

func TestSaveDataAndDownload(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	p1, err := SaveData("clipboard", pngBytes())
	if err != nil || !strings.HasSuffix(p1, ".png") {
		t.Fatalf("save: %v %s", err, p1)
	}
	p2, _ := SaveData("clipboard", pngBytes())
	if p1 != p2 {
		t.Fatal("same content should reuse the same file")
	}
	if _, err := SaveData("x.txt", []byte("hello")); err == nil {
		t.Fatal("text should be rejected")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img": // no extension: rely on Content-Type
			w.Header().Set("Content-Type", "image/png")
			w.Write(pngBytes())
		case "/page.html":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><body>hi</body></html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	p, err := Download(context.Background(), srv.URL+"/img")
	if err != nil || !strings.HasSuffix(p, ".png") {
		t.Fatalf("download: %v %s", err, p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if _, err := Download(context.Background(), srv.URL+"/page.html"); err == nil || !strings.Contains(err.Error(), "web page") {
		t.Fatalf("html page: %v", err)
	}
	if _, err := Download(context.Background(), srv.URL+"/missing.png"); err == nil {
		t.Fatal("404 should fail")
	}
	if _, err := Download(context.Background(), "file:///etc/passwd"); err == nil {
		t.Fatal("non-http schemes must be refused")
	}
}
