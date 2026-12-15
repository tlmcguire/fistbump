package ai

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// TotalRAM returns the computer's total memory in bytes, or 0 if it cannot be read.
func TotalRAM() uint64 {
	var info unix.Sysinfo_t
	if err := unix.Sysinfo(&info); err != nil {
		return 0
	}
	return uint64(info.Totalram) * uint64(info.Unit)
}

// FreeRAM returns the memory available right now in bytes (MemAvailable), or 0 if it cannot be read.
func FreeRAM() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
					return kb << 10
				}
			}
		}
	}
	return 0
}
