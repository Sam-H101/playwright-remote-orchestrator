//go:build linux

package proc

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// sweepRounds: a process can fork while a round kills; each round finds what the one before missed.
const sweepRounds = 5

var sweepTmpDirs = []string{"/tmp", "/var/tmp", "/dev/shm"}

// UserProcesses lists the live processes (not zombies) whose real uid is uid, leaving out keep.
func UserProcesses(procDir string, uid uint32, keep map[int]bool) []int {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	var found []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || keep[pid] {
			continue
		}
		f, err := os.Open(filepath.Join(procDir, e.Name(), "status"))
		if err != nil {
			continue
		}
		dead, owner := false, int64(-1)
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "State:"); ok {
				v = strings.TrimSpace(v)
				dead = strings.HasPrefix(v, "Z") || strings.HasPrefix(v, "X")
			} else if v, ok := strings.CutPrefix(line, "Uid:"); ok {
				if fields := strings.Fields(v); len(fields) > 0 {
					owner, _ = strconv.ParseInt(fields[0], 10, 64)
				}
			}
		}
		f.Close()
		if !dead && owner == int64(uid) {
			found = append(found, pid)
		}
	}
	return found
}

func holdsProtected(full string, protect []string) (holds, is bool) {
	for _, p := range protect {
		if p == full {
			return true, true
		}
		if strings.HasPrefix(p, full+string(filepath.Separator)) {
			holds = true
		}
	}
	return holds, false
}

// removeOwned removes the entries of dir that uid owns (Lstat: a link is removed, never followed). A folder that
// holds a protected path is gone through instead.
func removeOwned(dir string, uid uint32, protect []string, removed *[]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		fi, err := os.Lstat(full)
		if err != nil {
			continue
		}
		if holds, is := holdsProtected(full, protect); holds {
			if !is && fi.IsDir() {
				removeOwned(full, uid, protect, removed)
			}
			continue
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uid {
			continue
		}
		if os.RemoveAll(full) == nil {
			*removed = append(*removed, full)
		}
	}
}

// KillUserProcesses kills every process of uid but keep's, a few rounds over (a process can fork while a round
// kills). Between two checks on a slot, so a check that got code running as the slot's user can't leave a
// process for the next one. The agent must run as root (or have CAP_KILL).
func KillUserProcesses(uid uint32, keep []int) int {
	return killUserProcesses("/proc", uid, keep, syscall.Kill, 100*time.Millisecond)
}

// RemoveOwnedFiles removes what uid owns in home and the temporary folders, leaving the browsers' install
// (browsersPath, or ~/.cache/ms-playwright) alone, so a check can't plant files the next browser on its slot
// reads (~/.pki/nssdb, ~/.fonts). Run it as uid itself (pwrunner sweep-files): root in a container keeps no
// CAP_DAC_OVERRIDE or CAP_FOWNER to remove another user's files with.
func RemoveOwnedFiles(uid uint32, home, browsersPath string) []string {
	return removeOwnedFiles(sweepTmpDirs, uid, home, browsersPath)
}

func killUserProcesses(procDir string, uid uint32, keep []int, kill func(int, syscall.Signal) error, wait time.Duration) int {
	keepSet := map[int]bool{}
	for _, pid := range keep {
		keepSet[pid] = true
	}
	killedSet := map[int]bool{}
	for round := 0; round < sweepRounds; round++ {
		pids := UserProcesses(procDir, uid, keepSet)
		if len(pids) == 0 {
			break
		}
		for _, pid := range pids {
			if kill(pid, syscall.SIGKILL) == nil {
				killedSet[pid] = true
			}
		}
		time.Sleep(wait)
	}
	return len(killedSet)
}

func removeOwnedFiles(tmpDirs []string, uid uint32, home, browsersPath string) []string {
	var protect []string
	if browsersPath != "" && browsersPath != "0" {
		if abs, err := filepath.Abs(browsersPath); err == nil {
			protect = append(protect, abs)
		}
	}
	var removed []string
	if home != "" && home != "/" {
		if fi, err := os.Lstat(home); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid == uid && fi.IsDir() {
				removeOwned(home, uid, append(append([]string{}, protect...), filepath.Join(home, ".cache", "ms-playwright")), &removed)
			}
		}
	}
	for _, dir := range tmpDirs {
		removeOwned(dir, uid, protect, &removed)
	}
	return removed
}

// SweepSupported says whether SweepUser does anything on this platform.
const SweepSupported = true

// SweepFilesCommand is pwrunner's internal command that runs RemoveOwnedFiles as a slot's user.
const SweepFilesCommand = "sweep-files"
