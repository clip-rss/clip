// desktopprobe exercises native desktop capabilities without user data.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
)

func main() {
	smoke := flag.Bool("smoke", false, "exit after native window initialization; does not send a notification")
	updateSmoke := flag.Bool("update-smoke", false, "open disabled-update native window and exit; no network or install")
	badgeSmoke := flag.Bool("badge-smoke", false, "set and clear taskbar overlay, log API results and exit")
	updateScenario := flag.Bool("update-scenario-smoke", false, "open in-memory available-update scenario and exit without downloading")
	flag.Parse()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(filepath.Dir(exe), "desktop-probe-data"))
	mygo.Use(native.New(updater.Options{DisableAutomaticChecks: true, Language: "zh-Hans"}))
	source := &probeUpdateSource{}
	mygo.Updater.SetSource(source)
	var status atomic.Value
	var rendered atomic.Bool
	var badgeFailed atomic.Bool
	var scenarioFailed atomic.Bool
	status.Store("尚未发送测试通知")
	mygo.App.WhenReady(func() {
		var win *mygo.Window
		var note *mygo.Notification
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: "Clip phase 01 — desktop capability probe", Width: 680, Height: 420,
			Content: ui.View(func(c *ui.Context) {
				rendered.Store(true)
				ui.Column(c).Fill().Padding(24).Gap(16).Children(func() {
					ui.Text(c, "系统通知与点击恢复探针").FontSize(24)
					ui.Text(c, "仅测试当前进程。点击发送后最小化窗口，再点击系统通知，检查窗口恢复及下方状态。冷启动恢复另行验证。").Wrap()
					ui.Text(c, fmt.Sprintf("框架报告通知支持：%t", mygo.NotificationsSupported()))
					if ui.Button(c, "发送测试通知").Clicked() {
						if note != nil {
							note.Close()
						}
						note = mygo.NewNotification(mygo.NotificationOptions{ID: "clip-phase01-probe", Title: "Clip 阶段 01 测试", Body: "点击恢复测试窗口，不涉及真实文章。", Silent: true})
						note.OnClick(func() {
							status.Store("已收到通知点击；已请求恢复并聚焦窗口")
							log.Print("notification clicked")
							win.Restore()
							win.Show()
							win.Focus()
							win.Invalidate()
						})
						if err := note.Show(); err != nil {
							status.Store("发送失败：" + err.Error())
						} else {
							status.Store("系统接口已接受；请核对实际显示与点击")
						}
						log.Print(status.Load())
					}
					if ui.Button(c, "清理测试通知").Clicked() {
						if note != nil {
							note.Close()
							note = nil
						}
						status.Store("测试通知已清理")
					}
					ui.Text(c, status.Load().(string)).Wrap()
					ui.Text(c, fmt.Sprintf("隔离更新功能启用：%t；进度场景仅生成内存字节并中断，没有安装包", mygo.Updater.Enabled())).Wrap()
					ui.Row(c).Gap(8).Children(func() {
						for mode, label := range []string{"更新检查失败", "已是最新版本", "发现测试版本", "进度与中断重试"} {
							ui.Button(c, label).OnClick(func() { source.mode.Store(int32(mode)); updater.CheckForUpdates() })
						}
					})
					ui.Row(c).Gap(12).Children(func() {
						for _, show := range []bool{true, false} {
							label := "显示任务栏红点"
							if !show {
								label = "清除任务栏红点"
							}
							ui.Button(c, label).OnClick(func() {
								if err := setProbeBadge(win.NativeHandle(), show); err != nil {
									status.Store("任务栏适配失败：" + err.Error())
								} else {
									status.Store("任务栏接口调用成功；请核对红点实际显示/清除")
								}
							})
						}
					})
					ui.Text(c, "红点使用独立 Windows ITaskbarList3 适配；系统任务栏设置可能隐藏叠加图标，需实机核对。").Wrap()
				})
			}),
		})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			if note != nil {
				note.Close()
			}
		})
		log.Print("desktop capability window ready")
		if *updateScenario {
			source.mode.Store(2)
			updater.CheckForUpdates()
			time.AfterFunc(3*time.Second, func() {
				log.Printf("update scenario enabled=%t checks=%d windows=%d", mygo.Updater.Enabled(), source.checks.Load(), len(mygo.Windows()))
				if !mygo.Updater.Enabled() || source.checks.Load() == 0 || len(mygo.Windows()) < 2 {
					scenarioFailed.Store(true)
				}
				mygo.App.Quit()
			})
		}
		if *badgeSmoke {
			time.AfterFunc(time.Second, func() {
				for _, show := range []bool{true, false} {
					err := setProbeBadge(win.NativeHandle(), show)
					if err != nil {
						badgeFailed.Store(true)
					}
					log.Printf("taskbar overlay show=%t result=%v", show, err)
				}
				mygo.App.Quit()
			})
		}
		if *updateSmoke {
			updater.CheckForUpdates()
			time.AfterFunc(3*time.Second, func() {
				log.Printf("update probe window count=%d", len(mygo.Windows()))
				mygo.App.Quit()
			})
		}
		if *smoke {
			time.AfterFunc(2*time.Second, func() { mygo.App.Quit() })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if *smoke && !rendered.Load() {
		log.Fatal("desktop probe did not render")
	}
	if *badgeSmoke && badgeFailed.Load() {
		log.Fatal("taskbar overlay API smoke failed")
	}
	if *updateScenario && scenarioFailed.Load() {
		log.Fatal("update scenario did not execute")
	}
}
