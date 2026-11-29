package console

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	TempF      float64 `json:"temp_f,omitempty"`
	TempStatus string  `json:"temp_status,omitempty"`
	Volts      float64 `json:"volts,omitempty"`
	Amps       float64 `json:"amps,omitempty"`
	VoltsKnown bool    `json:"volts_known"`
	AmpsKnown  bool    `json:"amps_known"`
	UnderVoltage         bool   `json:"under_voltage"`
	UnderVoltageOccurred bool   `json:"under_voltage_occurred"`
	PowerStatus          string `json:"power_status,omitempty"`
	PowerDetail          string `json:"power_detail,omitempty"`
	DiskFreeGB float64 `json:"disk_free_gb,omitempty"`
	DiskTotalGB float64 `json:"disk_total_gb,omitempty"`
	SDRDevices []string   `json:"sdr_devices"`
	SDRUSB     []SDRUSBInfo `json:"sdr_usb"`
	PowerAdvice string    `json:"power_advice,omitempty"`
	HasRemote  bool    `json:"has_remote"`
	RemoteURL  string  `json:"remote_url,omitempty"`
	LocalRev   string  `json:"local_rev,omitempty"`
	RemoteRev  string  `json:"remote_rev,omitempty"`
	UpdateAvail bool   `json:"update_available"`
}

// SDRUSBInfo is one physical stick seen on USB.
type SDRUSBInfo struct {
	Index  int    `json:"index"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Serial string `json:"serial,omitempty"`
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
	info.TempF, info.TempStatus = classifyTempC(info.TempC)
	info.DiskFreeGB, info.DiskTotalGB = diskGB("/")
	info.SDRUSB = listUSBSDRInfo()
	for _, d := range info.SDRUSB {
		info.SDRDevices = append(info.SDRDevices, d.Name)
	}
	info.PowerAdvice = "Official supply for this board: 5.1 V at 2.5 A on a short cable. One RTL-SDR draws about 300 mA while streaming; two need about 600 mA. The Pi USB ports share about 1.2 A total — put a second stick on a powered USB hub. A second stick will not stay up while the under-voltage flag is set."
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
	var names []string
	for _, d := range listUSBSDRInfo() {
		names = append(names, d.Name)
	}
	return names
}

func listUSBSDRInfo() []SDRUSBInfo {
	out, err := exec.Command("lsusb").Output()
	if err != nil {
		return nil
	}
	var found []SDRUSBInfo
	idx := 0
	for _, line := range strings.Split(string(out), "\n") {
		l := strings.ToLower(line)
		if !(strings.Contains(l, "rtl") || strings.Contains(l, "airspy") || strings.Contains(l, "sdr")) {
			continue
		}
		name := strings.TrimSpace(line)
		found = append(found, SDRUSBInfo{
			Index: idx, ID: strconv.Itoa(idx), Name: name,
		})
		idx++
	}
	return found
}

func presentDeviceIDs() map[string]bool {
	m := map[string]bool{}
	for _, d := range listUSBSDRInfo() {
		m[d.ID] = true
		m[strconv.Itoa(d.Index)] = true
	}
	if len(m) == 0 {
		return nil
	}
	return m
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

// classifyTempC maps a SoC temperature to Fahrenheit and a range label.
// Raspberry Pi firmware begins throttling at 80°C. Below 70°C is the normal range.
func classifyTempC(c float64) (f float64, status string) {
	if c <= 0 {
		return 0, "unknown"
	}
	f = c*9.0/5.0 + 32
	switch {
	case c >= 80:
		return f, "hot"
	case c >= 70:
		return f, "warm"
	default:
		return f, "normal"
	}
}

// classifyPower reports whether the supply is inside the configured floors.
// readable is true when the under-voltage flag was actually read.
func classifyPower(volts float64, voltsKnown bool, amps float64, ampsKnown bool, underNow, underPast, readable bool, minV, minA float64) (status, detail string) {
	if !readable && !voltsKnown && !ampsKnown {
		return "unknown", "no supply telemetry on this board"
	}
	var reasons []string
	low := false
	if underNow {
		low = true
		reasons = append(reasons, "undervoltage now")
	}
	if voltsKnown && volts < minV {
		low = true
		reasons = append(reasons, fmt.Sprintf("%.2f V is below %.2f V", volts, minV))
	}
	if ampsKnown && amps < minA {
		low = true
		reasons = append(reasons, fmt.Sprintf("%.2f A is below %.2f A", amps, minA))
	}
	if low {
		reasons = append(reasons, "a second SDR often fails to start when the 5 V rail sags — use the Pi's rated supply or a powered USB hub")
		return "low", strings.Join(reasons, "; ")
	}
	if underPast {
		return "warn", "undervoltage occurred since boot"
	}
	return "ok", ""
}

var (
	reVolt = regexp.MustCompile(`(?i)(EXT5V_V|5V_IN[A-Z0-9_]*)\b.*?=\s*([0-9]+(?:\.[0-9]+)?)\s*V`)
	reAmp  = regexp.MustCompile(`(?i)(EXT5V_A|5V_IN[A-Z0-9_]*A|INPUT_A)\b.*?=\s*([0-9]+(?:\.[0-9]+)?)\s*A`)
	reThr  = regexp.MustCompile(`(?i)throttled=(0x[0-9a-f]+)`)
)

func readSupply() (volts, amps float64, voltsKnown, ampsKnown, underNow, underPast, readable bool) {
	if out, err := exec.Command("vcgencmd", "get_throttled").Output(); err == nil {
		if m := reThr.FindStringSubmatch(string(out)); m != nil {
			if v, err := strconv.ParseUint(m[1], 0, 32); err == nil {
				readable = true
				underNow = v&0x1 != 0
				underPast = v&0x10000 != 0
			}
		}
	}
	out, err := exec.Command("vcgencmd", "pmic_read_adc").Output()
	if err != nil {
		return volts, amps, voltsKnown, ampsKnown, underNow, underPast, readable
	}
	text := string(out)
	if m := reVolt.FindStringSubmatch(text); m != nil {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil && v > 0 {
			volts, voltsKnown = v, true
		}
	}
	if m := reAmp.FindStringSubmatch(text); m != nil {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil && v > 0 {
			amps, ampsKnown = v, true
		}
	}
	return volts, amps, voltsKnown, ampsKnown, underNow, underPast, readable
}

func annotatePower(info SysInfo, minV, minA float64) SysInfo {
	v, a, vk, ak, uv, uvp, ok := readSupply()
	info.Volts, info.Amps = v, a
	info.VoltsKnown, info.AmpsKnown = vk, ak
	info.UnderVoltage = uv
	info.UnderVoltageOccurred = uvp
	info.PowerStatus, info.PowerDetail = classifyPower(v, vk, a, ak, uv, uvp, ok, minV, minA)
	return info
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
