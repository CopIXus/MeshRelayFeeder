package feeder

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/audio"
)

const (
	digitalPacerEvery    = 20 * time.Millisecond
	digitalJitterHold    = 200 * time.Millisecond // start pacing after this much audio
	digitalGapFillMax    = 300 * time.Millisecond // fill shorter gaps with silence
	digitalSegmentHang   = 1 * time.Second        // merge fragmented segments
	digitalIdleTimeout   = 2 * time.Second        // hard close if nothing arrives
	digitalMaxDebugSamp  = 16000 * 60             // 60 s @ 8 kHz cap for debug WAV
)

// digitalFrame is one sdr2tak.audio.v1 NDJSON line from SDRTrunk AudioFrameExporter.
type digitalFrame struct {
	Schema     string `json:"schema"`
	Encrypted  bool   `json:"encrypted"`
	Silence    bool   `json:"silence"`
	End        bool   `json:"end"`
	Talkgroup  string `json:"talkgroup"`
	RadioID    string `json:"radio_id"`
	SampleRate int    `json:"sample_rate"`
	PCMB64     string `json:"pcm_b64"`
	Timeslot   int    `json:"timeslot"`
	System     string `json:"system,omitempty"`
	Site       string `json:"site,omitempty"`
	Channel    string `json:"channel,omitempty"`
	FreqHz     int64  `json:"frequency_hz,omitempty"`
	Seq        int64  `json:"seq,omitempty"`
	SampleOff  int64  `json:"sample_offset,omitempty"`
}

type digitalCallKey struct {
	System    string
	Timeslot  int
	Talkgroup string
}

func (k digitalCallKey) String() string {
	sys := k.System
	if sys == "" {
		sys = "_"
	}
	return fmt.Sprintf("%s|%d|%s", sys, k.Timeslot, k.Talkgroup)
}

// digitalCall is one active (or hanging) talkgroup → channel pipeline.
type digitalCall struct {
	key       digitalCallKey
	channelID string
	rt        *channelRuntime
	resampler *audio.LinearResampler
	pcmQueue  []float64 // opus-rate samples waiting for the pacer
	started   bool      // true once jitter hold has been met
	hangUntil time.Time // non-zero while merging segments
	lastAudio time.Time
	filling   bool // currently inserting silence for a short gap

	// measurement
	wallStart    time.Time
	lastBatchAt  time.Time
	sourceRate   int
	audioSamples int64 // source-rate samples received
	audioMS      int64 // opus-rate audio enqueued (ms)
	gapMaxMS     int64
	bursts       int
	segments     int
	framesSent   int
	fillMS       int64
	rawPCM       []float64 // source-rate capture when debug enabled
}

// digitalBridge owns concurrent calls for one TCP exporter connection.
type digitalBridge struct {
	f        *Feeder
	runtimes map[string]*channelRuntime
	mu       sync.Mutex
	calls    map[digitalCallKey]*digitalCall
}

func newDigitalBridge(f *Feeder, runtimes map[string]*channelRuntime) *digitalBridge {
	return &digitalBridge{
		f:        f,
		runtimes: runtimes,
		calls:    map[digitalCallKey]*digitalCall{},
	}
}

// runDigitalBridge listens for SDRTrunk talkgroup PCM (CopIXus AudioFrameExporter
// connects to us on audio_host:audio_port, default 127.0.0.1:29502).
func (f *Feeder) runDigitalBridge(runtimes map[string]*channelRuntime) {
	cfg := f.cfg.Digital
	if !cfg.Enabled {
		f.log.Printf("digital: disabled")
		return
	}
	addr := fmt.Sprintf("%s:%d", cfg.AudioHost, cfg.AudioPort)
	f.log.Printf("digital: listening for SDRTrunk audio on %s (%d routes)", addr, len(cfg.Routes))

	for {
		select {
		case <-f.stopCh:
			return
		default:
		}
		err := f.digitalListen(addr, runtimes)
		if err != nil && err != io.EOF {
			f.log.Printf("digital: %v", err)
		}
		select {
		case <-f.stopCh:
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (f *Feeder) digitalListen(addr string, runtimes map[string]*channelRuntime) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		f.status.SetDigitalLink(false, addr, err.Error())
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	defer ln.Close()
	f.status.SetDigitalLink(false, addr, "waiting for SDRTrunk")
	f.log.Printf("digital: waiting for SDRTrunk on %s", addr)

	go func() {
		<-f.stopCh
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-f.stopCh:
				return nil
			default:
				return err
			}
		}
		f.log.Printf("digital: SDRTrunk connected from %s", conn.RemoteAddr())
		f.status.SetDigitalLink(true, addr, "connected")
		err = f.digitalConn(conn, runtimes)
		f.status.SetDigitalLink(false, addr, "disconnected")
		if err != nil && err != io.EOF {
			f.log.Printf("digital session: %v", err)
		}
		select {
		case <-f.stopCh:
			return nil
		default:
		}
	}
}

func (f *Feeder) digitalConn(conn net.Conn, runtimes map[string]*channelRuntime) error {
	defer conn.Close()
	bridge := newDigitalBridge(f, runtimes)
	defer bridge.closeAll("disconnect")

	reader := bufio.NewReaderSize(conn, 256*1024)
	ticker := time.NewTicker(digitalPacerEvery)
	defer ticker.Stop()

	errCh := make(chan error, 1)
	go func() {
		for {
			_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
			line, err := reader.ReadBytes('\n')
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				errCh <- err
				return
			}
			line = []byte(strings.TrimSpace(string(line)))
			if len(line) == 0 {
				continue
			}
			var fr digitalFrame
			if err := json.Unmarshal(line, &fr); err != nil {
				continue
			}
			bridge.handleFrame(fr)
		}
	}()

	for {
		select {
		case <-f.stopCh:
			return nil
		case err := <-errCh:
			return err
		case <-ticker.C:
			bridge.tick()
		}
	}
}

func (b *digitalBridge) handleFrame(fr digitalFrame) {
	tg := strings.TrimSpace(fr.Talkgroup)
	if tg == "" && !fr.End && !fr.Encrypted {
		return
	}
	route := b.f.cfg.Digital.RouteByTalkgroup(tg, fr.System)
	if route == nil {
		if tg != "" {
			b.f.status.NoteSeenTalkgroup(fr.System, tg, fr.RadioID, fr.Encrypted, false)
		}
		return
	}
	rt := b.runtimes[route.ChannelID]
	if rt == nil || !rt.def.Digital {
		b.f.status.NoteSeenTalkgroup(fr.System, tg, fr.RadioID, fr.Encrypted, false)
		return
	}
	b.f.status.NoteSeenTalkgroup(fr.System, tg, fr.RadioID, fr.Encrypted, true)
	b.f.status.NoteDigitalTalkgroup(route.ChannelID, tg, fr.RadioID)

	key := digitalCallKey{
		System:    fr.System,
		Timeslot:  fr.Timeslot,
		Talkgroup: normalizeDigitalTG(tg),
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if fr.Encrypted {
		if c := b.calls[key]; c != nil {
			b.finishLocked(c, "encrypted")
		}
		return
	}

	if fr.End || (fr.Silence && fr.PCMB64 == "") {
		if c := b.calls[key]; c != nil {
			// Segment ended — hang briefly so a fragmented segment can resume.
			c.hangUntil = time.Now().Add(digitalSegmentHang)
			c.segments++
		}
		return
	}

	raw, err := base64.StdEncoding.DecodeString(fr.PCMB64)
	if err != nil || len(raw) < 2 {
		return
	}
	rate := fr.SampleRate
	if rate < 4000 || rate > 48000 {
		rate = 8000
	}
	samples := audio.Int16LEToFloat(raw)
	now := time.Now()

	c := b.calls[key]
	if c == nil {
		c = &digitalCall{
			key:       key,
			channelID: route.ChannelID,
			rt:        rt,
			resampler: audio.NewLinearResampler(rate, b.f.cfg.OpusHz),
			wallStart: now,
			sourceRate: rate,
			segments:  1,
		}
		b.calls[key] = c
		b.f.status.SetTone(route.ChannelID, true)
		b.f.log.Printf("digital: call start %s → %s", key.String(), route.ChannelID)
	} else {
		c.hangUntil = time.Time{} // resume cancels hang
		if c.sourceRate != rate {
			c.resampler = audio.NewLinearResampler(rate, b.f.cfg.OpusHz)
			c.sourceRate = rate
		}
	}

	if !c.lastBatchAt.IsZero() {
		gap := now.Sub(c.lastBatchAt).Milliseconds()
		if gap > c.gapMaxMS {
			c.gapMaxMS = gap
		}
		if gap > 40 {
			c.bursts++
		}
	}
	c.lastBatchAt = now
	c.lastAudio = now
	c.audioSamples += int64(len(samples))

	if b.f.cfg.Digital.DebugWAVDir != "" && len(c.rawPCM) < digitalMaxDebugSamp {
		remain := digitalMaxDebugSamp - len(c.rawPCM)
		if len(samples) < remain {
			remain = len(samples)
		}
		c.rawPCM = append(c.rawPCM, samples[:remain]...)
	}

	up := c.resampler.Process(samples)
	c.pcmQueue = append(c.pcmQueue, up...)
	c.audioMS = int64(len(c.pcmQueue)+c.framesSent*b.f.cfg.OpusHz/50) * 1000 / int64(b.f.cfg.OpusHz)

	b.f.status.NotePCM(route.ChannelID, len(raw))
	if fr.RadioID != "" {
		b.f.status.NoteUnitID(route.ChannelID, fr.RadioID)
	}
}

func (b *digitalBridge) tick() {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	frame := 0
	if b.f.cfg.OpusHz > 0 {
		frame = b.f.cfg.OpusHz / 50
	}
	if frame < 1 {
		frame = 320
	}
	holdSamples := int(digitalJitterHold.Seconds() * float64(b.f.cfg.OpusHz))
	fillSamples := frame // one frame of silence per tick while filling

	for key, c := range b.calls {
		if !c.lastAudio.IsZero() && now.Sub(c.lastAudio) > digitalIdleTimeout && c.hangUntil.IsZero() {
			b.finishLocked(c, "idle")
			continue
		}
		if !c.hangUntil.IsZero() && now.After(c.hangUntil) && len(c.pcmQueue) < frame {
			b.finishLocked(c, "hang")
			continue
		}

		if !c.started {
			if len(c.pcmQueue) >= holdSamples {
				c.started = true
			} else if c.hangUntil.IsZero() {
				continue
			} else if len(c.pcmQueue) < frame {
				continue
			} else {
				c.started = true
			}
		}

		// Short-gap fill: if queue is dry but we are within fill window of last audio, insert silence.
		if len(c.pcmQueue) < frame {
			since := now.Sub(c.lastAudio)
			if since > 0 && since < digitalGapFillMax && c.hangUntil.IsZero() {
				c.pcmQueue = append(c.pcmQueue, make([]float64, fillSamples)...)
				c.fillMS += int64(digitalPacerEvery / time.Millisecond)
				c.filling = true
			} else {
				c.filling = false
				continue
			}
		} else {
			c.filling = false
		}

		chunk := c.pcmQueue[:frame]
		c.pcmQueue = c.pcmQueue[frame:]
		opus, err := c.rt.enc.Encode(chunk)
		if err != nil {
			b.f.log.Printf("digital opus %s: %v", c.channelID, err)
			continue
		}
		for _, s := range c.rt.sessions {
			if err := s.client.SendOpus(opus); err != nil {
				b.f.log.Printf("digital send %s: %v", s.client.Label(), err)
			}
		}
		c.framesSent++
		b.f.status.NoteAudio(c.channelID)
		_ = key
	}
}

func (b *digitalBridge) finishLocked(c *digitalCall, reason string) {
	wallMS := time.Since(c.wallStart).Milliseconds()
	audioMS := int64(c.framesSent) * 20
	quality := 100.0
	if wallMS > 0 {
		quality = float64(audioMS) / float64(wallMS) * 100
		if quality > 100 {
			quality = 100
		}
	}
	b.f.log.Printf("digital: call end %s → %s reason=%s wall_ms=%d audio_ms=%d fill_ms=%d gap_max_ms=%d bursts=%d segments=%d frames=%d quality=%.0f%%",
		c.key.String(), c.channelID, reason, wallMS, audioMS, c.fillMS, c.gapMaxMS, c.bursts, c.segments, c.framesSent, quality)

	b.f.status.NoteDigitalQuality(c.channelID, DigitalQuality{
		WallMS:   wallMS,
		AudioMS:  audioMS,
		FillMS:   c.fillMS,
		GapMaxMS: c.gapMaxMS,
		Bursts:   c.bursts,
		Segments: c.segments,
		Frames:   c.framesSent,
		Quality:  quality,
		Reason:   reason,
	})

	if dir := b.f.cfg.Digital.DebugWAVDir; dir != "" && len(c.rawPCM) > 0 {
		name := fmt.Sprintf("%s_%s_%d.wav", c.channelID, strings.ReplaceAll(c.key.String(), "|", "_"), c.wallStart.Unix())
		path := filepath.Join(dir, name)
		if err := audio.WriteWAVMono(path, c.sourceRate, c.rawPCM); err != nil {
			b.f.log.Printf("digital: debug wav %s: %v", path, err)
		} else {
			b.f.log.Printf("digital: wrote debug wav %s (%d samples @ %d Hz)", path, len(c.rawPCM), c.sourceRate)
		}
	}

	b.f.status.SetTone(c.channelID, false)
	b.f.status.ClearUnitID(c.channelID)
	for _, s := range c.rt.sessions {
		s.client.EndTalk()
	}
	// Drain leftover pending on the shared encoder buffer for this channel.
	c.rt.pending = c.rt.pending[:0]
	delete(b.calls, c.key)
}

func (b *digitalBridge) closeAll(reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.calls {
		b.finishLocked(c, reason)
	}
}

func normalizeDigitalTG(s string) string {
	s = strings.TrimSpace(strings.ToUpper(s))
	s = strings.TrimPrefix(s, "TG")
	s = strings.TrimPrefix(s, "TALKGROUP")
	return strings.TrimSpace(s)
}
