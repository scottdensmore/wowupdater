package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/scottdensmore/wowupdater/internal/httpclient"
)

func TestWoWInterfaceFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/5086.json" {
			_, _ = w.Write([]byte(`[{"UID":"5086","UIVersion":"v429.1","UIMD5":"abc123","UIDownload":"https://cdn.example/bw.zip"}]`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	p := &WoWInterface{Client: httpclient.New(), BaseURL: srv.URL}
	rel, err := p.Fetch(context.Background(), "5086", "BigWigs", "_retail_")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if rel == nil || rel.Version != "v429.1" || rel.MD5 != "abc123" || rel.DownloadURL != "https://cdn.example/bw.zip" {
		t.Fatalf("unexpected release: %#v", rel)
	}

	empty, err := p.Fetch(context.Background(), "9999", "Empty", "_retail_")
	if err != nil || empty != nil {
		t.Fatalf("expected nil release for empty array, got rel=%#v err=%v", empty, err)
	}
}

func TestGitHubFetchFlavorSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"tag_name": "v10.2.0",
			"assets": [
				{"name": "Addon-v10.2.0-nolib.zip", "browser_download_url": "https://example/nolib.zip"},
				{"name": "Addon-v10.2.0-classic_era.zip", "browser_download_url": "https://example/era.zip"},
				{"name": "Addon-v10.2.0-classic.zip", "browser_download_url": "https://example/classic.zip"},
				{"name": "Addon-v10.2.0.zip", "browser_download_url": "https://example/retail.zip"}
			]
		}`))
	}))
	defer srv.Close()

	p := &GitHub{Client: httpclient.New(), BaseURL: srv.URL}
	retail, err := p.Fetch(context.Background(), "owner/repo", "Addon", "_retail_")
	if err != nil || retail.DownloadURL != "https://example/retail.zip" {
		t.Fatalf("retail mismatch: rel=%#v err=%v", retail, err)
	}
	classic, err := p.Fetch(context.Background(), "owner/repo", "Addon", "_classic_")
	if err != nil || classic.DownloadURL != "https://example/classic.zip" {
		t.Fatalf("classic mismatch: rel=%#v err=%v", classic, err)
	}
	era, err := p.Fetch(context.Background(), "owner/repo", "Addon", "_classic_era_")
	if err != nil || era.DownloadURL != "https://example/era.zip" {
		t.Fatalf("classic_era mismatch: rel=%#v err=%v", era, err)
	}
}

func TestCurseForgeFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{
			"data": {
				"latestFiles": [
					{
						"displayName": "Mod-classic",
						"releaseType": 1,
						"fileDate": "2026-10-01T00:00:00Z",
						"downloadUrl": "https://edge.example/classic.zip",
						"hashes": [{"algo": 2, "value": "md5classic"}],
						"sortableGameVersions": [{"gameVersionTypeId": 73246}]
					},
					{
						"displayName": "Mod-retail",
						"releaseType": 1,
						"fileDate": "2026-10-02T00:00:00Z",
						"downloadUrl": "https://edge.example/retail.zip",
						"hashes": [{"algo": 2, "value": "md5retail"}],
						"sortableGameVersions": [{"gameVersionTypeId": 517}]
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	noKey := &CurseForge{Client: httpclient.New(), BaseURL: srv.URL}
	if _, err := noKey.Fetch(context.Background(), "123", "Mod", "_retail_"); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("expected ErrMissingAPIKey, got %v", err)
	}

	p := &CurseForge{Client: httpclient.New(), BaseURL: srv.URL, APIKey: "test-key"}
	rel, err := p.Fetch(context.Background(), "123", "Mod", "_retail_")
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if rel.DownloadURL != "https://edge.example/retail.zip" || rel.MD5 != "md5retail" {
		t.Fatalf("unexpected release: %#v", rel)
	}
}
