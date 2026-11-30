package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"time"
)

// UDPPCMReader reads mono PCM datagrams from rtl_airband udp_stream.
// RTLSDR-Airband v7 sends little-endian float32 samples at WAVE_RATE (16 kHz with NFM).
type UDPPCMReader struct {
	conn *net.UDPConn
	buf  []byte
}

// ListenUDPPCM binds a UDP socket for PCM ingest.
func ListenUDPPCM(addr string) (*UDPPCMReader, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, err
	}
	_ = c.SetReadBuffer(1 << 20)
	return &UDPPCMReader{conn: c, buf: make([]byte, 65535)}, nil
}

// ReadFloat reads one datagram and converts it to float64 samples.
func (r *UDPPCMReader) ReadFloat(timeout time.Duration) ([]float64, error) {
	_ = r.conn.SetReadDeadline(time.Now().Add(timeout))
	buf := r.buf
	if cap(buf) < 65535 {
		buf = make([]byte, 65535)
		r.buf = buf
	}
	n, _, err := r.conn.ReadFromUDP(buf)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("empty pcm datagram")
	}
	// Prefer float32 (rtl_airband udp_stream). Fall back to int16 LE for lab injectors.
	if n%4 == 0 {
		return Float32LEToFloat(buf[:n]), nil
	}
	if n%2 == 0 {
		return Int16LEToFloat(buf[:n]), nil
	}
	return nil, fmt.Errorf("odd pcm datagram length %d", n)
}

// Close releases the socket.
func (r *UDPPCMReader) Close() error {
	return r.conn.Close()
}

// Float32LEToFloat converts little-endian float32 mono PCM to float64.
func Float32LEToFloat(pcm []byte) []float64 {
	n := len(pcm) / 4
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		bits := binary.LittleEndian.Uint32(pcm[i*4:])
		out[i] = float64(math.Float32frombits(bits))
	}
	return out
}
