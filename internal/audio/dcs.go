package audio

import (
	"math"
	"strconv"
)

// DCS detects a Digital Coded Squelch code in demodulated audio.
// Codes are three octal digits (e.g. "025"). The detector correlates
// soft bits at 134.4 baud against the Golay (23,12) codeword.
type DCS struct {
	bits     []float64 // +1 / -1 pattern, length 23
	rate     int
	samplesPerBit float64
	phase    float64
	corr     float64
	open     bool
	thresh   float64
	window   []float64
	winPos   int
	winSize  int
}

// NewDCS builds a detector for an octal DCS code string such as "025".
func NewDCS(code string, sampleRate int) (*DCS, error) {
	n, err := strconv.ParseUint(code, 8, 9)
	if err != nil {
		return nil, err
	}
	word := golay23Encode(dcsDataWord(uint16(n)))
	bits := make([]float64, 23)
	for i := 0; i < 23; i++ {
		if (word>>uint(i))&1 == 1 {
			bits[i] = 1
		} else {
			bits[i] = -1
		}
	}
	spb := float64(sampleRate) / 134.4
	win := int(spb * 23 * 2) // two codeword periods
	if win < 256 {
		win = 256
	}
	return &DCS{
		bits:          bits,
		rate:          sampleRate,
		samplesPerBit: spb,
		thresh:        0.35,
		window:        make([]float64, win),
		winSize:       win,
	}, nil
}

// dcsDataWord forms the 12-bit DCS message: fixed 0x800 pattern OR 9-bit code.
func dcsDataWord(code9 uint16) uint16 {
	return 0x800 | (code9 & 0x1FF)
}

// golay23Encode encodes 12 data bits into a 23-bit Golay codeword (LSB first).
// Systematic Golay (23,12) with g(x) generator 0xC75; parity occupies bits 12..22.
func golay23Encode(data12 uint16) uint32 {
	const gen = 0xC75
	poly := uint32(data12&0xFFF) << 11
	for i := 22; i >= 11; i-- {
		if (poly>>uint(i))&1 != 0 {
			poly ^= gen << uint(i-11)
		}
	}
	return uint32(data12&0xFFF) | ((poly & 0x7FF) << 12)
}

// Process feeds mono float samples. Returns whether the code is present.
func (d *DCS) Process(samples []float64) bool {
	for _, x := range samples {
		d.window[d.winPos] = x
		d.winPos = (d.winPos + 1) % d.winSize
	}
	best := 0.0
	for pol := 0; pol < 2; pol++ {
		sign := 1.0
		if pol == 1 {
			sign = -1
		}
		for offset := 0.0; offset < d.samplesPerBit; offset += d.samplesPerBit / 4 {
			sum := 0.0
			count := 0.0
			for bit := 0; bit < 23*2; bit++ {
				idxF := float64(d.winPos) + offset + float64(bit)*d.samplesPerBit
				idx := int(idxF) % d.winSize
				if idx < 0 {
					idx += d.winSize
				}
				expect := d.bits[bit%23] * sign
				sum += d.window[idx] * expect
				count++
			}
			if count > 0 {
				c := math.Abs(sum / count)
				if c > best {
					best = c
				}
			}
		}
	}
	// Normalize roughly by window RMS
	var energy float64
	for _, x := range d.window {
		energy += x * x
	}
	rms := math.Sqrt(energy / float64(d.winSize))
	rel := 0.0
	if rms > 1e-6 {
		rel = best / rms
	}
	d.corr = rel
	d.open = rel >= d.thresh
	return d.open
}

// Open reports the last decided state.
func (d *DCS) Open() bool { return d.open }

// Level is the last correlation score.
func (d *DCS) Level() float64 { return d.corr }
