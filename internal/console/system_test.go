package console

import "testing"

func TestClassifyTemp(t *testing.T) {
	f, status := classifyTempC(40)
	if status != "normal" || f < 103 || f > 105 {
		t.Fatalf("40C: %v %s", f, status)
	}
	if _, status := classifyTempC(75); status != "warm" {
		t.Fatal(status)
	}
	if _, status := classifyTempC(82); status != "hot" {
		t.Fatal(status)
	}
	if _, status := classifyTempC(0); status != "unknown" {
		t.Fatal(status)
	}
}

func TestClassifyPower(t *testing.T) {
	if status, _ := classifyPower(0, false, 0, false, false, false, false, false, false, 4.8, 2.5); status != "unknown" {
		t.Fatal(status)
	}
	if status, _ := classifyPower(5.1, true, 3.0, true, false, false, false, false, true, 4.8, 2.5); status != "ok" {
		t.Fatal(status)
	}
	status, detail := classifyPower(4.6, true, 1.2, true, true, true, false, false, true, 4.8, 2.5)
	if status != "low" || detail == "" {
		t.Fatalf("%s %s", status, detail)
	}
	if status, detail := classifyPower(5.1, true, 0, false, false, true, false, false, true, 4.8, 2.5); status != "warn" || detail == "" {
		t.Fatalf("%s %s", status, detail)
	}
	if status, detail := classifyPower(5.1, true, 1.0, true, false, false, false, false, true, 4.8, 2.5); status != "warn" || detail == "" {
		t.Fatalf("low amps alone should warn: %s %s", status, detail)
	}
	if status, detail := classifyPower(5.1, true, 3.0, true, false, false, true, true, true, 4.8, 2.5); status != "warn" || detail == "" {
		t.Fatalf("freq cap bits: %s %s", status, detail)
	}
}

func TestImageExt(t *testing.T) {
	if ext, ok := imageExt([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0}); !ok || ext != ".png" {
		t.Fatal(ext, ok)
	}
	if _, ok := imageExt([]byte("not an image")); ok {
		t.Fatal("accepted non-image")
	}
}
