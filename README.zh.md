<div align="center">

<img src="applogo.png" alt="Clip Logo" width="128" />

# Clip

**简单好用的跨平台 RSS 阅读器** —— 支持 macOS / Windows，专注于快速浏览与阅读。

<img alt="Static Badge" src="https://img.shields.io/badge/Go-1.27.3-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/mygo-v0.9.2-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/SQLite-1.52%20%28modernc%29-blue.svg"> <img alt="Static Badge" src="https://img.shields.io/badge/UI-Go%20native-00ADD8.svg">

简体中文 | [繁體中文](README.zh-TW.md) | [English](README.md)

</div>

## 截图

<div align="center">

<img src="screenshot/screenshot_1.png" alt="Clip 截图 1" width="49%" />
<img src="screenshot/screenshot_2.png" alt="Clip 截图 2" width="49%" />

</div>

## 主要功能

- **三栏布局**：左侧源/文件夹树 · 中间文章列表 · 右侧阅读视图
- **订阅管理**：添加订阅源、分类整理、OPML 导入导出
- **定时抓取**：RSS / Atom 解析，后台定时自动刷新
- **专注阅读**：全文阅读视图 + 无干扰专注模式
- **快速检索**：覆盖标题、摘要与笔记的全局全文搜索
- **笔记记录**：为文章添加笔记，随时回顾
- **桌面通知**：新文章到达提醒，支持 macOS Dock / Windows 任务栏角标
- **键盘驱动**：完善的快捷键系统
- **主题与国际化**：浅色 / 深色 / 跟随系统，支持多语言
- **性能与离线**：轻量列表查询、本地缓存、离线可读

## 从源码构建

界面为纯 Go 原生实现，无需 Node、pnpm 或 WebView 工具链。

### 1. 准备开发环境

| 依赖 | 版本要求 | 安装方式 |
|:-----|:---------|:---------|
| Go | 1.27.3 | https://go.dev/dl/（`go.mod` 同步声明） |
| mygo CLI | v0.9.2 | 由 `go.mod` 的 `tool` 指令固定 |

平台额外要求：

- **macOS**：安装 Xcode Command Line Tools —— `xcode-select --install`
- **Windows**：无需 WebView2 运行时（`mygo_nowebview`），只需 Go 工具链

### 2. 克隆并拉取依赖

```bash
git clone https://github.com/clip-rss/clip.git
cd clip
go mod download
```

### 3. 开发模式

```bash
# Windows（PowerShell）
$env:GOFLAGS='-tags=mygo_nowebview'
$env:CLIP_MYGO_DEV_DATA_DIR='.plan/mygo-dev'
go tool mygo dev

# macOS / Linux（mygo_nowebview 标签仅适用于 Windows）
CLIP_MYGO_DEV_DATA_DIR=.plan/mygo-dev go tool mygo dev
```

> 开发构建必须使用隔离数据目录，不会触碰真实用户数据目录（Windows 上为 `%AppData%/clip`）。

在 macOS 13 及以上版本，首次需要显示未读角标时，系统可能请求授权。`Clip Dev` 与正式版 `Clip` 的通知权限独立，可以在「系统设置 → 通知」中分别管理图标标记。

### 4. 编译与打包

```bash
# 当前平台的开发构建
GOFLAGS=-tags=mygo_nowebview go tool mygo build

# 生产构建（Windows）
GOFLAGS=-tags=production,mygo_nowebview go tool mygo build -platform windows/amd64

# 在其他系统上跨平台构建未签名的 macOS .app 候选
GOFLAGS=-tags=production go tool mygo build -platform darwin/arm64 -skip-dmg
```

产物输出到 `bin/mygo/<os>-<arch>/`，例如 Windows 构建为
`bin/mygo/windows-amd64/Clip.exe`。Windows 上可运行 `scripts/build-release.ps1`，
一次生成生产二进制、安装程序、更新 zip、`SHA256SUMS` 与 `metadata.json` 到 `bin/dist/`。

macOS 上可运行 `scripts/build-release-macos.sh`，生成签名的 `.app`、`.dmg`、
更新 zip、`SHA256SUMS` 与 `metadata-macos.json` 到 `bin/dist/`（需在 Mac 上执行）。
传入 `--notarize <keychain-profile>` 可对应用与磁盘映像进行公证并装订票据；
公证还需要 Developer ID 身份（`--sign` 或 `macos.signingIdentity`）。
请先运行 Windows 脚本，再在 Mac 上运行 macOS 脚本：后者会把自身条目合并进
已有的 `SHA256SUMS`，而 Windows 脚本会重写该文件。

### 5. 测试

```bash
go test ./...
go test -tags production ./...
go vet ./...
go tool mygo vet ./cmd
```

## LICENSE

[MIT](LICENSE)
