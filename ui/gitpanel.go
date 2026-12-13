package ui

import (
	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
	"path/filepath"
	"strings"
)

// 仅列表滚动，切换选择时不重建说明输入框。失败后保留选项与手写内容。
// 提交成功后重试仅推送原有提交，避免重复生成提交。
func (a *App) gitPanel() {
	p := a.p
	u.Column().Style(s.Padding(0, 24, 22, 24), s.Gap(12), s.Grow(1), s.MinHeight(0)).Children(func() {
		if a.busy {
			label(a.phase, 15, p.accent)
			return
		}
		r := &a.review
		label(r.Branch+"   →   "+r.Target, 14, p.muted)
		retry := a.pending != nil && a.pending.Root == r.Root
		if a.gitError != "" {
			u.Column().Style(s.MaxHeight(76), s.Overflow(s.Clip)).Children(func() {
				u.Text(strings.TrimSpace(a.gitError)).Style(s.FontSize(13), s.TextColor(p.ink)).Tooltip(a.gitError)
			})
		}
		if retry || len(r.Changes) == 0 {
			title, button := "没有未提交的文件", "推送当前提交"
			if retry {
				title = "已在本地提交，尚未推送"
				button = "重试推送"
			}
			label(title, 15, p.ink)
			u.Spacer()
			u.PrimaryButton(button).OnClick(func() { a.submit(true) })
			return
		}
		rev := u.NewSignal(0)
		u.ScrollView().TrackScroll(a.gitScroll).Style(s.Grow(1), s.MinHeight(0), s.Background(p.bar.Alpha(.55)), s.Radius(10)).Children(func() {
			for i, c := range r.Changes {
				on := u.NewSignal(c.Selected)
				u.Watch(on.Get, func(v, prev bool) {
					if v == r.Changes[i].Selected {
						return
					}
					r.Changes[i].Selected = v
					if a.space().Journal && a.field.Peek() == a.suggested {
						a.suggested = r.Suggest()
						a.field.Set(a.suggested)
					}
					rev.Set(rev.Peek() + 1)
				})
				status, color := "修改", p.accent
				switch c.Kind {
				case "?", "A":
					status = "新增"
					color = p.ink.Mix(s.Hex("#428756"), .62)
				case "D":
					status = "删除"
					color = p.ink.Mix(s.Hex("#c04c44"), .65)
				}
				u.Row().Style(s.Height(43), s.NoShrink(true), s.Padding(0, 12), s.Align(s.Center), s.Gap(10), s.Hover(s.Background(p.accent.Alpha(.08)))).Children(func() {
					u.Checkbox(on, "").Label("选择 " + c.Path)
					u.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Height(s.Fill)).Tooltip(c.Path).OnClick(func() { on.Set(!on.Peek()) }).Children(func() {
						u.Text(filepath.Base(c.Path)).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(14), s.FontWeight(600), s.TextColor(p.ink))
						if dir := filepath.Dir(c.Path); dir != "." {
							label(dir, 12, p.muted)
						}
						u.Spacer()
						label(status, 13, color)
					})
				})
			}
		})
		label("提交说明", 13, p.muted)
		input := u.TextInput(a.field).Placeholder("概括所选文件的改动")
		input.Style(s.Height(38), s.Width(s.Fill), s.Background(p.bar), s.TextColor(p.ink))
		input.Focus()
		u.Row().Style(s.Justify(s.End)).Children(func() {
			u.PrimaryButton("确认提交并推送").Disabled(func() bool { rev.Get(); return !r.CanCommit(a.field.Get()) }).OnClick(func() { a.submit(false) })
		})
	})
}
