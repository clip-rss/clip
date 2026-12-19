## 0.11.0

#### 2026-12-19

### 新增
- 正文栏新增 AI 文章摘要
- 文章列表栏新增回到顶部按钮
- 侧栏文件夹右键菜单新增「刷新文件夹内订阅」

### 修复
- 修复某些站点「获取原文」出现乱码的问题
- 修复 macOS 更新包因 AppleDouble 元数据导致签名失效的问题

### 优化
- 设置、字体库、阅读设定弹层等控件接入液态玻璃效果
- 移除阅读背景配色选项与单源时的批量删除菜单项
- 部分 UI 优化

### New Features
- Added AI article summaries in the reader
- Added a back-to-top button to the article list
- Folders now offer "Refresh feeds in folder" in the sidebar context menu

### Bug Fixes
- Fixed garbled full-text extraction on some sites
- Fixed macOS update zips having invalid signatures due to AppleDouble metadata

### Improvements
- Applied liquid glass to settings, font library and reading settings popover controls
- Removed the reading background option and the batch-delete menu item for a single feed
- Miscellaneous UI polish

### 新增
- 正文欄新增 AI 文章摘要
- 文章列表欄新增回到頂部按鈕
- 側欄資料夾右鍵選單新增「重新整理資料夾內訂閱」

### 修復
- 修正某些站點「取得原文」出現亂碼的問題
- 修正 macOS 更新套件因 AppleDouble 中繼資料導致簽章失效的問題

### 優化
- 設定、字型庫、閱讀設定彈出面板等控制項套用液態玻璃效果
- 移除閱讀背景配色選項與單一訂閱源時的批次刪除選單項目
- 部分 UI 最佳化

## 0.10.0

#### 2026-12-13

### 新增
- 全面迁移到原生界面，不再依赖系统 WebView
- 新增液态玻璃效果
- 点击系统通知直接定位到对应订阅源
- 设置 › 通知新增 macOS 签名帮助说明

### 修复
- 修复 Windows 偶发「无法在设置线程模式后对其加以更改」提示
- 已下载字体改为显示字体名称
- 修复 macOS 启动后 Dock 未读徽标未恢复的问题

### 优化
- 视觉细节与旧版对齐
- 重新组织语言包与业务服务代码，移除前端工程

### New Features
- Fully migrated to a native interface that no longer depends on the system WebView
- Added a liquid glass effect
- Clicking a system notification jumps to its feed
- Settings › Notifications now explains the macOS code-signing requirement

### Bug Fixes
- Fixed the occasional "cannot change the thread mode after it has been set" toast on Windows
- Installed fonts now show their font names
- Fixed the macOS unread Dock badge not being restored on startup

### Improvements
- Visual details aligned with the previous design
- Reorganised message catalogs and business services, and removed the frontend project

### 新增
- 全面遷移到原生介面，不再依賴系統 WebView
- 新增液態玻璃效果
- 點擊系統通知直接定位到對應訂閱源
- 設定 › 通知新增 macOS 簽章說明

### 修復
- 修復 Windows 偶發「無法在設定執行緒模式後對其加以變更」提示
- 已下載字型改為顯示字型名稱
- 修復 macOS 啟動後 Dock 未讀標記未還原的問題

### 優化
- 視覺細節與舊版對齊
- 重新組織語言檔與業務服務程式碼，移除前端專案

## 0.9.0

#### 2026-11-07

### 新增
- 新增字体库：可下载并应用字体

### New Features
- Added a font library: download and apply fonts

### 新增
- 新增字型庫：可下載並套用字型

## 0.8.0

#### 2026-10-12

### 新增
- 专注模式新增独立的阅读设置：字体、字号、行高、背景可单独调整，与阅读区互不影响
- 新增「返回上一个阅读位置」：点击正文里的目录项或引用锚点跳转后，可一键回到跳转前的位置
- 正文里的目录项与引用锚点现在可以点击跳转，相对链接改由系统浏览器打开
- 新增日志记录功能

### 修复
- 修复点击正文里的锚点链接（如目录项）会导致阅读区崩溃的问题
- 修复正文的 `id` 属性被清洗掉、导致目录与引用锚点跳不过去的问题
- 修复专注模式下按 Esc 会同时关闭设置菜单并退出专注模式的问题

### 优化
- 阅读字号改为连续调节
- 专注模式正文改为铺满窗口，不再固定
- 专注模式阅读区滚动条改为常显，链接悬停预览只对外部链接显示
- 备份「保留版本数」范围调整
- 侧边栏刷新中的悬停提示文案优化
- 部分 UI 优化

### New Features
- Focus mode now has its own reading settings: font, size, line height and background are adjustable independently of the reading view
- Added "Back to previous position": after jumping to a table-of-contents or citation anchor, one click returns you to where you were
- Table-of-contents entries and citation anchors in article bodies are now clickable, and relative links open in the system browser
- Added file logging

### Bug Fixes
- Fixed the reading view crashing when clicking an anchor link (such as a table-of-contents entry) inside an article
- Fixed `id` attributes being stripped from article bodies, which made table-of-contents and citation anchors unclickable
- Fixed Esc in focus mode closing the settings menu and exiting focus mode at the same time

### Improvements
- Reading font size is now continuously adjustable
- Focus mode body text now fills the window instead of being a fixed width
- The focus mode scrollbar is always visible, and the link hover preview only shows for external links
- Adjusted the backup "keep versions" range
- Improved the sidebar hint shown while refreshing
- Minor UI polish

### 新增
- 專注模式新增獨立的閱讀設定：字型、字級、行高、背景可單獨調整，與閱讀區互不影響
- 新增「返回上一個閱讀位置」：點擊正文的目錄項目或引用錨點跳轉後，可一鍵回到跳轉前的位置
- 正文的目錄項目與引用錨點現在可以點擊跳轉，相對連結改由系統瀏覽器開啟
- 新增日誌記錄功能

### 修復
- 修復點擊正文的錨點連結（如目錄項目）會導致閱讀區崩潰的問題
- 修復正文的 `id` 屬性被清洗掉、導致目錄與引用錨點跳不過去的問題
- 修復專注模式下按 Esc 會同時關閉設定選單並退出專注模式的問題

### 優化
- 閱讀字級改為連續調整
- 專注模式正文改為鋪滿視窗，不再固定
- 專注模式閱讀區捲軸改為常駐，連結懸停預覽只對外部連結顯示
- 備份「保留版本數」範圍調整
- 側邊欄更新中的懸停提示文案優化
- 部分 UI 優化

## 0.7.0

#### 2026-09-23

### 新增
- 支持获取原文正文：RSS 只给摘要的源可一键提取全文，并可在文章摘要与全文之间手动切换
- 正文视频支持播放
- 文章列表新增「有笔记」筛选
- 支持清理单独订阅源的已读文章

### 修复
- 修复正文图片因防盗链无法加载的问题
- 修复部分订阅源图标无法加载的问题
- 修复 XML 非法字符导致订阅源解析失败的问题
- 修复文章阅读顺序颠倒的问题
- 修复星标筛选与星标切换异常的问题
- 修复重复导入 OPML 时分类重复的问题
- 修复重复订阅源的提示文案错误的问题

### 优化
- 更新间隔提示文案优化
- 正文为空时显示空状态提示
- Windows 平台可从「关于」版本号处手动检查更新
- 统一过渡动画
- 移除侧栏主题切换按钮
- 部分 UI 与文案优化

### New Features
- Extract the full text for sources that only publish summaries, and switch manually between the summary and the full text
- Play videos embedded in articles
- Added a "Has note" filter to the article list
- Clean up read articles for an individual feed

### Bug Fixes
- Fixed article images failing to load due to hotlink protection
- Fixed some feed icons failing to load
- Fixed feeds failing to parse because of illegal XML characters
- Fixed the reversed article reading order
- Fixed the starred filter and star toggling
- Fixed duplicated categories when re-importing an OPML file
- Fixed the incorrect wording shown for duplicate feeds

### Improvements
- Improved the update interval wording
- Show an empty state when an article has no body
- Check for updates manually from the version number in "About" on Windows
- Unified transition animations
- Removed the sidebar theme toggle
- Minor UI and copy polish

### 新增
- 支援取得原文正文：僅提供摘要的來源可一鍵擷取全文，並可在文章摘要與全文之間手動切換
- 正文影片支援播放
- 文章列表新增「有筆記」篩選
- 支援清理單一訂閱來源的已讀文章

### 修復
- 修復正文圖片因防盜連無法載入的問題
- 修復部分訂閱來源圖示無法載入的問題
- 修復 XML 非法字元導致訂閱來源解析失敗的問題
- 修復文章閱讀順序顛倒的問題
- 修復星號篩選與星號切換異常的問題
- 修復重複匯入 OPML 時分類重複的問題
- 修復重複訂閱來源的提示文案錯誤的問題

### 優化
- 更新間隔提示文案優化
- 正文為空時顯示空狀態提示
- Windows 平台可從「關於」版本號處手動檢查更新
- 統一轉場動畫
- 移除側欄主題切換按鈕
- 部分 UI 與文案優化

## 0.6.2

#### 2026-09-13

### 优化
- 数据库恢复时显示实时进度
- 订阅源按未读数量排序拆分为升序和降序
- 调整右键菜单项

### Improvements
- Display real-time progress when restoring the database
- Split feed sorting by unread count into ascending and descending options
- Adjust context menu items

### 優化
- 資料庫還原時顯示即時進度
- 訂閱來源依未讀數量排序拆分為升冪和降冪
- 調整右鍵選單項目

## 0.6.1

#### 2026-09-07

### 修复
- 修复文章正文可能出现乱码的问题
- 修复订阅源信息弹窗中链接的开启方式

### Bug Fixes
- Fixed article body text occasionally displaying garbled characters
- Fixed the way links open in the feed info dialog

### 修復
- 修復文章正文可能出現亂碼的問題
- 修復訂閱來源資訊彈窗中連結的開啟方式

## 0.6.0

#### 2026-09-05

### 新增
- 侧栏支持订阅源排序
- 文章列表支持按时间排序
- 新增查看订阅源信息功能
- 设置新增「无障碍」分区

### 优化
- 部分 UI 优化

### New Features
- Sidebar feeds can be sorted
- Article list can be sorted by time
- Added the ability to view feed info
- Added an "Accessibility" section in settings

### Improvements
- Minor UI polish

### 新增
- 側欄支援訂閱源排序
- 文章列表支援依時間排序
- 新增查看訂閱來源資訊功能
- 設定新增「無障礙」分區

### 優化
- 部分 UI 優化

## 0.5.0

#### 2026-09-02

### 新增
- 文章列表默认筛选改为「全部」
- 侧栏未读角标接近单源上限时将变色提醒

### 修复
- 修复自动刷新时选中文章被重置、阅读被打断的问题
- 修复搜索结果点击后未在阅读器中打开的问题

### 优化
- 部分 UI 优化

### New Features
- The article list filter now defaults to "All"
- The sidebar unread badge changes color as a feed approaches its item cap

### Bug Fixes
- Fixed auto refresh resetting the selected article and interrupting reading
- Fixed search results not opening in the reader when clicked

### Improvements
- Minor UI polish

### 新增
- 文章列表預設篩選改為「全部」
- 側欄未讀角標接近單源上限時將變色提醒

### 修復
- 修復自動重新整理時選中文章被重置、閱讀被打斷的問題
- 修復搜尋結果點擊後未在閱讀器中開啟的問題

### 優化
- 部分 UI 優化

## 0.4.0

#### 2026-09-01

### 新增
- 侧栏支持多选批量删除订阅源，右键菜单新增「删除全部出错订阅源」
- 支持从远程 OPML 链接导入订阅；批量导入改为事务式并显示进度，过程中侧栏逐步合并结果
- 新增应用内 toast 通知；后端错误改为以可读文案弹出，多条提示堆叠展示、悬停展开
- 刷新时对应订阅源显示加载动画
- 侧栏标题旁显示订阅源数量
- 抓取请求伪装为浏览器流量，降低被站点反爬拦截的概率
- 全局刷新间隔：移除 15 分钟选项，新增 2 小时

### 修复
- 修复摘要类订阅源多条条目共用同一链接时只保存部分文章的问题

### New Features
- Multi-select batch deletion of feeds in the sidebar, plus a context-menu action to delete all errored feeds at once
- Import subscriptions from a remote OPML URL; bulk import is now transactional with progress events, and the sidebar merges results incrementally during import
- Added in-app toast notifications; backend errors now surface as readable toasts that stack and expand on hover
- A per-feed spinner shows while that feed is refreshing
- Feed count shown next to the sidebar header title
- HTTP requests now masquerade as browser traffic to reduce blocking by anti-bot protection
- Refresh interval options: removed 15 minutes, added 2 hours

### Bug Fixes
- Fixed digest feeds storing only some entries when multiple entries share the same URL

### 新增
- 側欄支援多選批次刪除訂閱源，右鍵選單新增「刪除全部出錯訂閱源」
- 支援從遠端 OPML 連結匯入訂閱；批次匯入改為交易式並顯示進度，過程中側欄逐步合併結果
- 新增應用內 toast 通知；後端錯誤改為以可讀文字彈出，多條提示堆疊顯示、懸停展開
- 重新整理時對應訂閱源顯示載入動畫
- 側欄標題旁顯示訂閱源數量
- 抓取請求偽裝為瀏覽器流量，降低被網站反爬攔截的機率
- 全域重新整理間隔：移除 15 分鐘選項，新增 2 小時

### 修復
- 修復摘要類訂閱源多條條目共用同一連結時只儲存部分文章的問題

## 0.3.0

#### 2026-08-23

### 新增
- 更新下载失败时可改用浏览器下载安装包
- 无新版时更新日志读取本地缓存

### 修复
- 修复慢速网络下软件更新几乎必然下载失败的问题，现已支持断点续传与自动重试
- 修复代理设置对软件更新与更新日志抓取不生效的问题
- 修复更新失败时提示显示为内部错误代码而非可读文案的问题
- 修复更新日志显示为 Markdown 原文而非渲染后内容的问题

### New Features
- Added a browser fallback for downloading the installer when an update download fails
- Added local caching of the changelog when no update is available

### Bug Fixes
- Fixed update downloads almost always failing on slow networks; resumable downloads and automatic retries are now supported
- Fixed the proxy setting not applying to software updates or changelog fetches
- Fixed update failures showing an internal error code instead of a readable message
- Fixed the changelog rendering as raw Markdown instead of formatted text

### 新增
- 更新下載失敗時可改用瀏覽器下載安裝套件
- 無新版時更新日志讀取本機快取

### 修復
- 修復慢速網路下軟體更新幾乎必然下載失敗的問題，現已支援續傳與自動重試
- 修復代理伺服器設定對軟體更新與更新日志抓取不生效的問題
- 修復更新失敗時提示顯示為內部錯誤代碼而非可讀文案的問題
- 修復更新日志顯示為 Markdown 原文而非轉譯後內容的問題

## 0.2.0

#### 2026-08-21

### 新增
- 新增下载文章内图片
- 新增显示文章主题标签
- 新增历史搜索关键词
- 新增繁体中文

### 修复
- 修复某些站点（如 36kr）因反爬验证导致订阅无法更新的问题
- 修复图片查看器按钮的提示在英文界面下显示中文的问题

### 优化
- 统一了部分图标的风格
- 优化了部分 UI 样式

### New Features
- Added image download from articles
- Added article topic tags
- Added recent search keyword history
- Added Traditional Chinese

### Bug Fixes
- Fixed subscriptions on some sites (e.g. 36kr) failing to update due to anti-bot verification
- Fixed image viewer button tooltips showing Chinese text in the English UI

### Improvements
- Unified the style of some icons
- Polished some UI styles

### 新增
- 新增下載文章內圖片
- 新增顯示文章主題標籤
- 新增歷史搜尋關鍵詞
- 新增繁體中文

### 修復
- 修復某些站點（如 36kr）因反爬蟲驗證導致訂閱無法更新的問題
- 修復圖片檢視器按鈕的提示在英文介面下顯示中文的問題

### 優化
- 統一了部分圖示的風格
- 優化了部分 UI 樣式

## 0.1.0

#### 2026-08-12

First release

