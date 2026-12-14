package workspace

// 每个工作区对应一个本地文件夹。用户可添加、选择、移除工作区。
// 移除只解除关联，磁盘文件保持原样。初版可指定其中一个为日记工作区。
// 日记与普通写作共用编辑和保存流程，Git 能力按目录独立判断。
//
// 所有工作区共用写作和外观设置。保留文档内查找，不建设工作区全文搜索。
// 附件由用户自行管理，保留正文引用，不自动归集、压缩或清理文件。

import (
	"github.com/Annouimo/Folio/markdown"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Space struct {
	Root, Path string
	// 月历窗口与正文路径独立。中心月采用本地年月，避免跨时区换日。
	CalendarMonth string  `json:",omitempty"`
	CalendarY     float32 `json:",omitempty"`
	Journal       bool
	Expanded      map[string]bool
	Position      markdown.Position
	Current       *Session `json:"-"`
	Back, Forward []string `json:"-"`
}
type Entry struct {
	Path  string
	Dir   bool
	Depth int
}

func Tree(root string, expanded map[string]bool) ([]Entry, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []Entry
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		items, err := fs.ReadDir(r.FS(), filepath.ToSlash(dir))
		if err != nil {
			return err
		}
		for _, item := range items {
			n := item.Name()
			if strings.HasPrefix(n, ".") || item.Type()&os.ModeSymlink != 0 {
				continue
			}
			p := filepath.Join(dir, n)
			if item.IsDir() || strings.EqualFold(filepath.Ext(n), ".md") {
				out = append(out, Entry{p, item.IsDir(), depth})
			}
			if item.IsDir() && expanded[p] {
				if err := walk(p, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err = walk(".", 0)
	return out, err
}

func Folder(root, path string) error {
	if !valid(path) {
		return os.ErrInvalid
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	if err = checkDirs(r, path); err != nil {
		return err
	}
	return r.MkdirAll(path, 0700)
}
func Move(root, from, to string, base Baseline) error {
	if !valid(from) || !valid(to) || !base.Exists || !strings.EqualFold(filepath.Ext(to), ".md") {
		return os.ErrInvalid
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	cur, err := read(r, from)
	if err != nil {
		return err
	}
	if cur != base {
		return Conflict
	}
	if err = checkParent(r, to); err != nil {
		return err
	}
	if err = r.MkdirAll(filepath.Dir(to), 0700); err != nil {
		return err
	}
	if err = r.Link(from, to); err != nil {
		return err
	}
	original, err := r.Lstat(from)
	if err != nil {
		return err
	}
	copy, err := r.Lstat(to)
	if err != nil {
		return err
	}
	if !os.SameFile(original, copy) {
		return Conflict
	}
	return r.Remove(from)
}
