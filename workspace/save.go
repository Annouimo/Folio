package workspace

// 默认开启本地自动保存，参考 ArcMD 的编辑节奏。关闭时支持 ⌘S 手动保存。
// 只写发生编辑的文档。等待中文组合输入结束，保存不做全文格式化。
// 写入前检查外部变更。冲突或失败时保留编辑内容并提示，不能静默覆盖。
// 仅将实际写入的版本标为已保存，后续输入继续等待保存。
// 退出前处理待写内容。提交 Git 前确保所选文档已落盘，失败时停止提交。
//
// 合并连续编辑的保存请求，持续输入时也要定期落盘。使用一致的文档快照，
// 耗时的序列化和写盘尽量移出界面线程。同一文件按版本顺序写入，避免旧结果覆盖新内容。

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var Conflict = errors.New("文件已被其他程序改动，请另存或重新载入")

type Baseline struct {
	Text   string
	Exists bool
	Mode   os.FileMode
}

func valid(p string) bool {
	if !filepath.IsLocal(p) || filepath.Clean(p) != filepath.FromSlash(p) || p == "." {
		return false
	}
	for _, s := range strings.Split(filepath.ToSlash(p), "/") {
		if strings.EqualFold(s, ".git") {
			return false
		}
	}
	return true
}

// os.Root 限制外部跳转。额外拒绝内部别名，避免经软链接写入元数据目录。
func checkDirs(r *os.Root, path string) error {
	if !valid(path) {
		return os.ErrInvalid
	}
	dir := "."
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		dir = filepath.Join(dir, part)
		info, err := r.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("路径包含非目录或符号链接 %s", dir)
		}
	}
	return nil
}
func checkParent(r *os.Root, p string) error {
	if !valid(p) {
		return os.ErrInvalid
	}
	dir := filepath.Dir(p)
	if dir == "." {
		return nil
	}
	return checkDirs(r, dir)
}
func read(r *os.Root, p string) (Baseline, error) {
	if err := checkParent(r, p); err != nil {
		return Baseline{}, err
	}
	info, err := r.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return Baseline{}, nil
	}
	if err != nil {
		return Baseline{}, err
	}
	if !info.Mode().IsRegular() {
		return Baseline{}, fmt.Errorf("无法编辑非常规文件 %s", p)
	}
	b, err := r.ReadFile(p)
	if err != nil {
		return Baseline{}, err
	}
	if !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return Baseline{}, errors.New("只支持 UTF-8 文本")
	}
	return Baseline{string(b), true, info.Mode().Perm()}, nil
}
func Read(root, p string) (Baseline, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return Baseline{}, err
	}
	defer r.Close()
	return read(r, p)
}

// 首次发布使用 link 排他创建，更新已有文件时先同步同目录临时文件，再次核对基线后替换。
func Save(root, p string, base Baseline, text string) (Baseline, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return base, err
	}
	defer r.Close()
	if !valid(p) || !strings.EqualFold(filepath.Ext(p), ".md") {
		return base, os.ErrInvalid
	}
	if err = checkParent(r, p); err != nil {
		return base, err
	}
	if !base.Exists {
		if err = r.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return base, err
		}
	}
	tmp := filepath.Join(filepath.Dir(p), ".folio-"+rand.Text())
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return base, err
	}
	defer r.Remove(tmp)
	mode := os.FileMode(0600)
	if base.Exists {
		mode = base.Mode
		if mode&0222 == 0 {
			f.Close()
			return base, os.ErrPermission
		}
	}
	if _, err = f.WriteString(text); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	// Windows 只保留只读属性。用同一文件句柄取得落盘权限，
	// 避免下次保存把权限映射误判为外部修改。
	if err == nil {
		var info os.FileInfo
		info, err = f.Stat()
		if err == nil {
			mode = info.Mode().Perm()
		}
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return base, err
	}
	cur, err := read(r, p)
	if err != nil {
		return base, err
	}
	if cur != base {
		return base, Conflict
	}
	if base.Exists {
		err = r.Rename(tmp, p)
	} else {
		err = r.Link(tmp, p)
	}
	if err != nil {
		return base, err
	}
	return Baseline{text, true, mode}, nil
}
