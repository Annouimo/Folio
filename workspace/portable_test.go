package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Annouimo/Folio/markdown"
)

func flushSnapshot(t *testing.T, s *Session) {
	t.Helper()
	q := make(chan func(), 1)
	if !s.Begin(func(fn func()) { q <- fn }, func() {}) {
		t.Fatal("save did not start")
	}
	(<-q)()
}

func TestPortableFiles(t *testing.T) {
	for _, sample := range []string{
		"正文\n\n- [x] 任务\n  - 嵌套\n\n~~删除~~ [链接](https://example.org) ![图](img.png) #标签 $x$ [^1]\n\n[^1]: 说明\n\n| a | b |\n| :---: | ---: |\n| x<br>y | z |\n\n```mermaid\ngraph LR\nA-->B\n```\n",
		"---\nicon: '✨'  \ncover: old\n---\n\n正文\n\n<!-- arcmd:database id=old -->\n\n<div data-x='a'>原文</div>\n\n[[旧链接]] ==重点==\n\n```html\n<span>字</span>\n```\n",
		"---\r\na: b\r\n---\r\n正文\r\n\r\n![[旧图]]\r\n",
	} {
		root := t.TempDir()
		name := "笔记.md"
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(sample), 0600); err != nil {
			t.Fatal(err)
		}
		read := func(want string) {
			b, err := os.ReadFile(path)
			if err != nil || string(b) != want {
				t.Fatalf("got %q (%v), want %q", b, err, want)
			}
		}
		open := func() *Session {
			d, err := Open(root, name, false, false)
			if err != nil {
				t.Fatal(err)
			}
			return d
		}
		d := open()
		read(sample)
		for _, word := range []string{"初", "再"} {
			d.Editor.Restore(markdown.Position{})
			d.Editor.Insert(word)
			flushSnapshot(t, d)
			if d.Failure != nil || d.Dirty() {
				t.Fatal(d.Failure)
			}
			sample = strings.Replace(sample, "正文", word+"正文", 1)
			if word == "再" {
				sample = strings.Replace(sample, "初再正文", "再初正文", 1)
			}
			read(sample)
			d = open()
		}
		out, err := d.Editor.Snapshot()()
		if err != nil || out != sample {
			t.Fatal(out, err)
		}
		if _, err = Save(root, "副本.md", Baseline{}, out); err != nil {
			t.Fatal(err)
		}
		path = filepath.Join(root, "副本.md")
		read(sample)
	}
}

func TestOpaqueLossStopsSave(t *testing.T) {
	root := t.TempDir()
	name := "a.md"
	src := "[[old]]\n"
	if _, err := Save(root, name, Baseline{}, src); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root, name, false, false)
	if err != nil {
		t.Fatal(err)
	}
	s.Editor.Restore(markdown.Position{Caret: 7})
	s.Editor.Insert("修改")
	flushSnapshot(t, s)
	b, err := Read(root, name)
	if err != nil || s.Failure == nil || !s.Dirty() || b.Text != src || !strings.Contains(s.Editor.Text(), "修改") {
		t.Fatal(b, s.Failure, err)
	}
}
