package publish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPublishWritesAndReplaces(t *testing.T) {
	root := t.TempDir()
	d, err := NewDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Publish(map[string][]byte{"index.html": []byte("one"), "30d.html": []byte("thirty")}); err != nil {
		t.Fatal(err)
	}
	if err := d.Publish(map[string][]byte{"index.html": []byte("two")}); err != nil {
		t.Fatal(err)
	}

	assertFile(t, filepath.Join(root, "index.html"), "two")
	assertFile(t, filepath.Join(root, "30d.html"), "thirty")

	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("directory holds %v, temp files leaked", names)
	}
	info, _ := os.Stat(filepath.Join(root, "index.html"))
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, Caddy must be able to read it", info.Mode().Perm())
	}
}

func TestPublishRejectsUnsafeNamesBeforeWriting(t *testing.T) {
	root := t.TempDir()
	d, _ := NewDir(root)
	for _, name := range []string{"../escape.html", "sub/page.html", "/etc/passwd", ".hidden", "", ".."} {
		err := d.Publish(map[string][]byte{"ok.html": []byte("x"), name: []byte("x")})
		if err == nil {
			t.Errorf("%q accepted", name)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Error("a rejected batch must not write anything")
	}
}

func TestNewDirNeedsExistingDirectory(t *testing.T) {
	root := t.TempDir()
	if _, err := NewDir(filepath.Join(root, "missing")); err == nil {
		t.Error("missing directory accepted")
	}
	file := filepath.Join(root, "file")
	os.WriteFile(file, nil, 0o644)
	if _, err := NewDir(file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file accepted: %v", err)
	}
}

func TestPublishReportsWriteFailure(t *testing.T) {
	root := t.TempDir()
	d, _ := NewDir(root)
	os.Chmod(root, 0o500)
	t.Cleanup(func() { os.Chmod(root, 0o755) })
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := d.Publish(map[string][]byte{"index.html": []byte("x")}); err == nil {
		t.Error("write into read-only directory succeeded")
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func TestPublishLeavesUnchangedFilesAlone(t *testing.T) {
	root := t.TempDir()
	d, _ := NewDir(root)
	if err := d.Publish(map[string][]byte{"globe.js": []byte("same")}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "globe.js")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	os.Chtimes(path, old, old)
	if err := d.Publish(map[string][]byte{"globe.js": []byte("same")}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); !info.ModTime().Equal(old) {
		t.Error("an identical file was rewritten")
	}
	if err := d.Publish(map[string][]byte{"globe.js": []byte("new")}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "new")
}
