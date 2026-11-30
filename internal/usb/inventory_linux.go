//go:build linux

package usb

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ListSDR returns RTL-SDR and Airspy devices attached via USB.
func ListSDR() ([]Device, error) {
	found, err := listFromSysfs()
	if err == nil && len(found) > 0 {
		return found, nil
	}
	lsusb, err2 := listFromLsusb()
	if err2 != nil {
		if err != nil {
			return nil, err
		}
		return nil, err2
	}
	return lsusb, nil
}

func listFromSysfs() ([]Device, error) {
	root := "/sys/bus/usb/devices"
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []Device
	idx := 0
	seen := map[string]bool{}
	for _, ent := range entries {
		base := filepath.Join(root, ent.Name())
		vid, _ := readTrim(filepath.Join(base, "idVendor"))
		pid, _ := readTrim(filepath.Join(base, "idProduct"))
		if !sdrVendor(vid) {
			continue
		}
		serial, _ := readTrim(filepath.Join(base, "serial"))
		manu, _ := readTrim(filepath.Join(base, "manufacturer"))
		prod, _ := readTrim(filepath.Join(base, "product"))
		name := strings.TrimSpace(strings.Join([]string{manu, prod}, " "))
		if name == "" {
			name = fmt.Sprintf("USB %s:%s", vid, pid)
		}
		key := vid + ":" + pid + ":" + serial + ":" + ent.Name()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Device{
			VendorID:  vid,
			ProductID: pid,
			Serial:    serial,
			Name:      name,
			BusPath:   ent.Name(),
			Index:     idx,
		})
		idx++
	}
	return out, nil
}

func readTrim(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func sdrVendor(vid string) bool {
	v := strings.ToLower(vid)
	return v == vendorRTL || v == vendorAirspy
}

func listFromLsusb() ([]Device, error) {
	out, err := exec.Command("lsusb", "-v").Output()
	if err != nil {
		return listFromLsusbPlain()
	}
	return parseLsusbVerbose(out)
}

func listFromLsusbPlain() ([]Device, error) {
	out, err := exec.Command("lsusb").Output()
	if err != nil {
		return nil, err
	}
	var found []Device
	idx := 0
	for _, line := range strings.Split(string(out), "\n") {
		l := strings.ToLower(line)
		if !(strings.Contains(l, "rtl") || strings.Contains(l, "airspy") || strings.Contains(l, "2838") || strings.Contains(l, "1d50")) {
			continue
		}
		vid, pid := parseLsusbVIDPID(line)
		if vid == "" && !strings.Contains(l, "rtl") && !strings.Contains(l, "airspy") {
			continue
		}
		if vid != "" && !sdrVendor(vid) {
			continue
		}
		found = append(found, Device{
			VendorID:  vid,
			ProductID: pid,
			Name:      strings.TrimSpace(line),
			Index:     idx,
		})
		idx++
	}
	return found, nil
}

func parseLsusbVIDPID(line string) (vid, pid string) {
	// Bus 001 Device 003: ID 0bda:2838 Realtek ...
	i := strings.Index(strings.ToUpper(line), "ID ")
	if i < 0 {
		return "", ""
	}
	rest := strings.TrimSpace(line[i+3:])
	parts := strings.Fields(rest)
	if len(parts) == 0 {
		return "", ""
	}
	id := strings.Split(parts[0], ":")
	if len(id) != 2 {
		return "", ""
	}
	return strings.ToLower(id[0]), strings.ToLower(id[1])
}

func parseLsusbVerbose(out []byte) ([]Device, error) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	var (
		cur    *Device
		found  []Device
		idx    int
		curVID string
		curPID string
	)
	flush := func() {
		if cur == nil {
			return
		}
		if cur.VendorID == "" {
			cur.VendorID = curVID
		}
		if cur.ProductID == "" {
			cur.ProductID = curPID
		}
		if !sdrVendor(cur.VendorID) {
			cur = nil
			return
		}
		cur.Index = idx
		idx++
		found = append(found, *cur)
		cur = nil
	}
	for sc.Scan() {
		line := sc.Text()
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "Bus ") && strings.Contains(trim, "Device ") && strings.Contains(trim, "ID ") {
			flush()
			vid, pid := parseLsusbVIDPID(trim)
			curVID, curPID = vid, pid
			if !sdrVendor(vid) {
				continue
			}
			name := trim
			if i := strings.Index(strings.ToUpper(trim), "ID "); i >= 0 {
				rest := strings.TrimSpace(trim[i+3:])
				parts := strings.Fields(rest)
				if len(parts) > 1 {
					name = strings.Join(parts[1:], " ")
				}
			}
			cur = &Device{VendorID: vid, ProductID: pid, Name: name}
			continue
		}
		if cur == nil {
			continue
		}
		lower := strings.ToLower(trim)
		if strings.HasPrefix(lower, "iserial") {
			if i := strings.Index(trim, " "); i >= 0 {
				cur.Serial = strings.TrimSpace(trim[i+1:])
			}
		}
		if strings.HasPrefix(lower, "iproduct") {
			if i := strings.Index(trim, " "); i >= 0 {
				p := strings.TrimSpace(trim[i+1:])
				if p != "" {
					cur.Name = p
				}
			}
		}
	}
	flush()
	if len(found) == 0 {
		return listFromLsusbPlain()
	}
	return found, nil
}