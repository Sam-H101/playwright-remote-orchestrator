//go:build linux

package proc

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func fakeProc(t *testing.T, procs map[int][2]string) string {
	dir := t.TempDir()
	for pid, p := range procs {
		d := filepath.Join(dir, fmt.Sprint(pid))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, "status"), []byte(fmt.Sprintf("Name:\tx\nState:\t%s\nUid:\t%s\t%s\t%s\t%s\n", p[1], p[0], p[0], p[0], p[0])), 0o644)
	}
	return dir
}

func TestSweepKillsTheUsersProcessesAndRemovesItsFiles(t *testing.T) {
	me := uint32(os.Getuid())
	proc := fakeProc(t, map[int][2]string{
		10: {fmt.Sprint(me), "S (sleeping)"}, 11: {fmt.Sprint(me), "Z (zombie)"}, 12: {"999999", "S"}, 13: {fmt.Sprint(me), "R"},
	})
	home, tmp := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(home, ".pki", "nssdb"), 0o755)
	os.MkdirAll(filepath.Join(home, ".cache", "ms-playwright", "chromium-1"), 0o755)
	os.WriteFile(filepath.Join(home, ".cache", "fontconfig"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(tmp, "planted"), []byte("x"), 0o644)
	os.Symlink("/etc/passwd", filepath.Join(tmp, "link"))
	var killed []int
	kill := func(pid int, _ syscall.Signal) error {
		killed = append(killed, pid)
		return os.RemoveAll(filepath.Join(proc, fmt.Sprint(pid)))
	}
	n := killUserProcesses(proc, me, []int{13}, kill, 0)
	removed := removeOwnedFiles([]string{tmp}, me, home, "")
	if n != 1 || len(killed) != 1 || killed[0] != 10 {
		t.Fatalf("killed %v (%d)", killed, n)
	}
	for _, gone := range []string{filepath.Join(home, ".pki"), filepath.Join(home, ".cache", "fontconfig"), filepath.Join(tmp, "planted"), filepath.Join(tmp, "link")} {
		if _, err := os.Lstat(gone); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".cache", "ms-playwright", "chromium-1")); err != nil {
		t.Error("the browsers were removed")
	}
	if _, err := os.Stat("/etc/passwd"); err != nil || len(removed) < 4 {
		t.Fatal(err, removed)
	}
}
