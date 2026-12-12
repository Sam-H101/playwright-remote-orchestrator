//go:build !linux

package proc

// SweepUser is Linux only (it reads /proc); elsewhere it does nothing.
func SweepUser(uid uint32, home string, keep []int, browsersPath string) (killed int, removed []string) {
	return 0, nil
}

// SweepSupported says whether SweepUser does anything on this platform.
const SweepSupported = false
