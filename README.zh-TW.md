<div align="center">

<img src="applogo.png" alt="Clip Logo" width="128" />

# Clip

**簡單好用的跨平台 RSS 閱讀器** —— 支援 macOS / Windows，專注於快速瀏覽與閱讀。

<img alt="Static Badge" src="https://img.shields.io/badge/Go-1.27.3-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/mygo-v0.9.2-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/SQLite-1.52%20%28modernc%29-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/UI-Go%20native-00ADD8.svg">

[简体中文](README.zh.md) | 繁體中文 | [English](README.md)

</div>

## 螢幕截圖

<div align="center">

<img src="screenshot/screenshot_1.png" alt="Clip 螢幕截圖 1" width="49%" />
<img src="screenshot/screenshot_2.png" alt="Clip 螢幕截圖 2" width="49%" />

</div>

## 主要功能

- **三欄式佈局**：左側來源／資料夾樹狀清單 · 中間文章清單 · 右側閱讀檢視
- **訂閱管理**：新增訂閱來源、分類整理、OPML 匯入匯出
- **定時抓取**：RSS / Atom 解析，背景定時自動更新
- **專注閱讀**：全文閱讀檢視 + 無干擾專注模式
- **快速搜尋**：涵蓋標題、摘要與筆記的全域全文搜尋
- **筆記記錄**：為文章加上筆記，隨時回顧
- **桌面通知**：新文章到達提醒，支援 macOS Dock / Windows 工作列圖示標記
- **鍵盤驅動**：完善的快速鍵系統
- **主題與國際化**：淺色 / 深色 / 跟隨系統，支援多語言
- **效能與離線**：輕量清單查詢、本機快取、離線可讀

## 從原始碼建置

介面為純 Go 原生實作，無需 Node、pnpm 或 WebView 工具鏈。

### 1. 準備開發環境

| 相依套件 | 版本要求 | 安裝方式 |
|:---------|:---------|:---------|
| Go | 1.27.3 | https://go.dev/dl/（`go.mod` 同步宣告） |
| mygo CLI | v0.9.2 | 由 `go.mod` 的 `tool` 指令固定 |

平台額外要求：

- **macOS**：安裝 Xcode Command Line Tools —— `xcode-select --install`
- **Windows**：無需 WebView2 執行階段（`mygo_nowebview`），只需 Go 工具鏈

### 2. 複製儲存庫並拉取相依套件

```bash
git clone https://github.com/clip-rss/clip.git
cd clip
go mod download
```

### 3. 開發模式

```bash
# Windows（PowerShell）
$env:GOFLAGS='-tags=mygo_nowebview'
$env:CLIP_MYGO_DEV_DATA_DIR='.plan/mygo-dev'
go tool mygo dev

# macOS / Linux（mygo_nowebview 標籤僅適用於 Windows）
CLIP_MYGO_DEV_DATA_DIR=.plan/mygo-dev go tool mygo dev
```

> 開發建置必須使用隔離資料目錄，不會碰觸真實使用者資料目錄（Windows 上為 `%AppData%/clip`）。

在 macOS 13 及以上版本，首次需要顯示未讀角標時，系統可能要求授權。`Clip Dev` 與正式版 `Clip` 的通知權限各自獨立，可在「系統設定 → 通知」中分別管理圖示標記。

### 4. 編譯與打包

```bash
# 目前平台的開發建置
GOFLAGS=-tags=mygo_nowebview go tool mygo build

# 生產建置（Windows）
GOFLAGS=-tags=production,mygo_nowebview go tool mygo build -platform windows/amd64

# 在其他系統上跨平台建置未簽章的 macOS .app 候選
GOFLAGS=-tags=production go tool mygo build -platform darwin/arm64 -skip-dmg
```

產物輸出到 `bin/mygo/<os>-<arch>/`，例如 Windows 建置為
`bin/mygo/windows-amd64/Clip.exe`。Windows 上可執行 `scripts/build-release.ps1`，
一次產生生產執行檔、安裝程式、更新 zip、`SHA256SUMS` 與 `metadata.json` 到 `bin/dist/`。

macOS 上可執行 `scripts/build-release-macos.sh`，產生簽章的 `.app`、`.dmg`、
更新 zip、`SHA256SUMS` 與 `metadata-macos.json` 到 `bin/dist/`（須在 Mac 上執行）。
傳入 `--notarize <keychain-profile>` 可對應用程式與磁碟映像進行公證並裝訂票據；
公證還需要 Developer ID 身分（`--sign` 或 `macos.signingIdentity`）。
請先執行 Windows 指令碼，再於 Mac 上執行 macOS 指令碼：後者會將自身項目合併進
既有的 `SHA256SUMS`，而 Windows 指令碼會重寫該檔案。

### 5. 測試

```bash
go test ./...
go test -tags production ./...
go vet ./...
go tool mygo vet ./cmd
```

## LICENSE

[MIT](LICENSE)
