package main

// 除了文字、光标和必要的导航，尽可能让人感受不到编辑器的存在。
//
// 从一次写作看 Folio
//   入口在 ui/window.go。journal 按本地日期定位 YYYY/MM/YYYY-MM-DD.md。
//   markdown 只处理单篇文档。移植自 ArcMD 的能力和删减范围见 markdown/doc.go。
//   ui/app.go 合并保存请求，workspace/session.go 取快照，workspace/save.go 负责写盘。
//
// 数据去向
//   正文和 template.md 留在工作区。系统配置目录 Folio/session.json 保存路径、
//   偏好和阅读位置，不能恢复未保存正文。撤销历史随编辑会话保留在内存中。
//   ui/controls.go 从工作区读取图片，网页链接交给系统处理。git/commit.go
//   调用本机 Git，推送会带上当前分支此前尚未推送的提交。
// 普通目录也能完整写作。未配置日记目录或 Git 时不阻塞编辑。
// 应用接收文档变更并安排自动保存，用户主动请求时才提交并推送。
//
// 首次启动引导添加工作区。再次启动恢复上次工作区、文档、光标和滚动位置。
// 只有能通过系统或全局快捷键唤回时才隐藏窗口，否则走保存退出流程。
// ⌘Q 处理待保存内容后完全退出并释放全局快捷键。保存失败时保留正文供用户处理。
// 不设置常驻菜单栏图标。

import (
	"github.com/Annouimo/Folio/ui"
	"github.com/egoist/mygo"
	view "github.com/egoist/mygo/ui"
	"log"
	"os"
	"path/filepath"
)

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	a := ui.New(filepath.Join(dir, "Folio", "session.json"))
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !a.Quit() {
			e.PreventDefault()
			if a.Window != nil {
				a.Window.Show()
			}
		}
	})
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.Window != nil {
			a.Window.Show()
			a.Window.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		item := func(name, key string, fn func()) *mygo.MenuItem {
			return &mygo.MenuItem{Label: name, Accelerator: key, Click: func(_ *mygo.MenuItem, _ *mygo.Window) { a.Window.Update(fn) }}
		}
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: "Folio", Submenu: []*mygo.MenuItem{item("设置…", "CmdOrCtrl+Comma", a.SettingsPanel), {Role: mygo.RoleQuit}}},
			{Label: "文件", Submenu: []*mygo.MenuItem{item("保存", "CmdOrCtrl+S", a.SaveDocument), item("重新载入…", "", a.ReloadDocument)}},
			{Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu}}))
		opts := mygo.WindowOptions{Title: "Folio", Width: 1180, Height: 800, MinWidth: 760, MinHeight: 480, StateKey: "folio", Content: view.View(a.View)}
		if view.Cmd == view.Super {
			opts.TitleBarStyle = mygo.TitleBarHidden
			opts.TrafficLightPosition = &mygo.Point{X: 18, Y: 16}
		}
		a.Window = mygo.NewWindow(opts)
		a.Window.OnClose(func(e *mygo.CloseEvent) {
			if !a.Closing() {
				e.PreventDefault()
				if a.CanReopen() {
					a.Window.Hide()
				} else {
					mygo.App.Quit()
				}
			}
		})
		a.Start()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
