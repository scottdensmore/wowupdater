// Package cli implements the wowupdater command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/scottdensmore/wowupdater/internal/config"
	"github.com/scottdensmore/wowupdater/internal/state"
	"github.com/scottdensmore/wowupdater/internal/updater"
)

// Version is overridden at build time via -ldflags.
var Version = "2.0.0-dev"

type commonFlags struct {
	configPath  string
	wowPath     string
	flavor      string
	dryRun      bool
	force       bool
	concurrency int
	jsonOut     bool
}

// Run executes the CLI with args (excluding program name) and returns an exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runUpdate(ctx, nil, false, stdout, stderr)
	}

	switch args[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintf(stdout, "wowupdater %s\n", Version)
		return 0
	case "update":
		return runUpdate(ctx, args[1:], false, stdout, stderr)
	case "status", "check":
		return runUpdate(ctx, args[1:], true, stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "remove", "rm":
		return runRemove(args[1:], stdout, stderr)
	default:
		if strings.HasPrefix(args[0], "-") {
			return runUpdate(ctx, args, false, stdout, stderr)
		}
		fmt.Fprintf(stderr, "Unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `wowupdater - Fast, cross-platform World of Warcraft addon updater

Usage:
  wowupdater [command] [flags]

Commands:
  update    Check and install addon updates (default)
  status    Check for available updates without modifying files (alias: check)
  list      List configured addons and locally installed versions
  init      Create a starter addons.yaml configuration file
  add       Add an addon: wowupdater add <provider> <name> <id-or-repo>
  remove    Remove an addon: wowupdater remove [--purge] <name>
  version   Print version information
  help      Show this help message

Flags (update / status / list):
  -c, --config PATH       Path to YAML config file (default: addons.yaml)
  -p, --wowpath PATH      Path to WoW folder, flavor folder, or AddOns directory
  -f, --flavor FLAVOR     WoW flavor: retail, classic, classic_era, ptr, xptr, beta, classic_ptr
  -n, --dry-run           Check updates without downloading or extracting
      --force             Re-download and reinstall even if versions match
  -j, --concurrency N     Parallel download/check workers (default: 6)
      --json              Output machine-readable JSON

Environment Variables:
  WOW_PATH                Override default WoW installation directory
  CURSEFORGE_API_KEY      API key for CurseForge v1 API
  GITHUB_TOKEN            Optional GitHub token to raise API rate limits
`)
}

func bindCommonFlags(fs *flag.FlagSet, cfg *commonFlags) {
	fs.StringVar(&cfg.configPath, "config", "addons.yaml", "Path to YAML config")
	fs.StringVar(&cfg.configPath, "c", "addons.yaml", "Path to YAML config")
	fs.StringVar(&cfg.wowPath, "wowpath", "", "Path to WoW installation")
	fs.StringVar(&cfg.wowPath, "p", "", "Path to WoW installation")
	fs.StringVar(&cfg.flavor, "flavor", "", "WoW flavor")
	fs.StringVar(&cfg.flavor, "f", "", "WoW flavor")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "Dry run")
	fs.BoolVar(&cfg.dryRun, "n", false, "Dry run")
	fs.BoolVar(&cfg.force, "force", false, "Force reinstall")
	fs.IntVar(&cfg.concurrency, "concurrency", 6, "Parallel workers")
	fs.IntVar(&cfg.concurrency, "j", 6, "Parallel workers")
	fs.BoolVar(&cfg.jsonOut, "json", false, "JSON output")
}

func resolvePaths(cfg *config.Config, flags commonFlags) (string, string, error) {
	flavorInput := flags.flavor
	if strings.TrimSpace(flavorInput) == "" {
		flavorInput = cfg.Flavor
	}
	flavor, err := config.NormalizeFlavor(flavorInput)
	if err != nil {
		return "", "", err
	}

	wowPath := strings.TrimSpace(flags.wowPath)
	if wowPath == "" {
		wowPath = strings.TrimSpace(cfg.WoWPath)
	}
	if wowPath == "" {
		wowPath, err = config.DefaultWoWPath(runtime.GOOS)
		if err != nil {
			return "", "", err
		}
	}

	addonsDir, err := config.ResolveAddOnsDir(wowPath, flavor)
	if err != nil {
		return "", "", err
	}
	return addonsDir, flavor, nil
}

func runUpdate(ctx context.Context, args []string, forceDryRun bool, stdout, stderr io.Writer) int {
	var flags commonFlags
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bindCommonFlags(fs, &flags)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if forceDryRun {
		flags.dryRun = true
	}

	cfg, err := config.Load(flags.configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	addonsDir, flavor, err := resolvePaths(cfg, flags)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	specs := cfg.AllAddons()
	if !flags.jsonOut {
		fmt.Fprintf(stdout, "AddOns directory: %s (%s)\n", addonsDir, flavor)
	}
	if len(specs) == 0 {
		if flags.jsonOut {
			_, _ = io.WriteString(stdout, "[]\n")
		} else {
			fmt.Fprintln(stdout, "No addons configured.")
		}
		return 0
	}

	results, err := updater.Run(ctx, specs, updater.Options{
		AddOnsDir:   addonsDir,
		Flavor:      flavor,
		DryRun:      flags.dryRun,
		Force:       flags.force,
		Concurrency: flags.concurrency,
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	if flags.jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
		if hasErrors(results) {
			return 1
		}
		return 0
	}

	printResultsTable(stdout, results)
	if hasErrors(results) {
		return 1
	}
	return 0
}

func hasErrors(results []updater.Result) bool {
	for _, r := range results {
		if r.Status == updater.StatusError {
			return true
		}
	}
	return false
}

func printResultsTable(w io.Writer, results []updater.Result) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ADDON\tPROVIDER\tLOCAL\tREMOTE\tSTATUS")
	var updated, upToDate, available, skipped, failed int
	for _, r := range results {
		remote := r.RemoteVersion
		if remote == "" {
			remote = "-"
		}
		statusLabel := strings.ToUpper(strings.ReplaceAll(string(r.Status), "_", " "))
		if r.Error != "" {
			statusLabel = fmt.Sprintf("%s (%s)", statusLabel, r.Error)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Name, r.Provider, r.LocalVersion, remote, statusLabel)

		switch r.Status {
		case updater.StatusUpdated:
			updated++
		case updater.StatusUpToDate:
			upToDate++
		case updater.StatusUpdateAvailable:
			available++
		case updater.StatusSkipped:
			skipped++
		case updater.StatusError:
			failed++
		}
	}
	_ = tw.Flush()
	fmt.Fprintf(w, "\nSummary: %d updated, %d up to date, %d available, %d skipped, %d errors\n",
		updated, upToDate, available, skipped, failed)
}

func runList(args []string, stdout, stderr io.Writer) int {
	var flags commonFlags
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bindCommonFlags(fs, &flags)
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.Load(flags.configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	addonsDir, _, err := resolvePaths(cfg, flags)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	store, err := state.Load(addonsDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	specs := cfg.AllAddons()
	if flags.jsonOut {
		type listItem struct {
			config.AddonSpec
			InstalledVersion string `json:"installed_version,omitempty"`
		}
		items := make([]listItem, 0, len(specs))
		for _, s := range specs {
			items = append(items, listItem{
				AddonSpec:        s,
				InstalledVersion: store.Addons[s.Name].Version,
			})
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(items)
		return 0
	}

	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ADDON\tPROVIDER\tTARGET\tINSTALLED")
	for _, s := range specs {
		ver := "(not installed)"
		if rec, ok := store.Addons[s.Name]; ok && rec.Version != "" {
			ver = rec.Version
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Name, s.Provider, s.Target, ver)
	}
	_ = tw.Flush()
	return 0
}

func runInit(args []string, stdout, stderr io.Writer) int {
	var configPath string
	var force bool
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&configPath, "config", "addons.yaml", "Path to config file")
	fs.StringVar(&configPath, "c", "addons.yaml", "Path to config file")
	fs.BoolVar(&force, "force", false, "Overwrite an existing valid config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if !force {
		if _, err := os.Stat(configPath); err == nil {
			fmt.Fprintf(stderr, "Error: %s already exists (pass --force to overwrite)\n", configPath)
			return 1
		}
	} else if _, err := config.Load(configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	if err := os.WriteFile(configPath, []byte(config.DefaultStarterYAML()), 0o644); err != nil {
		fmt.Fprintf(stderr, "Error writing %s: %v\n", configPath, err)
		return 1
	}
	fmt.Fprintf(stdout, "Created %s\n", configPath)
	return 0
}

func runAdd(args []string, stdout, stderr io.Writer) int {
	var configPath string
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&configPath, "config", "addons.yaml", "Path to config file")
	fs.StringVar(&configPath, "c", "addons.yaml", "Path to config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	rest := fs.Args()
	if len(rest) != 3 {
		fmt.Fprintln(stderr, "Usage: wowupdater add [-c addons.yaml] <provider> <name> <id-or-repo>")
		return 2
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		cfg = &config.Config{Flavor: "retail"}
	}

	if err := cfg.AddAddon(rest[0], rest[1], rest[2]); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := config.Save(configPath, cfg); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Added %s (%s: %s) to %s\n", rest[1], strings.ToLower(rest[0]), rest[2], configPath)
	return 0
}

func runRemove(args []string, stdout, stderr io.Writer) int {
	var flags commonFlags
	var purge bool
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bindCommonFlags(fs, &flags)
	fs.BoolVar(&purge, "purge", false, "Delete tracked addon folders from AddOns directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	rest := fs.Args()
	if len(rest) != 1 {
		fmt.Fprintln(stderr, "Usage: wowupdater remove [--purge] [-c addons.yaml] <name>")
		return 2
	}
	name := rest[0]

	cfg, err := config.Load(flags.configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	removed, err := cfg.RemoveAddon(name)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if !removed {
		fmt.Fprintf(stderr, "Addon %q not found in %s\n", name, flags.configPath)
		return 1
	}

	if err := config.Save(flags.configPath, cfg); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed %s from %s\n", name, flags.configPath)

	if purge {
		addonsDir, _, err := resolvePaths(cfg, flags)
		if err != nil {
			fmt.Fprintf(stderr, "Error resolving AddOns dir for purge: %v\n", err)
			return 1
		}
		store, err := state.Load(addonsDir)
		if err != nil {
			fmt.Fprintf(stderr, "Error loading state: %v\n", err)
			return 1
		}
		for k, rec := range store.Addons {
			if strings.EqualFold(k, name) {
				for _, folder := range rec.Folders {
					clean := filepath.Clean(folder)
					if clean == "." || clean == ".." || strings.Contains(clean, string(filepath.Separator)) {
						continue
					}
					_ = os.RemoveAll(filepath.Join(addonsDir, clean))
				}
				delete(store.Addons, k)
			}
		}
		if err := state.Save(addonsDir, store); err != nil {
			fmt.Fprintf(stderr, "Error saving state: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Purged local folders for %s\n", name)
	}
	return 0
}
