// Package provider fetches addon release metadata from WoWInterface, GitHub, and CurseForge.
package provider

import (
	"context"
	"errors"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
)

// ErrMissingAPIKey is returned when a provider requires an API key that is not configured.
var ErrMissingAPIKey = errors.New("API key not configured")

// Release describes a downloadable addon release from an upstream provider.
type Release struct {
	Name        string
	Provider    string
	Version     string
	DownloadURL string
	MD5         string
}

// Provider fetches the latest compatible Release for an addon target.
type Provider interface {
	Fetch(ctx context.Context, target, name, flavor string) (*Release, error)
}

// DefaultRegistry builds the standard map of supported addon providers.
func DefaultRegistry(client *httpclient.Client) map[string]Provider {
	return map[string]Provider{
		config.ProviderWoWInterface: NewWoWInterface(client),
		config.ProviderGitHub:       NewGitHub(client),
		config.ProviderCurseForge:   NewCurseForge(client),
	}
}
