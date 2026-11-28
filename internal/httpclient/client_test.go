package httpclient

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGetJSONAndDownload(t *testing.T) {
	payload := []byte("hello-addon-zip")
	sum := md5.Sum(payload)
	wantMD5 := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"1.2.3"}`))
		case "/file.zip":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New()
	var parsed map[string]string
	if err := client.GetJSON(context.Background(), srv.URL+"/info", nil, &parsed); err != nil {
		t.Fatalf("GetJSON failed: %v", err)
	}
	if parsed["version"] != "1.2.3" {
		t.Fatalf("unexpected version: %q", parsed["version"])
	}

	dest := filepath.Join(t.TempDir(), "addon.zip")
	if err := client.Download(context.Background(), srv.URL+"/file.zip", nil, dest, wantMD5); err != nil {
		t.Fatalf("Download failed: %v", err)
	}

	badDest := filepath.Join(t.TempDir(), "bad.zip")
	if err := client.Download(context.Background(), srv.URL+"/file.zip", nil, badDest, "00000000000000000000000000000000"); err == nil {
		t.Fatal("expected MD5 mismatch error")
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatal("expected partial file to be removed on MD5 mismatch")
	}
}
