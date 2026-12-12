package main

// Folio 协调 MyGo 窗口、工作区和独立 Markdown 编辑器。
// 普通目录也能完整写作。未配置日记目录或 Git 时不阻塞编辑。
// 应用接收文档变更并安排自动保存，用户主动请求时才提交并推送。
//
// 首次启动引导添加工作区。再次启动恢复上次工作区、文档、光标和滚动位置。
// ⌘W 关闭窗口，保留应用和已启用的全局 ⌘J。再次唤起时恢复窗口。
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
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "Folio", Submenu: []*mygo.MenuItem{{Role: mygo.RoleQuit}}}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleWindowMenu}}))
		a.Window = mygo.NewWindow(mygo.WindowOptions{Title: "Folio", Width: 1180, Height: 800, MinWidth: 760, MinHeight: 480, StateKey: "folio", TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 18, Y: 20}, Content: view.View(a.View)})
		a.Window.OnClose(func(e *mygo.CloseEvent) {
			if !a.Closing() {
				e.PreventDefault()
				a.Window.Hide()
			}
		})
		a.Start()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
