# WoWUpdater

[![CI](https://github.com/scottdensmore/wowupdater/actions/workflows/ci.yml/badge.svg)](https://github.com/scottdensmore/wowupdater/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/License-zlib-blue)

A fast, single-binary **World of Warcraft** addon updater written in Go. Configure your addons in a clean `addons.yaml` file and update across **Retail**, **Classic**, **Classic Era**, and **PTR/Beta** clients in parallel.

---

## Features

- **Single Cross-Platform Binary** — Runs natively on macOS (Apple Silicon & Intel), Windows, and Linux with zero runtime dependencies.
- **Parallel Updates** — Fetches metadata and downloads addon updates concurrently with configurable worker pools.
- **Multi-Provider Support** — Supports **WoWInterface**, **GitHub Releases**, and **CurseForge** from one unified config.
- **Flavor-Aware Path Resolution** — Automatically targets `_retail_`, `_classic_`, `_classic_era_`, `_ptr_`, `_xptr_`, `_beta_`, or `_classic_ptr_`.
- **Safe Pure-Go Extraction** — Built-in `archive/zip` extraction with Zip Slip path-traversal protection and MD5 checksum verification.
- **Clean CLI & State Tracking** — Tracks installed versions and extracted folders in `.wowupdater-state.json`, with `--dry-run`, `status`, `list`, `add`, `remove --purge`, and `--json` output.

---

## Installation

### Build from source

Requires Go 1.23 or newer:

```sh
git clone https://github.com/scottdensmore/wowupdater.git
cd wowupdater
go build -o wowupdater ./cmd/wowupdater
```

Or install directly into `$GOPATH/bin`:

```sh
go install github.com/scottdensmore/wowupdater/cmd/wowupdater@latest
```

---

## Quick Start

1. **Create or edit `addons.yaml`** (or run `wowupdater init`):

   ```yaml
   flavor: retail

   wowinterface:
     BigWigs: "5086"

   github:
     Details: Tercioo/Details-Damage-Meter

   curseforge:
     WeakAuras: "65387"
   ```

2. **Check for available updates** (dry run):

   ```sh
   ./wowupdater status
   ```

3. **Install / update all configured addons**:

   ```sh
   ./wowupdater update
   ```

---

## Migrating from the Ruby updater

Back up your old `addons.yaml` before migrating it. The Go CLI rejects files
containing `WoWinterface`, `Ace`, or `UiWoWnet` instead of silently skipping
those sections or rewriting the file.

- Move `WoWinterface` entries into the lowercase `wowinterface` section. If
  both sections already exist, combine them and resolve duplicate names.
- For `Ace` and `UiWoWnet` entries, look up each add-on on a supported
  provider and use that provider's current ID or repository slug. Do not
  copy the old IDs into a different provider's section unchanged.
- Keep the backup for any entry you cannot migrate. After updating a copy,
  use `wowupdater list -c path/to/migrated.yaml` to review it.

---

## Commands

| Command | Description |
| --- | --- |
| `wowupdater update` *(default)* | Download and install available addon updates |
| `wowupdater status` *(alias `check`)* | Check for updates without modifying any files |
| `wowupdater list` | Show configured addons and locally installed versions |
| `wowupdater init` | Generate a starter `addons.yaml` file |
| `wowupdater add <provider> <name> <target>` | Add an addon to `addons.yaml` |
| `wowupdater remove [--purge] <name>` | Remove an addon from `addons.yaml` (and optionally delete its folders) |
| `wowupdater version` | Print the `wowupdater` version |

### Common Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-c`, `--config` | `addons.yaml` | Path to YAML configuration file |
| `-p`, `--wowpath` | OS default | Path to WoW install, a `_flavor_` folder, or `Interface/AddOns` |
| `-f`, `--flavor` | `retail` | Target client flavor (`retail`, `classic`, `classic_era`, `ptr`, `xptr`, `beta`, `classic_ptr`) |
| `-n`, `--dry-run` | `false` | Check for updates without downloading or extracting |
| `--force` | `false` | Reinstall addons even if local and remote versions match |
| `-j`, `--concurrency` | `6` | Number of parallel workers |
| `--json` | `false` | Emit machine-readable JSON output |

---

## Providers & Environment Variables

| Provider | Config Value | Notes |
| --- | --- | --- |
| `wowinterface` | Numeric file ID (e.g. `"5086"`) | Uses public MMOUI JSON API; verifies MD5 automatically |
| `github` | `owner/repo` slug | Selects flavor-appropriate `.zip` release asset; optional `GITHUB_TOKEN` raises rate limits |
| `curseforge` | Numeric mod ID | Uses CurseForge v1 API; requires `CURSEFORGE_API_KEY` env var |

### Default WoW Paths

- **macOS:** `/Applications/World of Warcraft/<flavor>/Interface/AddOns`
- **Windows:** `C:\Program Files (x86)\World of Warcraft\<flavor>\Interface\AddOns`
- **Override:** Pass `-p /path/to/wow` or set `WOW_PATH` in your environment.

---

## Development

Run the full test suite and race detector:

```sh
go vet ./...
go test -race -v ./...
```
