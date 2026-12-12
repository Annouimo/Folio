package workspace

// 每个工作区独立保留当前文件、光标、选区、滚动位置和目录展开状态。
// 切换时保留编辑实例和撤销历史，避免重载文档。输入法组合期间不可丢字或重复提交。
// 延迟写入绑定原文档及路径，不能随当前工作区变化而写到另一份文件。
//
// 仅可见工作区驱动动画与重绘。非活跃工作区暂停无关任务，仍须完成待写入的保存。
// 优先回收久未使用的布局和绘制缓存，保留未保存内容与撤销历史。字体等只读资源共享。

import (
	"errors"
	"github.com/Annouimo/Folio/journal"
	"github.com/Annouimo/Folio/markdown"
	"strings"
	"time"
	"unicode/utf16"
)

type Session struct {
	Root, Path  string
	Editor      *markdown.Editor
	Disk        Baseline
	Saved       uint64
	Writing     bool
	Failure     error
	First, Last time.Time
}

// 待修复：用「## 日志\n\n- {{cursor}}\n」回归首次打开。标题下须保留空列表项，
// 光标落在该项正文起点。核对去标记前后的解析结构和 UTF-16 位置，避免退到标题末尾。
// 仅浏览不落盘。首字输入后保存、重开仍是列表，正文不残留任何定位标记。
func Open(root, path string, isJournal bool, create bool) (*Session, error) {
	base, err := Read(root, path)
	if err != nil {
		return nil, err
	}
	text := base.Text
	at := -1
	if !base.Exists {
		if d, ok := journal.Parse(path); isJournal && ok {
			t, err := Read(root, "template.md")
			if err != nil {
				return nil, err
			}
			text, at = journal.Expand(t.Text, d, time.Now())
		} else if !create {
			return nil, errors.New("文件不存在")
		}
	} else if create {
		return nil, errors.New("同名文件已存在")
	}
	ed := markdown.New(text)
	if at >= 0 {
		marker := "FolioCursorMarker"
		for strings.Contains(text, marker) {
			marker += "X"
		}
		probe := markdown.New(text[:at] + marker + text[at:]).Text()
		if n := strings.Index(probe, marker); n >= 0 {
			pos := len(utf16.Encode([]rune(probe[:n])))
			ed.Restore(markdown.Position{Anchor: pos, Caret: pos})
		}
	}
	return &Session{Root: root, Path: path, Editor: ed, Disk: base, Saved: ed.Revision()}, nil
}
func (s *Session) Dirty() bool { return s.Saved != s.Editor.Revision() }

// Begin 及完成回调在界面线程运行。后台只持有不可变的路径、基线和快照。
func (s *Session) Begin(post func(func()), done func()) bool {
	if s.Writing || s.Editor.Composing() || !s.Dirty() {
		return false
	}
	rev, encode, root, path, base := s.Editor.Revision(), s.Editor.Snapshot(), s.Root, s.Path, s.Disk
	s.Writing = true
	s.First = time.Time{}
	s.Failure = nil
	go func() {
		text, err := encode()
		next := base
		if err == nil && (!base.Exists || text != base.Text) {
			next, err = Save(root, path, base, text)
		}
		post(func() {
			s.Writing = false
			s.Failure = err
			if err == nil {
				s.Disk = next
				s.Saved = rev
			}
			done()
		})
	}()
	return true
}
