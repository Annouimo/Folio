package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLockedFileRetry(t *testing.T) {
	root := t.TempDir()
	const name = "中文 日记.md"
	base, err := Save(root, name, Baseline{}, "第一行\r\n")
	if err != nil {
		t.Fatal(err)
	}
	disk, err := Read(root, name)
	if err != nil || disk != base {
		t.Fatal(disk, base, err)
	}
	f, err := os.Open(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	next, err := Save(root, name, base, "修改\r\n")
	f.Close()
	if err == nil || next != base {
		t.Fatal("expected sharing violation", next, err)
	}
	if _, err = Save(root, name, base, "修改\r\n"); err != nil {
		t.Fatal(err)
	}
}
