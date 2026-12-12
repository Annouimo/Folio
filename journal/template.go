package journal

// 日记工作区根目录的 template.md 是可选模板，历史由 Git 管理。
// 仅对不存在的日记展开一次。缺少模板时从空白正文开始，已有日记（含空文件）保持原样。
// 模板展开和光标定位不算用户编辑。仅浏览日期不创建目录、文件或 Git 变更。
//
// {{date}} 为目标日期 YYYY-MM-DD，{{year}}、{{month}}、{{day}} 分别为四位年、
// 两位月和两位日。{{weekday}} 按目标日期生成“星期六”等文字，{{time}} 取当前本地 HH:mm。
// {{cursor}} 标记初始光标位置，不写入正文。未知占位符保留原文。

import (
	"strings"
	"time"
)

func Expand(src string, d, now time.Time) (string, int) {
	s := strings.NewReplacer("{{date}}", d.Format("2006-01-02"), "{{year}}", d.Format("2006"), "{{month}}", d.Format("01"), "{{day}}", d.Format("02"), "{{weekday}}", "星期"+string([]rune("日一二三四五六")[d.Weekday()]), "{{time}}", now.Format("15:04")).Replace(src)
	pos := strings.Index(s, "{{cursor}}")
	return strings.ReplaceAll(s, "{{cursor}}", ""), pos
}
