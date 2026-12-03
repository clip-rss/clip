package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/i18n"
	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

// SettingsService 应用设置相关的绑定方法。
type SettingsService struct {
	operations lifetime.Group
	ctx        context.Context
	store      *store.Store
	platform   SettingsPlatform
	sched      *scheduler.Scheduler

	// proxyAppliers 是代理设置的下游接收者：抓取用的 fetcher.Client，以及软件更新
	// 用的 updatesrc.Proxy。两者都要收到变更，否则会出现「抓 feed 走代理、下更新包
	// 不走」这种一半生效的状态。
	proxyAppliers []ProxyApplier

	// onChanged 设置变更后的观察者，由 SyncService 注入以触发 debounce 推送。
	// 为 nil 表示没人关心（未配置同步、或单测里不需要）。
	//
	// 用观察者而不是让 SettingsService 直接依赖 SyncService：后者要依赖前者
	// （拉取得经 UpdateSettings 才能下发间隔到订阅源与调度器），双向依赖会成环。
	//
	// ⚠️ 用接口而非 func()：wails3 generate bindings 会扫描 Service 的全部字段，
	// 遇到函数类型就报「function types are not supported by encoding/json」。
	// 该字段既不导出也不参与序列化，警告纯属噪音，但会出现在每次生成里。
	onChanged SettingsObserver
}

// ProxyApplier 接收代理设置变更的一方。
//
// *fetcher.Client 与 *updatesrc.Proxy 都以这个签名暴露 SetProxy，因此无需适配层。
type ProxyApplier interface {
	SetProxy(host string, port int)
}

// SettingsObserver 关心设置变更的一方。由 SyncService 实现。
//
// 方法有意不导出：同包内未导出方法即可满足接口，而导出方法会被 wails3
// 生成成前端绑定（见 sync.go 生命周期一节的说明）。
type SettingsObserver interface {
	notifySettingsChanged()
}

// NewSettingsService 创建 SettingsService。
//
// appliers 是代理设置的接收者（抓取客户端、更新下载源），可传 nil 值，逐个跳过。
func NewSettingsService(st *store.Store, sch *scheduler.Scheduler, appliers ...ProxyApplier) *SettingsService {
	return NewSettingsServiceWithPlatform(st, sch, defaultSettingsPlatform(), appliers...)
}

type SettingsPlatform interface {
	BackupDestination(language string) (string, error)
	RestoreSource(language string) (string, error)
	Emit(name string, data any)
}

func NewSettingsServiceWithPlatform(st *store.Store, sch *scheduler.Scheduler, platform SettingsPlatform, appliers ...ProxyApplier) *SettingsService {
	return &SettingsService{store: st, sched: sch, platform: platform, proxyAppliers: appliers}
}

// ObserveSettings 把 o 注册为 svc 的设置变更观察者。
//
// ⚠️ 写成包级函数而非 SettingsService 的方法，是因为 wails3 会把 Service 上
// **每一个导出方法**都生成成前端可调用的绑定。这是装配期的接线，只该由 main 调用，
// 不该出现在前端 API 里（而且它的接口参数也无法序列化，会一直报警告）。
// 包级函数不参与 Service 绑定，同时仍能访问未导出字段。
//
// 只应在应用装配阶段调用，不是线程安全的。
func ObserveSettings(svc *SettingsService, o SettingsObserver) {
	svc.onChanged = o
}

// GetSettings 读取全局设置（未持久化时返回默认值）。
func (s *SettingsService) GetSettings() (store.Settings, error) {
	return s.store.GetSettings()
}

// UpdateSettings 保存全局设置；间隔变化时同步应用到全部现有订阅源和调度器。
func (s *SettingsService) UpdateSettings(settings store.Settings) error {
	current, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	intervalChanged := current.DefaultUpdateInterval != settings.DefaultUpdateInterval
	if intervalChanged {
		err = s.store.UpdateSettingsAndFeedIntervals(settings)
	} else {
		err = s.store.UpdateSettings(settings)
	}
	if err != nil {
		return err
	}
	// 记录变更的字段名（不含值）：theme/language/proxy 等的变更是排障时的关键线索，
	// 只记名字避免把 proxyHost 之类的值写进日志。
	if changed := changedSettingsFields(current, settings); len(changed) > 0 {
		logging.Printf("settings", "changed: %s", strings.Join(changed, ", "))
	}
	if s.sched != nil && settings.DefaultUpdateInterval >= 0 {
		s.sched.SetDefaultInterval(time.Duration(settings.DefaultUpdateInterval) * time.Minute)
	}
	for _, applier := range s.proxyAppliers {
		if applier != nil {
			applier.SetProxy(settings.ProxyHost, settings.ProxyPort)
		}
	}
	// 放在最后：只有设置确实落库并生效了才通知，否则会推送一份没保存成功的配置。
	if s.onChanged != nil {
		s.onChanged.notifySettingsChanged()
	}
	return nil
}

// changedSettingsFields 返回 old→cur 之间发生变化的字段名（用 json tag，回退字段名）。
//
// 只返回名字、不返回值：日志用于排障，字段名足以定位，而值里可能有 proxyHost 之类
// 不宜落盘的信息。用反射遍历以便将来新增 Settings 标量字段时自动覆盖。
func changedSettingsFields(old, cur store.Settings) []string {
	var changed []string
	ov, cv := reflect.ValueOf(old), reflect.ValueOf(cur)
	t := ov.Type()
	for i := 0; i < t.NumField(); i++ {
		if ov.Field(i).Interface() != cv.Field(i).Interface() {
			name := t.Field(i).Tag.Get("json")
			if name == "" {
				name = t.Field(i).Name
			}
			changed = append(changed, name)
		}
	}
	return changed
}

// TestProxy 测试代理连通性：用指定代理请求一个测试 URL，成功返回 nil。
func (s *SettingsService) TestProxy(host string, port int) error {
	return TestProxyContext(s.ctx, s, host, port)
}

// TestProxyContext lets a native settings window cancel its connectivity test.
func TestProxyContext(parent context.Context, s *SettingsService, host string, port int) error {
	ctx, done, err := s.operations.Begin(parent)
	if err != nil {
		return err
	}
	defer done()
	if host == "" || port <= 0 {
		return errors.New(i18n.T(backendLanguage(s.store), "proxy.invalid"))
	}
	proxyURL := fmt.Sprintf("http://%s:%d", host, port)
	u, err := url.Parse(proxyURL)
	if err != nil {
		return i18n.Error(backendLanguage(s.store), "proxy.invalidAddress", err)
	}
	transport := &http.Transport{Proxy: http.ProxyURL(u)}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}

	// 使用一个可靠的测试地址检测连通性
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.google.com", nil)
	resp, err := client.Do(req)
	if err != nil {
		return i18n.Error(backendLanguage(s.store), "proxy.connectionFailed", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return errors.New(i18n.T(backendLanguage(s.store), "proxy.badStatus", resp.Status))
	}
	return nil
}

// DatabasePath 返回数据库文件路径，供设置面板「数据管理」展示。
func (s *SettingsService) DatabasePath() string {
	return s.store.Path()
}

// ClearCache 清理缓存：删除已读且未收藏的文章并回收空间，返回删除条数。
func (s *SettingsService) ClearCache() (int64, error) {
	return s.store.PruneReadItems()
}

// GetCacheStats 返回当前可清理缓存的统计信息（文章数 + 预计可释放字节数）。
func (s *SettingsService) GetCacheStats() (store.CacheStats, error) {
	return s.store.GetCacheStats()
}

// BackupDatabase 弹出保存对话框，让用户选择位置后备份数据库。
// 用户取消时返回 (false, nil)；成功返回 (true, nil)。
func (s *SettingsService) BackupDatabase() (bool, error) {
	ctx, done, err := s.operations.Begin(s.ctx)
	if err != nil {
		return false, err
	}
	defer done()
	if s.platform == nil {
		return false, errors.New(i18n.T(backendLanguage(s.store), "app.unavailable"))
	}
	dest, err := s.platform.BackupDestination(backendLanguage(s.store))
	if err != nil {
		return false, err
	}
	if dest == "" {
		return false, nil // 用户取消
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := s.store.BackupTo(dest); err != nil {
		return false, err
	}
	return true, nil
}

// DatabaseRestoreProgressEvent 恢复数据库的进度事件名（前端用）。
const DatabaseRestoreProgressEvent = "database:restore:progress"

// RestoreDatabase 弹出打开对话框选择备份文件，校验后暂存为待恢复库，
// 实际换库在下次启动生效（前端据此提示用户重启）。
// 用户取消时返回 (false, nil)；暂存成功返回 (true, nil)。
//
// 暂存期间按 store.RestorePhase* 阶段推送进度事件：校验段是一次不可切分的
// quick_check（大库上占绝大部分耗时且无法细分），复制段有确定的字节百分比。
func (s *SettingsService) RestoreDatabase() (bool, error) {
	ctx, done, err := s.operations.Begin(s.ctx)
	if err != nil {
		return false, err
	}
	defer done()
	if s.platform == nil {
		return false, errors.New(i18n.T(backendLanguage(s.store), "app.unavailable"))
	}
	src, err := s.platform.RestoreSource(backendLanguage(s.store))
	if err != nil {
		return false, err
	}
	if src == "" {
		return false, nil // 用户取消
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := s.store.StageRestore(src, func(phase string, copied, total int64) {
		if ctx.Err() == nil {
			emitRestoreProgress(s.platform, phase, copied, total)
		}
	}); err != nil {
		return false, err
	}
	return true, nil
}

func StopSettingsRequests(s *SettingsService) {
	if s != nil {
		s.operations.Stop()
	}
}

// emitRestoreProgress 推一条恢复进度事件。percent 由后端算好，
// 前端无需知道 total 为 0（拿不到源文件大小时）该如何兜底。
func emitRestoreProgress(platform SettingsPlatform, phase string, copied, total int64) {
	if platform == nil {
		return
	}
	percent := 0
	if total > 0 {
		percent = int(copied * 100 / total)
	}
	if percent > 100 {
		percent = 100
	}
	platform.Emit(DatabaseRestoreProgressEvent, map[string]any{
		"phase":   phase,
		"copied":  copied,
		"total":   total,
		"percent": percent,
	})
}
