package audio

import "fmt"

// OpusEncoder encodes 20 ms mono frames.
type OpusEncoder interface {
	Encode(samples []float64) ([]byte, error)
	Close() error
	SampleRate() int
	FrameSamples() int
}

// NewOpusEncoder returns a 20 ms mono Opus encoder at sampleRate (16000 or 32000).
func NewOpusEncoder(sampleRate int) (OpusEncoder, error) {
	if sampleRate != 16000 && sampleRate != 32000 {
		return nil, fmt.Errorf("opus sample rate must be 16000 or 32000")
	}
	return newOpusEncoder(sampleRate)
}

// FrameSamples20ms is the PCM sample count for one 20 ms Opus frame.
func FrameSamples20ms(sampleRate int) int { return sampleRate / 50 }
