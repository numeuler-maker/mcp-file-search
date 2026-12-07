package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 回归：断链符号链接 / 扫描期间消失的文件会让 os.Stat 出错；
// 旧实现忽略该错误并 nil 解引用 panic，导致整次扫描崩溃。
func TestScanDirBrokenSymlinkDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "broken.link")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	var got []FileInfo
	if err := scanDir(dir, &got); err != nil {
		t.Fatalf("scanDir returned error: %v", err)
	}
	found := false
	for _, fi := range got {
		if fi.Name == "keep.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("keep.txt missing from results: %+v", got)
	}
}

// 回归：根参数是符号链接时（macOS /tmp），WalkDir 不跟随链接，
// 旧实现把根链接当单文件、返回 0 结果且无错误。
func TestScanDirSymlinkedRootIsFollowed(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "sub", "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	var got []FileInfo
	if err := scanDir(link, &got); err != nil {
		t.Fatalf("scanDir returned error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "a.txt" {
		t.Fatalf("expected a.txt through symlinked root, got %+v", got)
	}
}

func TestScanDirMissingRootStillErrors(t *testing.T) {
	var got []FileInfo
	if err := scanDir(filepath.Join(t.TempDir(), "nope"), &got); err == nil {
		t.Fatal("expected error for missing root")
	}
}

// 回归：标准 flag 在首个位置参数处停止解析，README 的
// `<dir> --query=x` 顺序会静默丢弃查询词并返回全部文件。
func TestParseArgsQueryAfterRoot(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"equals", []string{"/tmp", "--query=alpha"}},
		{"space", []string{"/tmp", "-query", "alpha"}},
		{"equals_before", []string{"--query=alpha", "/tmp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, query, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs: %v", err)
			}
			if root != "/tmp" || query != "alpha" {
				t.Fatalf("got root=%q query=%q", root, query)
			}
		})
	}
}

func TestParseArgsMissingRoot(t *testing.T) {
	if _, _, err := parseArgs([]string{"--query=alpha"}); err == nil {
		t.Fatal("expected error when root is absent")
	}
}
