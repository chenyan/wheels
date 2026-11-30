//go:build windows

package memory

import "os"

func isProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil || p == nil {
		return false
	}
	// On Windows, FindProcess succeeds if the process handle can be opened;
	// stale locks are still bounded by dreamLockStaleFor.
	return true
}
