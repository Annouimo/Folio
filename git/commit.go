package git

// “提交并推送”显示当前分支、可勾选的变更和可编辑的提交信息。
// 日记工作区默认勾选昨天及更早的新增或修改日记。今天、未来日期、模板、
// 删除和其他变更留给用户选择。日期来自 journal 路径，Git 时间保留实际提交时间。
//
// 按勾选范围生成建议，手动编辑后不覆盖。新增示例 journal: 2026-12-12，
// 修改示例 journal: update 2026-12-12。多日按日期排序，连续日期用 ~ 表示范围，
// 不连续日期用逗号列出。仅修改模板时建议 journal: update template。
// 混合操作由用户补充 journal: 后的说明。普通工作区自由填写，不加日记前缀。
//
// 提交前核对已选文件落盘和变更范围。推送失败保留本地提交，允许重试推送，
// 不重复提交。无每日提醒或提交次数限制。

import (
	"errors"
	"github.com/Annouimo/Folio/journal"
	"sort"
	"strings"
	"time"
)

func (r *Review) Defaults(today time.Time) {
	for i, c := range r.Changes {
		d, ok := journal.Parse(c.Path)
		r.Changes[i].Selected = ok && (c.Kind == "?" || c.Kind == "M") && d.Format(time.DateOnly) < today.Format(time.DateOnly)
	}
}
func (r Review) Suggest() string {
	var dates []time.Time
	kind := ""
	count := 0
	template := false
	for _, c := range r.Changes {
		if !c.Selected {
			continue
		}
		count++
		template = c.Path == "template.md"
		if d, ok := journal.Parse(c.Path); ok {
			dates = append(dates, d)
		}
		if kind == "" {
			kind = c.Kind
		} else if kind != c.Kind {
			return "journal: "
		}
	}
	if count == 1 && template {
		return "journal: update template"
	}
	if len(dates) != count || count == 0 || kind != "?" && kind != "M" {
		return "journal: "
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })
	var parts []string
	for i := 0; i < count; {
		j := i
		for j+1 < count && dates[j].AddDate(0, 0, 1).Equal(dates[j+1]) {
			j++
		}
		part := dates[i].Format(time.DateOnly)
		if j > i {
			part += "~" + dates[j].Format(time.DateOnly)
		}
		parts = append(parts, part)
		i = j + 1
	}
	prefix := "journal: "
	if kind == "M" {
		prefix += "update "
	}
	return prefix + strings.Join(parts, ", ")
}
func (r Review) verify() (Review, error) {
	now, err := Inspect(r.Root)
	if err != nil {
		return now, err
	}
	if now.Branch != r.Branch || now.Head != r.Head || now.Remote != r.Remote || now.Ref != r.Ref {
		return now, errors.New("分支或提交已变更，请重新检查")
	}
	return now, nil
}
// 首发修正：覆盖 add -N 成功而 commit 失败的回归，只恢复本次新增的意向条目。
// 重新核对并发变化，不重置整个索引，不改工作树。
func (r Review) Commit(msg string) (Review, error) {
	now, err := r.verify()
	if err != nil {
		return r, err
	}
	if strings.TrimSpace(msg) == "" || strings.TrimSpace(msg) == "journal:" {
		return r, errors.New("请填写提交说明")
	}
	known := map[string]Change{}
	for _, c := range now.Changes {
		known[c.Path] = c
	}
	var paths, added []string
	for _, c := range r.Changes {
		if c.Selected {
			c.Selected = false
			if known[c.Path] != c {
				return r, errors.New("所选文件已变化，请重新检查")
			}
			paths = append(paths, c.Path)
			if c.Kind == "?" {
				added = append(added, c.Path)
			}
		}
	}
	if len(paths) == 0 {
		return r, errors.New("请勾选文件")
	}
	if len(added) > 0 {
		if _, err = run(r.Root, append([]string{"add", "-N", "--"}, added...)...); err != nil {
			return r, err
		}
	}
	if _, err = run(r.Root, append([]string{"commit", "--only", "-m", msg, "--"}, paths...)...); err != nil {
		return r, err
	}
	r.Head, err = run(r.Root, "rev-parse", "HEAD")
	return r, err
}
func (r Review) Push() error {
	if _, err := r.verify(); err != nil {
		return err
	}
	_, err := run(r.Root, "push", "--", r.Remote, r.Head+":"+r.Ref)
	return err
}
