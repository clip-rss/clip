<div align="center">

<img src="applogo.png" alt="Clip Logo" width="128" />

# Clip

**A simple, cross-platform RSS reader** — for macOS / Windows, built for fast browsing and distraction-free reading.

<img alt="Static Badge" src="https://img.shields.io/badge/Go-1.27.3-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/mygo-v0.11.1-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/SQLite-1.52%20%28modernc%29-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/UI-Go%20native-00ADD8.svg">

[简体中文](README.zh.md) | [繁體中文](README.zh-TW.md) | English

</div>

## Screenshots

<div align="center">

<img src="screenshot/screenshot_1.png" alt="Clip screenshot 1" width="49%" />
<img src="screenshot/screenshot_2.png" alt="Clip screenshot 2" width="49%" />

</div>

## Features

- **Three-column layout**: source/folder tree · article list · reading view
- **Subscription management**: add feeds, organize into folders, OPML import/export
- **Scheduled fetching**: RSS / Atom parsing with background auto-refresh
- **Focused reading**: full-text reading view + distraction-free focus mode
- **Fast search**: global full-text search across titles, summaries, and notes
- **Notes**: attach notes to articles for later review
- **Desktop notifications**: new-article alerts, macOS Dock / Windows taskbar badges
- **Keyboard driven**: a complete set of shortcuts
- **Theme & i18n**: light / dark / follow-system, multilingual support
- **Performance & offline**: lightweight list queries, local cache, readable offline

## Building from Source

The UI is fully native Go; no Node, pnpm or webview toolchain is required.

### 1. Prepare the Development Environment

| Dependency | Version | Install |
|:-----------|:--------|:--------|
| Go | 1.27.3 | https://go.dev/dl/ (also declared in `go.mod`) |
| mygo CLI | v0.11.1 | pinned via the `tool` directive in `go.mod` |

Platform-specific requirements:

- **macOS**: install Xcode Command Line Tools — `xcode-select --install`
- **Windows**: no WebView2 runtime required (`mygo_nowebview`), Go toolchain only

### 2. Clone and Fetch Dependencies

```bash
git clone https://github.com/clip-rss/clip.git
cd clip
go mod download
```

### 3. Development Mode

```bash
# Windows (PowerShell)
$env:GOFLAGS='-tags=mygo_nowebview'
$env:CLIP_MYGO_DEV_DATA_DIR='.plan/mygo-dev'
go tool mygo dev

# macOS / Linux (the mygo_nowebview tag only applies to Windows)
CLIP_MYGO_DEV_DATA_DIR=.plan/mygo-dev go tool mygo dev
```

> Dev builds require an isolated data directory; they never touch the real
> user data directory (`%AppData%/clip` on Windows).

On macOS 13 and later, the system may ask for permission when Clip first needs
to show an unread Dock badge. `Clip Dev` has separate notification settings
from `Clip`; manage its badge in System Settings → Notifications.

### 4. Build & Package

```bash
# Development binary for the current platform
GOFLAGS=-tags=mygo_nowebview go tool mygo build

# Production build (Windows)
GOFLAGS=-tags=production,mygo_nowebview go tool mygo build -platform windows/amd64

# Unsigned macOS .app candidate, cross-built from another OS
GOFLAGS=-tags=production go tool mygo build -platform darwin/arm64 -skip-dmg
```

Artifacts are written under `bin/mygo/<os>-<arch>/`; for example, the Windows
build is `bin/mygo/windows-amd64/Clip.exe`. On Windows,
`scripts/build-release.ps1` builds the production binary, installer, update zip,
`SHA256SUMS` and `metadata.json` into `bin/dist/`.

On macOS, `scripts/build-release-macos.sh` builds the signed `.app`, `.dmg`,
the updater zip, `SHA256SUMS` and `metadata-macos.json` into `bin/dist/`; it
must run on a Mac. Pass `--notarize <keychain-profile>` to notarize and staple
the app and disk image; notarization also needs a Developer ID identity
(`--sign` or `macos.signingIdentity`). Run the Windows script first, then the
macOS script on a Mac: the macOS script merges its entries into an existing
`SHA256SUMS`, while the Windows script rewrites the file.

### 5. Tests

```bash
go test ./...
go test -tags production ./...
go vet ./...
go tool mygo vet ./cmd
```

## License

[MIT](LICENSE)
