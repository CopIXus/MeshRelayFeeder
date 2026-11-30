package usb

import "strings"

// Device is a USB-attached SDR dongle discovered on the host.
type Device struct {
	VendorID  string `json:"vendor_id"`
	ProductID string `json:"product_id"`
	Serial    string `json:"serial,omitempty"`
	Name      string `json:"name"`
	BusPath   string `json:"bus_path,omitempty"`
	Index     int    `json:"index"`
}

const (
	vendorRTL   = "0bda"
	vendorAirspy = "1d50"
)

// IsRTLSDR reports whether the device is a Realtek RTL-SDR.
func IsRTLSDR(d Device) bool {
	return strings.EqualFold(d.VendorID, vendorRTL)
}

// IsAirspy reports whether the device is an Airspy product.
func IsAirspy(d Device) bool {
	return strings.EqualFold(d.VendorID, vendorAirspy)
}

// ProfileFromDevice maps a discovered device to a receiver profile id.
func ProfileFromDevice(d Device) string {
	if IsAirspy(d) {
		switch strings.ToLower(d.ProductID) {
		case "60a2":
			return "airspy_r2"
		default:
			return "airspy_mini"
		}
	}
	return "rtlsdr"
}