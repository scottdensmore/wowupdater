package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
	"github.com/scottdensmore/wowupdater/internal/provider"
)

func makeZipBytes(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatalf("create zip entry: %v", err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestRunUpdateAndUpToDate(t *testing.T) {
	zipData := makeZipBytes(t, map[string]string{
		"BigWigs/BigWigs.toc": "## Title: BigWigs\n",
	})
	sum := md5.Sum(zipData)
	md5Hex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/5086.json":
			_, _ = w.Write([]byte(`[{"UID":"5086","UIVersion":"v429.1","UIMD5":"` + md5Hex + `","UIDownload":"` + srv.URL + `/dl/bw.zip"}]`))
		case "/dl/bw.zip":
			_, _ = w.Write(zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := httpclient.New()
	providers := map[string]provider.Provider{
		config.ProviderWoWInterface: &provider.WoWInterface{Client: client, BaseURL: srv.URL},
	}

	addonsDir := filepath.Join(t.TempDir(), "_retail_", "Interface", "AddOns")
	specs := []config.AddonSpec{
		{Name: "BigWigs", Provider: config.ProviderWoWInterface, Target: "5086"},
	}

	// Dry run should report update_available without creating AddOnsDir.
	dryResults, err := Run(context.Background(), specs, Options{
		AddOnsDir: addonsDir,
		Flavor:    "_retail_",
		DryRun:    true,
		Client:    client,
		Providers: providers,
	})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if len(dryResults) != 1 || dryResults[0].Status != StatusUpdateAvailable {
		t.Fatalf("unexpected dry-run result: %#v", dryResults)
	}
	if _, err := os.Stat(addonsDir); !os.IsNotExist(err) {
		t.Fatal("dry-run should not create AddOnsDir")
	}

	// Real run should install and record state.
	results, err := Run(context.Background(), specs, Options{
		AddOnsDir: addonsDir,
		Flavor:    "_retail_",
		Client:    client,
		Providers: providers,
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != StatusUpdated {
		t.Fatalf("unexpected update result: %#v", results)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "BigWigs", "BigWigs.toc")); err != nil {
		t.Fatalf("extracted addon missing: %v", err)
	}

	// Second run should be up_to_date.
	second, err := Run(context.Background(), specs, Options{
		AddOnsDir: addonsDir,
		Flavor:    "_retail_",
		Client:    client,
		Providers: providers,
	})
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if second[0].Status != StatusUpToDate {
		t.Fatalf("expected up_to_date, got %#v", second[0])
	}
}
