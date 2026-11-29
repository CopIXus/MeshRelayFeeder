package audio

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// WAVMono holds PCM samples from a WAV file, resampled if needed.
type WAVMono struct {
	Rate    int
	Samples []float64
}

// ReadWAVMono reads a PCM WAV (16-bit mono or stereo→mono) file.
func ReadWAVMono(path string) (*WAVMono, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	hdr := make([]byte, 12)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return nil, err
	}
	if string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a WAVE file")
	}

	var (
		audioFormat   uint16
		numChannels   uint16
		sampleRate    uint32
		bitsPerSample uint16
		data []byte
	)

	for {
		chunkHdr := make([]byte, 8)
		if _, err := io.ReadFull(f, chunkHdr); err != nil {
			return nil, fmt.Errorf("wav: missing data chunk")
		}
		id := string(chunkHdr[0:4])
		size := binary.LittleEndian.Uint32(chunkHdr[4:8])
		payload := make([]byte, size)
		if _, err := io.ReadFull(f, payload); err != nil {
			return nil, err
		}
		// Skip pad byte for odd sizes.
		if size%2 == 1 {
			_, _ = f.Read(make([]byte, 1))
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, fmt.Errorf("wav: bad fmt chunk")
			}
			audioFormat = binary.LittleEndian.Uint16(payload[0:2])
			numChannels = binary.LittleEndian.Uint16(payload[2:4])
			sampleRate = binary.LittleEndian.Uint32(payload[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(payload[14:16])
		case "data":
			data = payload
			goto done
		}
	}
done:
	if audioFormat != 1 {
		return nil, fmt.Errorf("wav: only PCM supported (format %d)", audioFormat)
	}
	if bitsPerSample != 16 {
		return nil, fmt.Errorf("wav: only 16-bit PCM supported")
	}
	if numChannels < 1 || numChannels > 2 {
		return nil, fmt.Errorf("wav: unsupported channel count %d", numChannels)
	}

	nFrames := len(data) / (int(numChannels) * 2)
	samples := make([]float64, nFrames)
	for i := 0; i < nFrames; i++ {
		off := i * int(numChannels) * 2
		v := int16(binary.LittleEndian.Uint16(data[off:]))
		if numChannels == 2 {
			v2 := int16(binary.LittleEndian.Uint16(data[off+2:]))
			samples[i] = (float64(v) + float64(v2)) / 2 / 32768.0
		} else {
			samples[i] = float64(v) / 32768.0
		}
	}
	return &WAVMono{Rate: int(sampleRate), Samples: samples}, nil
}
