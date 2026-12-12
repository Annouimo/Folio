package ui

import (
	"bytes"
	"fmt"
	git "github.com/Annouimo/Folio/git"
	"github.com/Annouimo/Folio/markdown"
	"github.com/Annouimo/Folio/workspace"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) images(d *workspace.Session) func(string) image.Image {
	root, document := d.Root, d.Path
	cache := map[string]image.Image{}
	return func(name string) image.Image {
		if im, ok := cache[name]; ok {
			return im
		}
		cache[name] = nil
		path, err := url.PathUnescape(name)
		if err != nil || filepath.IsAbs(path) {
			return nil
		}
		path = filepath.Join(filepath.Dir(document), path)
		if !filepath.IsLocal(path) {
			return nil
		}
		r, err := os.OpenRoot(root)
		if err != nil {
			return nil
		}
		defer r.Close()
		info, err := r.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
			return nil
		}
		f, err := r.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		cfg, _, err := image.DecodeConfig(f)
		if err != nil || int64(cfg.Width)*int64(cfg.Height) > 24000000 {
			return nil
		}
		f.Seek(0, 0)
		im, _, _ := image.Decode(f)
		cache[name] = im
		return im
	}
}
// 待调整：辅助操作不整页替换正文。更多弹出菜单按组放大纲、专注、查找替换，
// 插图、另存副本、导出 PDF，日记专属的编辑模板，以及设置。按上下文隐藏无关项。
// 保存与重载放系统文件菜单，保留 ⌘S 和重载确认。刷新放侧栏右键菜单，
// 移动、重命名、归档放文件树右键菜单。Git 单独用轻量确认浮窗，保持原提交保护。
//
// 设置从系统应用菜单、⌘, 或更多打开。参考 ArcMD 居中浮窗，使用麦纸与胡桃配色。
// 固定标题和关闭按钮，单列分组滚动。左侧名称和必要说明，右侧控件，即改即生效。
// 外观：浅色、深色、跟随系统分段按钮，系统字体列表实时预览，字号减号、数值、加号。
// 写作：自动保存、打字机滚动、中英文空格、括号引号配对、默认复制纯文本开关。
// 代码：自动换行与粘贴格式化开关。快捷键：全局 ⌘J 开关与直接录入，提示冲突。
// 工作区：列表内直接选择、添加、移除和排序，保留无触控板用户的操作路径。
// 移除只解除关联，保留单个 Journal 限制。关闭设置后恢复原编辑焦点与滚动位置。
func (a *App) controls() {
	w := a.space()
	d := a.doc()
	p := a.p
	action := func(name string, f func()) { a.button(name, f, true) }
	field := func(hint string, f func()) {
		input := u.TextInput(a.field).Placeholder(hint).OnSubmit(f)
		input.Style(s.Width(s.Fill), s.Height(38), s.TextColor(p.ink), s.Background(p.bar))
		input.Focus()
	}
	u.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		u.Column().Style(s.Padding(32, 44), s.Gap(8)).Children(func() {
			u.Row().Style(s.Align(s.Center)).Children(func() {
				label(map[string]string{"quit": "退出 Folio", "menu": "写作", "spaces": "工作区", "git": "提交并推送", "new": "新建文档", "settings": "偏好设置", "key": "全局快捷键", "reload": "重新载入", "rename": "移动或重命名", "folder": "新建文件夹", "remove": "移除工作区", "archive": "归档文档"}[a.panel], 23, p.ink)
				u.Spacer()
				action("返回  ×", func() { a.show("") })
			})
			if a.busy {
				label("正在处理…", 14, p.muted)
				return
			}
			switch a.panel {
			case "quit":
				label("当前文档尚未保存。返回可继续编辑。", 15, p.muted)
				action("保存并继续退出", func() { a.show(""); a.save(d, mygo.App.Quit) })
			case "spaces":
				for i, x := range a.Spaces {
					name := x.Root
					if x.Journal {
						name = "Journal   " + name
					}
					action(name, func() { a.activate(i) })
				}
				action("＋  添加普通工作区", func() { a.choose(false) })
				action("＋  添加日记工作区", func() { a.choose(true) })
				if w != nil {
					action("移除当前工作区…", func() { a.show("remove") })
				}
			case "remove":
				label("仅移除关联，保留磁盘文件", 15, p.muted)
				action("确认移除", a.remove)
			case "menu":
				action("切换或管理工作区", func() { a.show("spaces") })
				action("偏好设置", func() { a.show("settings") })
				if w != nil {
					action("刷新导航", func() { a.refresh(); a.show("") })
					if !w.Journal {
						action("新建文档   ⌘N", func() { a.show("new") })
						action("新建文件夹", func() { a.show("folder") })
					} else {
						action("编辑日记模板", func() {
							b, err := workspace.Read(w.Root, "template.md")
							if err != nil {
								a.warn(err)
								return
							}
							a.open("template.md", !b.Exists, 1)
						})
					}
				}
				if d != nil {
					action("保存   ⌘S", func() { a.show(""); a.save(d, nil) })
					action("插入本地图片", func() { a.show(""); a.attach(d) })
					action("另存 Markdown 副本", func() { a.export(false) })
					action("查找与替换", func() { a.show(""); d.Editor.Find(true) })
					action("文档大纲", func() { d.Editor.Outline(); a.show("") })
					action("切换专注模式", func() { a.Writing.Focus = !a.Writing.Focus; a.show(""); a.remember() })
					action("导出 PDF", func() { a.export(true) })
					action("重新载入磁盘版本…", func() { a.show("reload") })
					if !w.Journal {
						action("移动或重命名", func() { a.show("rename"); a.field.Set(w.Path) })
						action("归档到 .folio-archive…", func() { a.show("archive") })
					}
				}
			case "reload":
				label("重新载入会丢弃当前未保存的修改。", 15, p.accent)
				action("放弃修改并载入", func() { a.open(w.Path, false, 3) })
			case "archive":
				label("文档将移动到工作区内的隐藏归档目录", 14, p.muted)
				action("确认归档", func() { a.move(filepath.Join(".folio-archive", time.Now().Format("20060102-150405"), w.Path), true) })
			case "folder", "new", "rename":
				submit := func() {
					path := strings.TrimSpace(a.field.Peek())
					if path == "" || !filepath.IsLocal(path) || filepath.Clean(path) != path {
						a.notice.Set("请填写工作区内的相对路径")
						return
					}
					if a.panel == "folder" {
						a.warn(workspace.Folder(w.Root, path))
						a.refresh()
						a.show("")
						return
					}
					if !strings.EqualFold(filepath.Ext(path), ".md") {
						path += ".md"
					}
					if a.panel == "rename" {
						a.move(path, false)
					} else {
						a.open(path, true, 1)
					}
				}
				field("相对路径", submit)
				action("确定", submit)
			case "key":
				apply := func() { a.Hotkey = a.field.Peek(); a.hotkey(); a.remember(); a.show("settings") }
				field("CmdOrCtrl+J", apply)
				action("应用", apply)
			case "settings":
				u.Row().Style(s.Gap(8)).Children(func() {
					for i, n := range []string{"随系统", "麦纸", "胡桃"} {
						if i == a.Appearance {
							n = "✓  " + n
						}
						action(n, func() { a.Appearance = i; a.remember(); a.redraw() })
					}
				})
				changeFont := func() { a.Writing.Font = a.field.Peek(); a.remember(); a.show("") }
				field("系统字体名称 · 留空沿用 ArcMD", changeFont)
				u.Row().Children(func() {
					action("应用字体", changeFont)
					for _, v := range []float32{0, 15, 17, 19, 22, 26} {
						name := fmt.Sprint(v)
						if v == 0 {
							name = "默认字号"
						}
						if v == a.Writing.Size {
							name = "✓ " + name
						}
						action(name, func() { a.Writing.Size = v; a.remember(); a.redraw() })
					}
				})
				toggle := func(name string, b *bool, invert bool) {
					if *b != invert {
						name = "✓   " + name
					} else {
						name = "○   " + name
					}
					action(name, func() {
						*b = !*b
						if b == &a.DisableHotkey {
							a.hotkey()
						}
						if b == &a.Manual && !a.Manual {
							for _, x := range a.Spaces {
								if x.Current != nil {
									a.change(x.Current)
								}
							}
						}
						a.remember()
						a.redraw()
					})
				}
				o := &a.Writing
				toggle("自动保存", &a.Manual, true)
				toggle("输入时补中英文间距", &o.NoSpacing, true)
				toggle("括号与引号配对", &o.NoPair, true)
				toggle("打字机滚动", &o.NoTypewriter, true)
				toggle("代码自动换行", &o.NoWrap, true)
				toggle("粘贴时格式化代码", &o.NoFormat, true)
				toggle("默认复制纯文本", &o.PlainCopy, false)
				toggle("全局快捷键", &a.DisableHotkey, true)
				action("修改快捷键    "+a.Hotkey, func() { a.show("key") })
			case "git":
				label(a.review.Branch+"   →   "+a.review.Target, 16, p.accent)
				if a.pending != nil && a.pending.Root == w.Root {
					action("重试推送已提交版本", func() { a.submit(true) })
				}
				if len(a.review.Changes) == 0 {
					label("没有未提交的文件", 14, p.muted)
					action("推送当前提交", func() { a.submit(true) })
					return
				}
				for i, c := range a.review.Changes {
					prefix := "○   "
					if c.Selected {
						prefix = "✓   "
					}
					action(prefix+c.Kind+"    "+c.Path, func() {
						a.review.Changes[i].Selected = !c.Selected
						if w.Journal && a.field.Peek() == a.suggested {
							a.suggested = a.review.Suggest()
							a.field.Set(a.suggested)
						}
						a.redraw()
					})
				}
				field("提交说明", func() {})
				action("确认提交并推送", func() { a.submit(false) })
			}
		})
	})
}
func (a *App) move(path string, archive bool) {
	w := a.space()
	d := a.doc()
	if d.Dirty() || d.Writing {
		a.notice.Set("请先保存文档")
		return
	}
	if err := workspace.Move(w.Root, w.Path, path, d.Disk); err != nil {
		a.warn(err)
		return
	}
	w.Path = path
	d.Path = path
	if archive {
		w.Path = ""
		w.Current = nil
	}
	w.Back = nil
	w.Forward = nil
	a.show("")
	a.refresh()
	a.remember()
}
func (a *App) export(pdf bool) {
	d := a.doc()
	if d == nil || !a.available() {
		return
	}
	var b bytes.Buffer
	name := filepath.Base(d.Path)
	if pdf {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ".pdf"
		if err := d.Editor.ExportPDF(&b, name, markdown.Options{Preferences: a.Writing, Image: a.images(d)}); err != nil {
			a.warn(err)
			return
		}
	} else {
		src, err := d.Editor.Snapshot()()
		if err != nil {
			a.warn(err)
			return
		}
		b.WriteString(src)
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.Window, DefaultPath: name})
		if err == nil && path != "" {
			var f *os.File
			f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				_, err = f.Write(b.Bytes())
				ce := f.Close()
				if err == nil {
					err = ce
				}
				if err != nil {
					os.Remove(path)
				}
			}
		}
		a.post(func() {
			a.warn(err)
			if err == nil && path != "" {
				a.notice.Set("已导出 " + path)
			}
		})
	}()
}
func (a *App) inspect() {
	w := a.space()
	if w == nil || !a.available() {
		return
	}
	if d := a.doc(); d != nil {
		if d.Writing {
			a.notice.Set("请等待写入完成")
			return
		}
		if d.Dirty() {
			a.save(d, a.inspect)
			return
		}
	}
	a.show("git")
	a.busy = true
	go func() {
		r, err := git.Inspect(w.Root)
		a.post(func() {
			a.busy = false
			if err != nil {
				a.warn(err)
				a.show("")
				return
			}
			if w.Journal {
				r.Defaults(time.Now())
				a.suggested = r.Suggest()
				a.field.Set(a.suggested)
			}
			if a.pending != nil && a.pending.Root == r.Root && a.pending.Head != r.Head {
				a.pending = nil
			}
			a.review = r
			a.redraw()
		})
	}()
}
func (a *App) submit(retry bool) {
	if a.busy {
		return
	}
	r := a.review
	if retry && a.pending != nil && a.pending.Root == r.Root {
		r = *a.pending
	}
	msg := a.field.Peek()
	a.busy = true
	a.redraw()
	go func() {
		var err error
		if !retry {
			r, err = r.Commit(msg)
		}
		committed := err == nil
		if committed {
			err = r.Push()
		}
		a.post(func() {
			a.busy = false
			if err != nil {
				a.warn(err)
				if committed {
					a.pending = &r
					a.review.Changes = nil
				}
				a.redraw()
				return
			}
			a.pending = nil
			a.notice.Set("已推送至 " + r.Target)
			a.show("")
		})
	}()
}

// 同时最多解码两张图片，decode 不接触窗口状态，结果交还原文档。
var decoders = make(chan struct{}, 2)

func (a *App) preview(d *workspace.Session) func(string) (image.Image, bool) {
	type result struct {
		im      image.Image
		loading bool
	}
	items := map[string]result{}
	source := workspace.Session{Root: d.Root, Path: d.Path}
	return func(name string) (image.Image, bool) {
		if r, ok := items[name]; ok {
			return r.im, r.loading
		}
		if a.dispatch == nil {
			return nil, false
		}
		items[name] = result{loading: true}
		go func() {
			decoders <- struct{}{}
			im := a.images(&source)(name)
			<-decoders
			a.post(func() {
				if a.doc() != d || d.Path != source.Path {
					return
				}
				items[name] = result{im: im}
				d.Editor.ImageReady(name)
			})
		}()
		return nil, true
	}
}
func (a *App) attach(d *workspace.Session) {
	if !a.available() {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "引用工作区内的图片", DefaultPath: d.Root, Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "gif"}}}})
		a.post(func() {
			if err != nil {
				a.warn(err)
				return
			}
			if len(paths) == 0 || a.doc() != d {
				return
			}
			path, err := filepath.EvalSymlinks(paths[0])
			if err != nil {
				a.warn(err)
				return
			}
			target, err := filepath.Rel(d.Root, path)
			if err != nil || !filepath.IsLocal(target) {
				a.notice.Set("请选择工作区内的图片，Folio 不会搬移附件")
				return
			}
			rel, err := filepath.Rel(filepath.Dir(d.Path), target)
			if err != nil {
				a.warn(err)
				return
			}
			parts := strings.Split(filepath.ToSlash(rel), "/")
			for i := range parts {
				parts[i] = url.PathEscape(parts[i])
			}
			a.warn(d.Editor.InsertMarkdown("![](" + strings.Join(parts, "/") + ")"))
		})
	}()
}
func (a *App) follow(link string) {
	u, err := url.Parse(link)
	if err != nil {
		a.warn(err)
		return
	}
	if u.Scheme == "https" || u.Scheme == "http" {
		a.warn(mygo.Shell.OpenExternal(link))
		return
	}
	if u.Scheme == "" && u.Host == "" && !filepath.IsAbs(u.Path) && strings.EqualFold(filepath.Ext(u.Path), ".md") {
		if d := a.doc(); d != nil {
			target := filepath.Join(filepath.Dir(d.Path), u.Path)
			if filepath.IsLocal(target) {
				a.open(target, false, 1)
				return
			}
		}
	}
	a.notice.Set("只打开网页链接与工作区内的 Markdown 文件")
}
