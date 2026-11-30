//go:build linux

package sdrtrunk

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// linuxMemBudgetMB returns MemAvailable (preferred) or MemTotal from /proc/meminfo, in MiB.
func linuxMemBudgetMB() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	avail, total := int64(0), int64(0)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemAvailable:") {
			avail = parseMeminfoKB(line)
		} else if strings.HasPrefix(line, "MemTotal:") {
			total = parseMeminfoKB(line)
		}
	}
	kb := avail
	if kb <= 0 {
		kb = total
	}
	if kb <= 0 {
		return 0
	}
	return int(kb / 1024)
}

func parseMeminfoKB(line string) int64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return v
}