package workspace

import (
	"errors"
	"github.com/Annouimo/Folio/journal"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const date = "2026/12/2026-12-12.md"

func TestJournal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "中文 工作区")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "template.md"), []byte("# {{date}}\n\n写{{cursor}}吧"), 0600)
	d, err := Open(root, date, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "2026")); !os.IsNotExist(err) || d.Dirty() {
		t.Fatal("browse wrote file")
	}
	d.Editor.Insert("作")
	if !strings.Contains(d.Editor.Text(), "写作吧") {
		t.Fatal(d.Editor.Text(), d.Editor.Position())
	}
	q := make(chan func(), 1)
	start := func() bool { return d.Begin(func(fn func()) { q <- fn }, func() {}) }
	if !start() || start() {
		t.Fatal("overlapping save")
	}
	d.Editor.Insert("中")
	(<-q)()
	if !d.Dirty() || strings.Contains(d.Disk.Text, "中") || d.Failure != nil {
		t.Fatal(d.Disk, d.Failure)
	}
	if !start() {
		t.Fatal("save")
	}
	(<-q)()
	if d.Dirty() || !strings.Contains(d.Disk.Text, "中") {
		t.Fatal(d.Disk)
	}
	m, ok := journal.Parse(date)
	days, err := journal.Month(root, m)
	if !ok || err != nil || !days[12] {
		t.Fatal(days, err)
	}
	os.WriteFile(filepath.Join(root, date), nil, 0600)
	if _, err = Save(root, date, d.Disk, "bad"); !errors.Is(err, Conflict) {
		t.Fatal(err)
	}
	d, err = Open(root, date, true, false)
	if err != nil || d.Editor.Text() != "" {
		t.Fatal(err)
	}
}
func TestExclusion(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Go(func() { _, err := Save(root, date, Baseline{}, "first"); results <- err })
	}
	wg.Wait()
	close(results)
	n := 0
	for err := range results {
		if err == nil {
			n++
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
	os.Symlink(t.TempDir(), filepath.Join(root, "escape"))
	os.Mkdir(filepath.Join(root, ".git"), 0700)
	os.Symlink(".git", filepath.Join(root, "alias"))
	for _, p := range []string{"alias/test.md", "escape/test.md", "../bad.md", ".git/config.md", "a.txt"} {
		if _, err := Save(root, p, Baseline{}, "bad"); err == nil {
			t.Fatal(p)
		}
	}
}
func TestMove(t *testing.T) {
	root := t.TempDir()
	b, err := Save(root, "a.md", Baseline{}, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if err = Move(root, "a.md", "目录/b.md", b); err != nil {
		t.Fatal(err)
	}
	Save(root, "a.md", Baseline{}, "abc")
	if err = Move(root, "a.md", "目录/b.md", b); err == nil {
		t.Fatal("overwrite")
	}
}
func BenchmarkOpen(b *testing.B) {
	root := b.TempDir()
	Save(root, date, Baseline{}, strings.Repeat("今天散步回家。\n\n", 24))
	for b.Loop() {
		if _, err := Open(root, date, true, false); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkSave(b *testing.B) {
	root := b.TempDir()
	base := Baseline{}
	text := strings.Repeat("写日记。", 500)
	for b.Loop() {
		var err error
		base, err = Save(root, date, base, text)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestEmptyBullet(t *testing.T) {
	for _, title := range []string{"日志", "🌱日志"} {
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "template.md"), []byte("## "+title+"\n\n- {{cursor}}\n"), 0600)
		d, err := Open(root, date, true, false)
		if err != nil {
			t.Fatal(err)
		}
		if d.Dirty() || d.Disk.Exists {
			t.Fatal("unexpected write")
		}
		d.Editor.Insert("今天")
		d.Editor.Undo()
		if strings.Contains(d.Editor.Text(), "今天") {
			t.Fatal("undo")
		}
		d.Editor.Redo()
		q := make(chan func(), 1)
		if !d.Begin(func(f func()) { q <- f }, func() {}) {
			t.Fatal("save")
		}
		(<-q)()
		r, err := Open(root, date, true, false)
		if err != nil || !strings.Contains(r.Disk.Text, "- 今天") || strings.Contains(r.Disk.Text, "Marker") || r.Editor.Text() != d.Editor.Text() {
			t.Fatal(err, d.Failure, d.Editor.Text(), d.Disk.Text)
		}
	}
}

func TestExternalMoveAndReadOnly(t *testing.T) {
	for _, cause := range []string{"move", "delete", "readonly"} {
		root := t.TempDir()
		path := filepath.Join(root, "a.md")
		mode := os.FileMode(0600)
		if cause == "readonly" {
			mode = 0400
		}
		if err := os.WriteFile(path, []byte("原文"), mode); err != nil {
			t.Fatal(err)
		}
		d, err := Open(root, "a.md", false, false)
		if err != nil {
			t.Fatal(err)
		}
		if d.Dirty() {
			t.Fatal("read mutated")
		}
		if cause == "move" {
			err = os.Rename(path, path+".old")
		} else if cause == "delete" {
			err = os.Remove(path)
		}
		if err != nil {
			t.Fatal(err)
		}
		d.Editor.Insert("保留")
		q := make(chan func(), 1)
		if !d.Begin(func(f func()) { q <- f }, func() {}) {
			t.Fatal("save")
		}
		(<-q)()
		if !d.Dirty() || d.Failure == nil || !strings.Contains(d.Editor.Text(), "保留") {
			t.Fatal("lost edit", cause)
		}
		b, err := os.ReadFile(path)
		if cause == "readonly" && string(b) != "原文" || cause != "readonly" && !os.IsNotExist(err) {
			t.Fatal("overwrite")
		}
	}
}

func TestNestedTree(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join("笔记", "第一 章")
	if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(root, filepath.Join(dir, "正文.md"), Baseline{}, "中文\r\n"); err != nil {
		t.Fatal(err)
	}
	entries, err := Tree(root, map[string]bool{"笔记": true, dir: true})
	if err != nil || len(entries) != 3 || entries[2].Depth != 2 {
		t.Fatal(entries, err)
	}
}
