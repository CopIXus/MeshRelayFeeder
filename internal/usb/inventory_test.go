package usb

import "testing"

func TestProfileFromDevice(t *testing.T) {
	if ProfileFromDevice(Device{VendorID: "0bda", ProductID: "2838"}) != "rtlsdr" {
		t.Fatal("rtl")
	}
	if ProfileFromDevice(Device{VendorID: "1d50", ProductID: "60a2"}) != "airspy_r2" {
		t.Fatal("r2")
	}
	if ProfileFromDevice(Device{VendorID: "1d50", ProductID: "60a1"}) != "airspy_mini" {
		t.Fatal("mini")
	}
}

func TestIsHelpers(t *testing.T) {
	if !IsRTLSDR(Device{VendorID: "0BDA"}) {
		t.Fatal("rtl")
	}
	if !IsAirspy(Device{VendorID: "1d50"}) {
		t.Fatal("airspy")
	}
}

func TestListSDROnNonLinux(t *testing.T) {
	devs, err := ListSDR()
	if err != nil {
		t.Fatal(err)
	}
	_ = devs
}