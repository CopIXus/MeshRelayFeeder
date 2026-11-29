//go:build cgo && libopus

package audio

import (
	"fmt"

	"gopkg.in/hraban/opus.v2"
)

type libOpusEncoder struct {
	enc    *opus.Encoder
	rate   int
	frame  int
	pcmBuf []int16
}

func newOpusEncoder(sampleRate int) (OpusEncoder, error) {
	enc, err := opus.NewEncoder(sampleRate, 1, opus.AppVoIP)
	if err != nil {
		return nil, fmt.Errorf("opus encoder: %w", err)
	}
	_ = enc.SetBitrate(16000)
	_ = enc.SetComplexity(5)
	frame := FrameSamples20ms(sampleRate)
	return &libOpusEncoder{
		enc:    enc,
		rate:   sampleRate,
		frame:  frame,
		pcmBuf: make([]int16, frame),
	}, nil
}

func (e *libOpusEncoder) SampleRate() int   { return e.rate }
func (e *libOpusEncoder) FrameSamples() int { return e.frame }

func (e *libOpusEncoder) Encode(samples []float64) ([]byte, error) {
	if len(samples) != e.frame {
		return nil, fmt.Errorf("opus: want %d samples, got %d", e.frame, len(samples))
	}
	for i, x := range samples {
		if x > 1 {
			x = 1
		} else if x < -1 {
			x = -1
		}
		e.pcmBuf[i] = int16(x * 32767)
	}
	out := make([]byte, 1275)
	n, err := e.enc.Encode(e.pcmBuf, out)
	if err != nil {
		return nil, err
	}
	return out[:n], nil
}

func (e *libOpusEncoder) Close() error { return nil }
