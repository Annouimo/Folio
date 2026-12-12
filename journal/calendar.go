package journal

// 一天一份普通 Markdown。按本地日历日期直接定位 YYYY/MM/YYYY-MM-DD.md，
// 如 2026/12/2026-12-12.md。月、日补零，校验有效日期及年月目录与文件名一致。
// 不依赖正文标题、Front Matter 或文件时间。旧目录一次性迁移另行处理。
//
// 仅按需读取可见月份的文件名。打开指定日期直接读目标路径，不依赖月历缓存。
// 文件不存在才准备新日记；读取失败须提示。首次实际编辑时创建所需目录并保存，
// 写入前再次保护已有文件，避免另一程序刚创建的日记被覆盖。

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

func Path(t time.Time) string { return t.Format("2006/01/2006-01-02.md") }
func Parse(p string) (time.Time, bool) {
	if len(p) != 21 {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation("2006-01-02", p[8:18], time.Local)
	return d, err == nil && Path(d) == p
}
func Month(root string, m time.Time) (map[int]bool, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	dir := m.Format("2006/01")
	entries, err := fs.ReadDir(r.FS(), dir)
	out := map[int]bool{}
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	for _, e := range entries {
		if t, ok := Parse(dir + "/" + e.Name()); ok && e.Type().IsRegular() {
			out[t.Day()] = true
		}
	}
	return out, err
}
