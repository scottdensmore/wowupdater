// Package updater coordinates parallel addon version checks, downloads, extraction, and state persistence.
package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
	"github.com/scottdensmore/wowupdater/internal/provider"
	"github.com/scottdensmore/wowupdater/internal/state"
	"github.com/scottdensmore/wowupdater/internal/ziputil"
)

type Status string

const (
	StatusUpdated         Status = "updated"
	StatusUpToDate        Status = "up_to_date"
	StatusUpdateAvailable Status = "update_available"
	StatusSkipped         Status = "skipped"
	StatusError           Status = "error"
)

// Options controls how Run checks and applies addon updates.
type Options struct {
	AddOnsDir   string
	Flavor      string
	DryRun      bool
	Force       bool
	Concurrency int
	Client      *httpclient.Client
	Providers   map[string]provider.Provider
}

// Result reports the outcome of checking or updating a single addon.
type Result struct {
	Name          string   `json:"name"`
	Provider      string   `json:"provider"`
	Target        string   `json:"target"`
	LocalVersion  string   `json:"local_version"`
	RemoteVersion string   `json:"remote_version,omitempty"`
	Status        Status   `json:"status"`
	Folders       []string `json:"folders,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// Run checks and optionally updates all specs in parallel, returning results in spec order.
func Run(ctx context.Context, specs []config.AddonSpec, opts Options) ([]Result, error) {
	if len(specs) == 0 {
		return nil, nil
	}

	client := opts.Client
	if client == nil {
		client = httpclient.New()
	}
	providers := opts.Providers
	if providers == nil {
		providers = provider.DefaultRegistry(client)
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 6
	}
	if concurrency > len(specs) {
		concurrency = len(specs)
	}

	store, err := state.Load(opts.AddOnsDir)
	if err != nil {
		return nil, err
	}

	results := make([]Result, len(specs))
	jobs := make(chan int, len(specs))
	for i := range specs {
		jobs <- i
	}
	close(jobs)

	var installMu sync.Mutex
	var stateDirty bool

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				spec := specs[idx]

				installMu.Lock()
				rec, installed := store.Addons[spec.Name]
				installMu.Unlock()

				localVer := "(not installed)"
				if installed && rec.Version != "" {
					localVer = rec.Version
				}

				res := Result{
					Name:         spec.Name,
					Provider:     spec.Provider,
					Target:       spec.Target,
					LocalVersion: localVer,
				}

				prov, ok := providers[spec.Provider]
				if !ok {
					res.Status = StatusError
					res.Error = fmt.Sprintf("unknown provider %q", spec.Provider)
					results[idx] = res
					continue
				}

				rel, err := prov.Fetch(ctx, spec.Target, spec.Name, opts.Flavor)
				if err != nil {
					if errors.Is(err, provider.ErrMissingAPIKey) {
						res.Status = StatusSkipped
						res.Error = err.Error()
					} else {
						res.Status = StatusError
						res.Error = err.Error()
					}
					results[idx] = res
					continue
				}
				if rel == nil {
					res.Status = StatusError
					res.Error = "no compatible release found"
					results[idx] = res
					continue
				}

				res.RemoteVersion = rel.Version
				needsUpdate := opts.Force || !installed || rec.Version != rel.Version

				if !needsUpdate {
					res.Status = StatusUpToDate
					res.Folders = rec.Folders
					results[idx] = res
					continue
				}

				if opts.DryRun {
					res.Status = StatusUpdateAvailable
					results[idx] = res
					continue
				}

				folders, err := downloadAndInstall(ctx, client, rel, opts.AddOnsDir, &installMu)
				if err != nil {
					res.Status = StatusError
					res.Error = err.Error()
					results[idx] = res
					continue
				}

				installMu.Lock()
				store.Addons[spec.Name] = state.AddonRecord{
					Provider:  spec.Provider,
					Version:   rel.Version,
					Folders:   folders,
					UpdatedAt: time.Now().UTC(),
				}
				stateDirty = true
				installMu.Unlock()

				res.Status = StatusUpdated
				res.Folders = folders
				results[idx] = res
			}
		}()
	}
	wg.Wait()

	if stateDirty && !opts.DryRun {
		if err := state.Save(opts.AddOnsDir, store); err != nil {
			return results, err
		}
	}

	return results, nil
}

func downloadAndInstall(ctx context.Context, client *httpclient.Client, rel *provider.Release, addonsDir string, installMu *sync.Mutex) ([]string, error) {
	tmpDir, err := os.MkdirTemp("", "wowupdater-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "addon.zip")
	if err := client.Download(ctx, rel.DownloadURL, nil, zipPath, rel.MD5); err != nil {
		return nil, err
	}

	installMu.Lock()
	defer installMu.Unlock()

	folders, err := ziputil.Extract(zipPath, addonsDir)
	if err != nil {
		return nil, err
	}
	return folders, nil
}
