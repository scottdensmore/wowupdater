package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/httpclient"
)

// WoWInterface fetches addon metadata from the MMOUI JSON API.
type WoWInterface struct {
	Client  *httpclient.Client
	BaseURL string
}

type wowInterfaceEntry struct {
	UID        string `json:"UID"`
	UIVersion  string `json:"UIVersion"`
	UIMD5      string `json:"UIMD5"`
	UIDownload string `json:"UIDownload"`
}

// NewWoWInterface creates a WoWInterface provider using the production MMOUI endpoint.
func NewWoWInterface(client *httpclient.Client) *WoWInterface {
	return &WoWInterface{
		Client:  client,
		BaseURL: "https://api.mmoui.com/v3/game/WOW/filedetails",
	}
}

// Fetch retrieves the latest release metadata for a numeric WoWInterface file ID.
func (w *WoWInterface) Fetch(ctx context.Context, target, name, _ string) (*Release, error) {
	url := fmt.Sprintf("%s/%s.json", strings.TrimRight(w.BaseURL, "/"), strings.TrimSpace(target))
	var entries []wowInterfaceEntry
	if err := w.Client.GetJSON(ctx, url, nil, &entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}

	entry := entries[0]
	if strings.TrimSpace(entry.UIDownload) == "" || strings.TrimSpace(entry.UIVersion) == "" {
		return nil, nil
	}

	return &Release{
		Name:        name,
		Provider:    config.ProviderWoWInterface,
		Version:     strings.TrimSpace(entry.UIVersion),
		DownloadURL: strings.TrimSpace(entry.UIDownload),
		MD5:         strings.TrimSpace(entry.UIMD5),
	}, nil
}
