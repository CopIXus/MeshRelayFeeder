package audio

import "encoding/binary"

// Int16LEToFloat converts little-endian signed 16-bit mono PCM to float64 [-1,1].
func Int16LEToFloat(pcm []byte) []float64 {
	n := len(pcm) / 2
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		v := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		out[i] = float64(v) / 32768.0
	}
	return out
}

// FloatToInt16LE converts float samples to little-endian int16 PCM.
func FloatToInt16LE(samples []float64) []byte {
	out := make([]byte, len(samples)*2)
	for i, x := range samples {
		if x > 1 {
			x = 1
		} else if x < -1 {
			x = -1
		}
		v := int16(x * 32767)
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	return out
}
