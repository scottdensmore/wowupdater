// Package config loads, saves, and resolves WoWUpdater configuration and addon paths.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ProviderWoWInterface = "wowinterface"
	ProviderGitHub       = "github"
	ProviderCurseForge   = "curseforge"
)

var validFlavors = map[string]string{
	"retail":      "_retail_",
	"classic":     "_classic_",
	"classic_era": "_classic_era_",
	"ptr":         "_ptr_",
	"xptr":        "_xptr_",
	"beta":        "_beta_",
	"classic_ptr": "_classic_ptr_",
}

// Config represents the YAML configuration file (addons.yaml).
type Config struct {
	Flavor       string            `yaml:"flavor,omitempty"`
	WoWPath      string            `yaml:"wowpath,omitempty"`
	WoWInterface map[string]string `yaml:"wowinterface,omitempty"`
	GitHub       map[string]string `yaml:"github,omitempty"`
	CurseForge   map[string]string `yaml:"curseforge,omitempty"`
}

// AddonSpec identifies a configured addon and its upstream provider target.
type AddonSpec struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Target   string `json:"target"`
}

// Load reads and parses a YAML configuration file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	// Capture unrecognized top-level keys rather than letting the legacy
	// provider sections disappear during a load/save round trip.
	var doc struct {
		Config `yaml:",inline"`
		Extra  map[string]yaml.Node `yaml:",inline"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	var legacy []string
	for _, name := range []string{"WoWinterface", "Ace", "UiWoWnet"} {
		if _, exists := doc.Extra[name]; exists {
			legacy = append(legacy, name)
		}
	}
	if len(legacy) > 0 {
		return nil, fmt.Errorf("parse config %s: legacy addons configuration (sections: %s); "+
			"back up the file and migrate manually: move WoWinterface entries to wowinterface, "+
			"and find supported provider IDs for Ace and UiWoWnet entries",
			path, strings.Join(legacy, ", "))
	}
	return &doc.Config, nil
}

// Save writes the configuration back to disk as clean YAML.
func Save(path string, cfg *Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create config directory: %w", err)
		}
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// DefaultStarterYAML returns a starter addons.yaml template.
func DefaultStarterYAML() string {
	return `# World of Warcraft AddOns configuration
#
# Providers:
#   wowinterface: numeric file ID from wowinterface.com (e.g. BigWigs: "5086")
#   github:       owner/repo slug publishing .zip release assets
#   curseforge:   numeric mod ID (requires CURSEFORGE_API_KEY environment variable)

flavor: retail

wowinterface:
  BigWigs: "5086"
  # DeadlyBossMods: "8814"

github:
  # Details: Tercioo/Details-Damage-Meter
  # ElvUI: tukui-org/ElvUI

curseforge:
  # WeakAuras: "65387"
`
}

// AllAddons returns all configured addons sorted deterministically by provider then name.
func (c *Config) AllAddons() []AddonSpec {
	if c == nil {
		return nil
	}

	var specs []AddonSpec
	appendSection := func(provider string, entries map[string]string) {
		names := make([]string, 0, len(entries))
		for name := range entries {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool {
			return strings.ToLower(names[i]) < strings.ToLower(names[j])
		})
		for _, name := range names {
			target := strings.TrimSpace(entries[name])
			if target == "" {
				continue
			}
			specs = append(specs, AddonSpec{
				Name:     name,
				Provider: provider,
				Target:   target,
			})
		}
	}

	appendSection(ProviderWoWInterface, c.WoWInterface)
	appendSection(ProviderGitHub, c.GitHub)
	appendSection(ProviderCurseForge, c.CurseForge)
	return specs
}

// AddAddon adds or updates an addon entry under the given provider.
func (c *Config) AddAddon(provider, name, target string) error {
	p := strings.ToLower(strings.TrimSpace(provider))
	n := strings.TrimSpace(name)
	t := strings.TrimSpace(target)
	if n == "" || t == "" {
		return errors.New("addon name and target must be non-empty")
	}

	switch p {
	case ProviderWoWInterface:
		if c.WoWInterface == nil {
			c.WoWInterface = make(map[string]string)
		}
		c.WoWInterface[n] = t
	case ProviderGitHub:
		if c.GitHub == nil {
			c.GitHub = make(map[string]string)
		}
		c.GitHub[n] = t
	case ProviderCurseForge:
		if c.CurseForge == nil {
			c.CurseForge = make(map[string]string)
		}
		c.CurseForge[n] = t
	default:
		return fmt.Errorf("unknown provider %q (expected wowinterface, github, or curseforge)", provider)
	}
	return nil
}

// RemoveAddon removes an addon by name (case-insensitive) from any provider section.
func (c *Config) RemoveAddon(name string) (bool, error) {
	target := strings.TrimSpace(name)
	if target == "" {
		return false, errors.New("addon name must be non-empty")
	}

	removed := false
	deleteFrom := func(m map[string]string) {
		for k := range m {
			if strings.EqualFold(k, target) {
				delete(m, k)
				removed = true
			}
		}
	}

	deleteFrom(c.WoWInterface)
	deleteFrom(c.GitHub)
	deleteFrom(c.CurseForge)
	return removed, nil
}

// NormalizeFlavor maps friendly flavor names to World of Warcraft folder names.
func NormalizeFlavor(flavor string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(flavor))
	if key == "" {
		return "_retail_", nil
	}
	if dir, ok := validFlavors[key]; ok {
		return dir, nil
	}
	if strings.HasPrefix(key, "_") && strings.HasSuffix(key, "_") && len(key) > 2 {
		return key, nil
	}
	return "", fmt.Errorf("unknown WoW flavor %q (expected retail, classic, classic_era, ptr, xptr, beta, or classic_ptr)", flavor)
}

// DefaultWoWPath returns the default World of Warcraft base installation path for the given OS.
func DefaultWoWPath(goos string) (string, error) {
	if envPath := strings.TrimSpace(os.Getenv("WOW_PATH")); envPath != "" {
		return envPath, nil
	}
	if goos == "" {
		goos = runtime.GOOS
	}

	switch goos {
	case "darwin":
		return "/Applications/World of Warcraft", nil
	case "windows":
		x86 := `C:\Program Files (x86)\World of Warcraft`
		if _, err := os.Stat(x86); err == nil {
			return x86, nil
		}
		prog := `C:\Program Files\World of Warcraft`
		if _, err := os.Stat(prog); err == nil {
			return prog, nil
		}
		return x86, nil
	default:
		return "", fmt.Errorf("cannot auto-detect WoW path on %s; pass --wowpath or set WOW_PATH", goos)
	}
}

// ResolveAddOnsDir resolves the final Interface/AddOns directory from a base path,
// a flavor folder (e.g. _retail_), or a direct AddOns path.
func ResolveAddOnsDir(wowpath, flavor string) (string, error) {
	resolvedFlavor, err := NormalizeFlavor(flavor)
	if err != nil {
		return "", err
	}

	cleaned := filepath.Clean(strings.TrimSpace(wowpath))
	if cleaned == "" || cleaned == "." {
		return "", errors.New("wowpath cannot be empty")
	}

	base := filepath.Base(cleaned)
	if strings.EqualFold(base, "AddOns") {
		return cleaned, nil
	}
	if strings.HasPrefix(base, "_") && strings.HasSuffix(base, "_") && len(base) > 2 {
		return filepath.Join(cleaned, "Interface", "AddOns"), nil
	}
	return filepath.Join(cleaned, resolvedFlavor, "Interface", "AddOns"), nil
}
