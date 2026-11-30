//go:build !linux

package usb

// ListSDR returns USB SDR devices on non-Linux hosts (not implemented).
func ListSDR() ([]Device, error) {
	return nil, nil
}