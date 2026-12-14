package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJournalDefaults(t *testing.T) {
	r := Review{}
	for _, s := range []string{"2026/12/2026-12-11.md", "2026/12/2026-12-08.md", "2026/12/2026-12-09.md", "2026/12/2026-12-12.md", "template.md"} {
		r.Changes = append(r.Changes, Change{Path: s, Kind: "?"})
	}
	r.Changes = append(r.Changes, Change{Path: "2026/12/2026-12-07.md", Kind: "D"})
	r.Defaults(time.Date(2026, 12, 12, 6, 0, 0, 0, time.Local))
	if got := r.Suggest(); got != "journal: 2026-12-08~2026-12-09, 2026-12-11" {
		t.Fatal(got)
	}
}
func TestScopeAndRetry(t *testing.T) {
	root := filepath.Join(t.TempDir(), "中文 工作区")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	remote := t.TempDir()
	call := func(args ...string) string {
		v, err := run(root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	write := func(p, s string) {
		if err := os.WriteFile(filepath.Join(root, p), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call("init", "-b", "dev")
	call("config", "user.name", "Test")
	call("config", "user.email", "test@example.org")
	call("init", "--bare", remote)
	call("remote", "add", "origin", remote)
	write("a.md", "v1")
	call("add", "a.md")
	call("commit", "-m", "first")
	call("push", "-u", "origin", "dev")
	write("a.md", "v2")
	write("中文 [a].md", "selected")
	call("add", "a.md")
	if _, err := Inspect(root); err == nil {
		t.Fatal("staged")
	}
	call("restore", "--staged", "a.md")
	review, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range review.Changes {
		review.Changes[i].Selected = c.Kind == "?"
	}
	write("中文 [a].md", "changed")
	if _, err = review.Commit("invalid"); err == nil {
		t.Fatal("stale")
	}
	write("中文 [a].md", "selected")
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := review.Commit("reject"); err == nil {
		t.Fatal("hook ignored")
	}
	if got := call("ls-files", "--", "中文 [a].md"); got != "" {
		t.Fatal("intent leaked", got)
	}
	if data, err := os.ReadFile(filepath.Join(root, "中文 [a].md")); err != nil || string(data) != "selected" {
		t.Fatal("working tree changed")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	call("add", "a.md")
	call("add", "中文 [a].md")
	before := call("write-tree")
	if err := review.rollbackIntent([]string{"中文 [a].md"}); err != nil || call("write-tree") != before {
		t.Fatal("lost external staging", err)
	}
	call("restore", "--staged", "a.md", "中文 [a].md")
	review, err = review.Commit("next")
	if err != nil {
		t.Fatal(err)
	}
	if call("show", "HEAD:a.md") != "v1" || !strings.Contains(call("status", "--porcelain"), "a.md") {
		t.Fatal("scope")
	}
	call("remote", "set-url", "origin", filepath.Join(root, "missing"))
	if review.Push() == nil {
		t.Fatal("push should fail")
	}
	call("remote", "set-url", "origin", remote)
	if err = review.Push(); err != nil {
		t.Fatal(err)
	}
	if call("rev-list", "--count", "HEAD") != "2" || call("rev-parse", "origin/dev") != review.Head {
		t.Fatal("retry")
	}
}

func TestEmptyReview(t *testing.T) {
	r := Review{Changes: []Change{{Path: "test.md", Kind: "M"}}}
	if r.CanCommit("note") {
		t.Fatal("empty selection")
	}
	r.Changes[0].Selected = true
	if r.CanCommit(" journal: ") || r.CanCommit("  ") || !r.CanCommit("说明") {
		t.Fatal("message validation")
	}
}
