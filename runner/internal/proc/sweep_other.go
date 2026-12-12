//go:build !linux

package proc

// KillUserProcesses is Linux only (it reads /proc); elsewhere it does nothing.
func KillUserProcesses(uid uint32, keep []int) int { return 0 }

// RemoveOwnedFiles is Linux only, like KillUserProcesses.
func RemoveOwnedFiles(uid uint32, home, browsersPath string) []string { return nil }

// SweepSupported says whether SweepUser does anything on this platform.
const SweepSupported = false

// SweepFilesCommand is pwrunner's internal command that runs RemoveOwnedFiles as a slot's user.
const SweepFilesCommand = "sweep-files"
