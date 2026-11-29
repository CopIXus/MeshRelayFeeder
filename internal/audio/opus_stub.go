//go:build !cgo || !libopus

package audio

import "sync"

// stubEncoder emits valid 20 ms Opus silence frames. Used for MRS1 / pipeline
// tests without libopus. Production Pi builds use: go build -tags libopus (CGO).
type stubEncoder struct {
	rate  int
	frame int
	once  sync.Once
}

func newOpusEncoder(sampleRate int) (OpusEncoder, error) {
	return &stubEncoder{
		rate:  sampleRate,
		frame: FrameSamples20ms(sampleRate),
	}, nil
}

func (e *stubEncoder) SampleRate() int   { return e.rate }
func (e *stubEncoder) FrameSamples() int { return e.frame }

// A minimal CELT silence packet accepted by Opus decoders (20 ms).
var opusSilence = []byte{0xF8, 0xFF, 0xFE}

func (e *stubEncoder) Encode(samples []float64) ([]byte, error) {
	_ = samples
	e.once.Do(func() {})
	out := make([]byte, len(opusSilence))
	copy(out, opusSilence)
	return out, nil
}

func (e *stubEncoder) Close() error { return nil }
