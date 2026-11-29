package console

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// SysInfo is shown on the System card.
type SysInfo struct {
	Hostname   string  `json:"hostname"`
	OS         string  `json:"os"`
	Arch       string  `json:"arch"`
	Version    string  `json:"version"`
	GoVersion  string  `json:"go_version"`
	UptimeSec  int64   `json:"uptime_sec,omitempty"`
	TempC      float64 `json:"temp_c,omitempty"`
	DiskFreeGB float64 `json:"disk_free_gb,omitempty"`
	DiskTotalGB float64 `json:"disk_total_gb,omitempty"`
	SDRDevices []string `json:"sdr_devices"`
	HasRemote  bool    `json:"has_remote"`
	RemoteURL  string  `json:"remote_url,omitempty"`
	LocalRev   string  `json:"local_rev,omitempty"`
	RemoteRev  string  `json:"remote_rev,omitempty"`
	UpdateAvail bool   `json:"update_available"`
}

func collectSysInfo(installDir string) SysInfo {
	host, _ := os.Hostname()
	info := SysInfo{
		Hostname:  host,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		GoVersion: runtime.Version(),
		Version:   versionString(installDir),
	}
	info.TempC = readTempC()
	info.DiskFreeGB, info.DiskTotalGB = diskGB("/")
	info.SDRDevices = listUSBSDR()
	info.HasRemote, info.RemoteURL, info.LocalRev, info.RemoteRev, info.UpdateAvail = gitState(installDir)
	return info
}

func versionString(dir string) string {
	out, err := exec.Command("git", "-C", dir, "describe", "--tags", "--always", "--dirty").Output()
	if err != nil {
		return "dev"
	}
	return strings.TrimSpace(string(out))
}

func readTempC() float64 {
	data, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp")
	if err != nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil {
		return 0
	}
	return v / 1000
}

func diskGB(path string) (free, total float64) {
	out, err := exec.Command("df", "-B1", path).Output()
	if err != nil {
		return 0, 0
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Scan() // header
	if !sc.Scan() {
		return 0, 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 4 {
		return 0, 0
	}
	tot, _ := strconv.ParseFloat(fields[1], 64)
	av, _ := strconv.ParseFloat(fields[3], 64)
	return av / 1e9, tot / 1e9
}

func listUSBSDR() []string {
	out, err := exec.Command("lsusb").Output()
	if err != nil {
		return nil
	}
	var found []string
	for _, line := range strings.Split(string(out), "\n") {
		l := strings.ToLower(line)
		if strings.Contains(l, "rtl") || strings.Contains(l, "airspy") || strings.Contains(l, "sdr") {
			found = append(found, strings.TrimSpace(line))
		}
	}
	return found
}

func gitState(dir string) (hasRemote bool, remoteURL, local, remote string, update bool) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return false, "", "", "", false
	}
	urlOut, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		return false, "", versionString(dir), "", false
	}
	remoteURL = strings.TrimSpace(string(urlOut))
	local = versionString(dir)
	_ = exec.Command("git", "-C", dir, "fetch", "--quiet", "origin").Run()
	branchOut, _ := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	branch := strings.TrimSpace(string(branchOut))
	if branch == "" {
		branch = "main"
	}
	remOut, err := exec.Command("git", "-C", dir, "rev-parse", "--short", "origin/"+branch).Output()
	if err != nil {
		remOut, err = exec.Command("git", "-C", dir, "rev-parse", "--short", "origin/main").Output()
	}
	if err == nil {
		remote = strings.TrimSpace(string(remOut))
	}
	locHash, _ := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output()
	loc := strings.TrimSpace(string(locHash))
	update = remote != "" && loc != "" && remote != loc
	return true, remoteURL, local, remote, update
}

type updateResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func checkUpdate(dir string) updateResult {
	has, url, local, remote, avail := gitState(dir)
	if !has {
		return updateResult{OK: true, Message: "no git remote configured"}
	}
	if !avail {
		return updateResult{OK: true, Message: fmt.Sprintf("up to date (%s) · %s", local, url)}
	}
	return updateResult{OK: true, Message: fmt.Sprintf("update available: local %s → remote %s", local, remote)}
}

func installUpdate(dir string) updateResult {
	has, _, _, _, _ := gitState(dir)
	if !has {
		return updateResult{OK: false, Message: "no git remote configured"}
	}
	cmds := [][]string{
		{"git", "-C", dir, "pull", "--ff-only"},
		{"go", "build", "-tags", "libopus", "-o", filepath.Join(dir, "meshrelay-feeder"), "./cmd/meshrelay-feeder"},
	}
	for _, c := range cmds {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return updateResult{OK: false, Message: fmt.Sprintf("%v: %s", err, strings.TrimSpace(string(out)))}
		}
	}
	_ = exec.Command("systemctl", "restart", "meshrelay-feeder").Run()
	return updateResult{OK: true, Message: "updated and restarted"}
}
