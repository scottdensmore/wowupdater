package provider

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
)

// CurseForge fetches addon file metadata from the official CurseForge v1 API.
type CurseForge struct {
	Client  *httpclient.Client
	BaseURL string
	APIKey  string
}

var curseForgeGameVersionTypeIDs = map[string]int{
	"_retail_":      517,
	"_classic_era_": 67408,
	"_classic_":     73246,
}

type cfHash struct {
	Value string `json:"value"`
	Algo  int    `json:"algo"`
}

type cfGameVersion struct {
	GameVersionTypeID int `json:"gameVersionTypeId"`
}

type cfFile struct {
	DisplayName          string          `json:"displayName"`
	FileName             string          `json:"fileName"`
	ReleaseType          int             `json:"releaseType"`
	FileDate             string          `json:"fileDate"`
	DownloadURL          string          `json:"downloadUrl"`
	Hashes               []cfHash        `json:"hashes"`
	SortableGameVersions []cfGameVersion `json:"sortableGameVersions"`
}

type cfModResponse struct {
	Data struct {
		LatestFiles []cfFile `json:"latestFiles"`
	} `json:"data"`
}

// NewCurseForge creates a CurseForge provider configured from CURSEFORGE_API_KEY.
func NewCurseForge(client *httpclient.Client) *CurseForge {
	return &CurseForge{
		Client:  client,
		BaseURL: "https://api.curseforge.com/v1/mods",
		APIKey:  strings.TrimSpace(os.Getenv("CURSEFORGE_API_KEY")),
	}
}

// Fetch retrieves the latest compatible file for a numeric CurseForge mod ID.
func (c *CurseForge) Fetch(ctx context.Context, target, name, flavor string) (*Release, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, fmt.Errorf("%w: set CURSEFORGE_API_KEY to update CurseForge addons", ErrMissingAPIKey)
	}

	url := fmt.Sprintf("%s/%s", strings.TrimRight(c.BaseURL, "/"), strings.TrimSpace(target))
	var resp cfModResponse
	if err := c.Client.GetJSON(ctx, url, map[string]string{"x-api-key": c.APIKey}, &resp); err != nil {
		return nil, err
	}

	var downloadable []cfFile
	for _, f := range resp.Data.LatestFiles {
		if strings.TrimSpace(f.DownloadURL) != "" {
			downloadable = append(downloadable, f)
		}
	}
	if len(downloadable) == 0 {
		return nil, nil
	}

	selected := selectCurseForgeFile(downloadable, flavor)
	version := strings.TrimSpace(selected.DisplayName)
	if version == "" {
		version = strings.TrimSpace(selected.FileName)
	}
	if version == "" {
		return nil, nil
	}

	var md5Hex string
	for _, h := range selected.Hashes {
		if h.Algo == 2 && strings.TrimSpace(h.Value) != "" {
			md5Hex = strings.TrimSpace(h.Value)
			break
		}
	}

	return &Release{
		Name:        name,
		Provider:    config.ProviderCurseForge,
		Version:     version,
		DownloadURL: strings.TrimSpace(selected.DownloadURL),
		MD5:         md5Hex,
	}, nil
}

func selectCurseForgeFile(files []cfFile, flavor string) cfFile {
	typeID := curseForgeGameVersionTypeIDs[flavor]
	var flavorMatches []cfFile
	if typeID != 0 {
		for _, f := range files {
			for _, g := range f.SortableGameVersions {
				if g.GameVersionTypeID == typeID {
					flavorMatches = append(flavorMatches, f)
					break
				}
			}
		}
	}

	pool := files
	if len(flavorMatches) > 0 {
		pool = flavorMatches
	}

	var stable []cfFile
	for _, f := range pool {
		if f.ReleaseType == 1 {
			stable = append(stable, f)
		}
	}
	if len(stable) > 0 {
		pool = stable
	}

	sort.Slice(pool, func(i, j int) bool {
		return pool[i].FileDate > pool[j].FileDate
	})
	return pool[0]
}
