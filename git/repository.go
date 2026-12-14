package git

// 仅响应用户操作调用系统 Git，范围限定于当前工作区。
// 使用当前检出分支和已配置的上游，展示目标分支。普通写作沿用 dev 等现有流程。
// 不自动 fetch、pull、切换分支或触发发表。没有上游或分支分歧时提示用户处理。
// 不强推，不覆盖已有暂存内容，不把其他工作区的改动带入提交。

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Change struct {
	Path, Kind string
	Digest     [32]byte
	Selected   bool
}
type Review struct {
	Root, Branch, Target, Head, Remote, Ref string
	Changes                                 []Change
}

func run(root string, args ...string) (string, error) {
	return runIndex(root, "", args...)
}
func runIndex(root, index string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--literal-pathspecs", "-C", root}, args...)...)
	configureProcess(cmd)
	// 从终端启动时也不能继承另一个仓库或索引。
	for _, env := range os.Environ() {
		key, _, _ := strings.Cut(env, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX", "GIT_NAMESPACE":
			continue
		}
		cmd.Env = append(cmd.Env, env)
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	data, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("%s %w", exit.Stderr, err)
		}
		return "", err
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}
func Inspect(root string) (Review, error) {
	r := Review{Root: root}
	top, err := run(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return r, err
	}
	a, _ := os.Stat(top)
	b, _ := os.Stat(root)
	if a == nil || b == nil || !os.SameFile(a, b) {
		return r, errors.New("请直接打开仓库根目录")
	}
	if r.Branch, err = run(root, "symbolic-ref", "--short", "HEAD"); err != nil {
		return r, err
	}
	if r.Head, err = run(root, "rev-parse", "HEAD"); err != nil {
		return r, err
	}
	if r.Target, err = run(root, "rev-parse", "--abbrev-ref", "@{upstream}"); err != nil {
		return r, errors.New("请先设置上游分支")
	}
	if r.Remote, err = run(root, "config", "--get", "branch."+r.Branch+".remote"); err != nil {
		return r, err
	}
	if r.Ref, err = run(root, "config", "--get", "branch."+r.Branch+".merge"); err != nil {
		return r, err
	}
	if r.Remote == "." || !strings.HasPrefix(r.Ref, "refs/heads/") {
		return r, errors.New("请配置远端跟踪分支")
	}
	if _, err = run(root, "merge-base", "--is-ancestor", "@{upstream}", "HEAD"); err != nil {
		return r, errors.New("分支落后或分歧，请先在外部处理")
	}
	for _, state := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		p, err := run(root, "rev-parse", "--git-path", state)
		if err != nil {
			return r, err
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		if _, err = os.Stat(p); !os.IsNotExist(err) {
			return r, errors.New("请先完成正在进行的 Git 操作")
		}
	}
	raw, err := run(root, "status", "--porcelain=v1", "-z", "-uall", "--no-renames")
	if err != nil {
		return r, err
	}
	for _, line := range strings.Split(raw, "\x00") {
		if line == "" {
			continue
		}
		if len(line) < 4 || line[0] != ' ' && line[:2] != "??" {
			return r, errors.New("存在暂存或冲突内容，请先在外部处理")
		}
		c := Change{Path: line[3:], Kind: string(line[1])}
		if c.Kind != "D" {
			p := filepath.Join(root, c.Path)
			info, err := os.Lstat(p)
			if err != nil {
				return r, err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			f, err := os.Open(p)
			if err != nil {
				return r, err
			}
			h := sha256.New()
			h.Write([]byte(info.Mode().String()))
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil {
				return r, err
			}
			copy(c.Digest[:], h.Sum(nil))
		}
		r.Changes = append(r.Changes, c)
	}
	return r, nil
}
