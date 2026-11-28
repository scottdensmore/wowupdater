package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
)

// GitHub fetches latest release assets from GitHub Releases.
type GitHub struct {
	Client  *httpclient.Client
	BaseURL string
	Token   string
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

var (
	reEra     = regexp.MustCompile(`classic[_-]?era|vanilla|[_-]era\b`)
	reClassic = regexp.MustCompile(`classic|cata|mop|wrath|tbc`)
	reRetail  = regexp.MustCompile(`retail|mainline`)
)

// NewGitHub creates a GitHub Releases provider.
func NewGitHub(client *httpclient.Client) *GitHub {
	return &GitHub{
		Client:  client,
		BaseURL: "https://api.github.com/repos",
		Token:   strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
	}
}

// Fetch retrieves the latest GitHub release zip asset for owner/repo.
func (g *GitHub) Fetch(ctx context.Context, target, name, flavor string) (*Release, error) {
	repo := strings.Trim(strings.TrimSpace(target), "/")
	url := fmt.Sprintf("%s/%s/releases/latest", strings.TrimRight(g.BaseURL, "/"), repo)

	headers := map[string]string{
		"Accept": "application/vnd.github+json",
	}
	if g.Token != "" {
		headers["Authorization"] = "Bearer " + g.Token
	}

	var rel githubRelease
	if err := g.Client.GetJSON(ctx, url, headers, &rel); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, nil
	}

	var zips []githubAsset
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".zip") && strings.TrimSpace(a.BrowserDownloadURL) != "" {
			zips = append(zips, a)
		}
	}
	if len(zips) == 0 {
		return nil, nil
	}

	selected := selectGitHubAsset(zips, flavor)
	return &Release{
		Name:        name,
		Provider:    config.ProviderGitHub,
		Version:     strings.TrimSpace(rel.TagName),
		DownloadURL: strings.TrimSpace(selected.BrowserDownloadURL),
	}, nil
}

func selectGitHubAsset(zips []githubAsset, flavor string) githubAsset {
	var full []githubAsset
	for _, a := range zips {
		if !strings.Contains(strings.ToLower(a.Name), "-nolib") {
			full = append(full, a)
		}
	}
	pool := zips
	if len(full) > 0 {
		pool = full
	}

	switch flavor {
	case "_classic_era_":
		for _, a := range pool {
			if reEra.MatchString(strings.ToLower(a.Name)) {
				return a
			}
		}
	case "_classic_":
		for _, a := range pool {
			lower := strings.ToLower(a.Name)
			if reClassic.MatchString(lower) && !reEra.MatchString(lower) {
				return a
			}
		}
	default:
		for _, a := range pool {
			if reRetail.MatchString(strings.ToLower(a.Name)) {
				return a
			}
		}
		for _, a := range pool {
			lower := strings.ToLower(a.Name)
			if !reClassic.MatchString(lower) && !reEra.MatchString(lower) {
				return a
			}
		}
	}
	return pool[0]
}
