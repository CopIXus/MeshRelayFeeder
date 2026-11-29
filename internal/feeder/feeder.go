package feeder

import (
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/audio"
	"github.com/CopIXus/MeshRelayFeeder/internal/config"
	"github.com/CopIXus/MeshRelayFeeder/internal/mrs1"
)

// Feeder owns capture, gating, encoding, and MeshRelay sessions.
type Feeder struct {
	cfg    *config.Config
	log    *log.Logger
	status *StatusHub

	stopCh chan struct{}
	wg     sync.WaitGroup
}

// channelRuntime is per local radio channel.
type channelRuntime struct {
	def      config.Channel
	gate     *audio.ToneGate
	enc      audio.OpusEncoder
	mdc      *audio.MDCDecoder
	sessions []trackedSession
	pending  []float64
}

type trackedSession struct {
	key    string
	client *mrs1.Client
}

// New builds a feeder from config.
func New(cfg *config.Config, lg *log.Logger) *Feeder {
	if lg == nil {
		lg = log.Default()
	}
	return &Feeder{
		cfg:    cfg,
		log:    lg,
		status: NewStatusHub(),
		stopCh: make(chan struct{}),
	}
}

// Status returns the live status hub for the console.
func (f *Feeder) Status() *StatusHub { return f.status }

// Config returns the active config.
func (f *Feeder) Config() *config.Config { return f.cfg }

// Run starts sessions and capture loops until Stop.
func (f *Feeder) Run() error {
	runtimes := map[string]*channelRuntime{}
	opusHz := f.cfg.OpusHz

	for _, ch := range f.cfg.Channels {
		f.status.EnsureChannel(ch.ID, ch.Name, ch.Enabled, ch.NeedsSecondDongle)
		if !ch.Enabled {
			continue
		}
		gate, err := audio.NewGateForChannel(ch.ToneType, ch.ToneHz, ch.DCSCode, ch.PCMRate, f.cfg.PreRoll(), f.cfg.Hang())
		if err != nil {
			return fmt.Errorf("channel %s gate: %w", ch.ID, err)
		}
		enc, err := audio.NewOpusEncoder(opusHz)
		if err != nil {
			return fmt.Errorf("channel %s opus: %w", ch.ID, err)
		}
		rt := &channelRuntime{def: ch, gate: gate, enc: enc, mdc: audio.NewMDCDecoder(ch.PCMRate)}
		runtimes[ch.ID] = rt
	}

	// Build MeshRelay sessions per server/feed.
	for _, srv := range f.cfg.ActiveServers() {
		for _, feed := range srv.Feeds {
			rt, ok := runtimes[feed.ChannelID]
			if !ok {
				continue
			}
			lmrKey := srv.ID + "|" + feed.ChannelID + "|lmr"
			lmrLabel := feed.LMRUsername
			f.status.EnsureSession(lmrKey, lmrLabel, srv.ID, feed.ChannelID, "lmr")
			lmr := mrs1.NewClient(mrs1.SessionConfig{
				Host:      srv.Host,
				Port:      srv.Port,
				Username:  feed.LMRUsername,
				Password:  feed.LMRPassword,
				Agency:    srv.Agency,
				PinnedSPK: srv.SPKHex,
				NeedFloor: false,
				Label:     lmrLabel + "@" + srv.ID,
				Logger:    f.log,
			})
			lmr.Start()
			rt.sessions = append(rt.sessions, trackedSession{key: lmrKey, client: lmr})

			if feed.ZelloUsername != "" {
				zKey := srv.ID + "|" + feed.ChannelID + "|zello"
				zLabel := feed.ZelloUsername
				f.status.EnsureSession(zKey, zLabel, srv.ID, feed.ChannelID, "zello")
				z := mrs1.NewClient(mrs1.SessionConfig{
					Host:      srv.Host,
					Port:      srv.Port,
					Username:  feed.ZelloUsername,
					Password:  feed.ZelloPassword,
					Agency:    srv.Agency,
					Channel:   feed.ZelloMeshCh,
					ForceJoin: true,
					PinnedSPK: srv.SPKHex,
					NeedFloor: true,
					Label:     zLabel + "@" + srv.ID,
					Logger:    f.log,
				})
				z.Start()
				rt.sessions = append(rt.sessions, trackedSession{key: zKey, client: z})
			}
		}
	}

	// Session online poller + 1 Hz traffic waterfall samples.
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		traffic := time.NewTicker(time.Second)
		defer traffic.Stop()
		for {
			select {
			case <-f.stopCh:
				return
			case <-t.C:
				for _, rt := range runtimes {
					for _, s := range rt.sessions {
						f.status.SetOnline(s.key, s.client.Online())
					}
				}
			case <-traffic.C:
				f.status.TickTraffic()
			}
		}
	}()

	if f.cfg.InjectWAV != "" {
		err := f.runWAVInject(runtimes)
		f.Stop()
		f.wg.Wait()
		f.shutdown(runtimes)
		return err
	}

	// Live UDP capture per channel.
	for id, rt := range runtimes {
		id, rt := id, rt
		f.wg.Add(1)
		go func() {
			defer f.wg.Done()
			if err := f.runChannelUDP(id, rt); err != nil {
				f.log.Printf("channel %s stopped: %v", id, err)
			}
		}()
	}

	<-f.stopCh
	f.wg.Wait()
	f.shutdown(runtimes)
	return nil
}

// Stop requests shutdown.
func (f *Feeder) Stop() {
	select {
	case <-f.stopCh:
	default:
		close(f.stopCh)
	}
}

func (f *Feeder) shutdown(runtimes map[string]*channelRuntime) {
	for _, rt := range runtimes {
		for _, s := range rt.sessions {
			s.client.Stop()
		}
		_ = rt.enc.Close()
	}
}

func (f *Feeder) runChannelUDP(id string, rt *channelRuntime) error {
	r, err := audio.ListenUDPPCM(rt.def.PCMListen)
	if err != nil {
		return err
	}
	defer r.Close()
	f.log.Printf("channel %s listening for PCM on %s", id, rt.def.PCMListen)

	for {
		select {
		case <-f.stopCh:
			return nil
		default:
		}
		samples, err := r.ReadFloat(2 * time.Second)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return err
		}
		if len(samples) == 0 {
			continue
		}
		f.status.NotePCM(id, len(samples)*2)
		f.handleSamples(rt, samples)
	}
}

func (f *Feeder) runWAVInject(runtimes map[string]*channelRuntime) error {
	wav, err := audio.ReadWAVMono(f.cfg.InjectWAV)
	if err != nil {
		return err
	}
	id := f.cfg.InjectChannel
	if id == "" {
		id = f.cfg.Channels[0].ID
	}
	rt := runtimes[id]
	if rt == nil {
		return fmt.Errorf("inject_channel %q not found", id)
	}
	samples := audio.ResampleLinear(wav.Samples, wav.Rate, rt.def.PCMRate)
	f.log.Printf("injecting %s (%d samples @ %d Hz) into %s", f.cfg.InjectWAV, len(samples), rt.def.PCMRate, id)

	frame := rt.def.PCMRate / 50 // 20 ms at channel rate
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for i := 0; i < len(samples); {
		select {
		case <-f.stopCh:
			return nil
		case <-ticker.C:
			end := i + frame
			if end > len(samples) {
				end = len(samples)
			}
			f.handleSamples(rt, samples[i:end])
			i = end
		}
	}
	// Let hang expire.
	time.Sleep(f.cfg.Hang() + 200*time.Millisecond)
	f.handleSamples(rt, make([]float64, frame))
	return nil
}

func (f *Feeder) handleSamples(rt *channelRuntime, samples []float64) {
	res := rt.gate.Process(samples)
	f.status.SetTone(rt.def.ID, res.Open)
	if rt.mdc != nil && (res.Open || len(res.Transmit) > 0) {
		src := samples
		if len(res.Transmit) > 0 {
			src = res.Transmit
		}
		if unit := rt.mdc.Process(src); unit != "" {
			f.status.NoteUnitID(rt.def.ID, unit)
		}
	}
	if res.EndTalk {
		for _, s := range rt.sessions {
			s.client.EndTalk()
		}
	}
	if len(res.Transmit) == 0 {
		return
	}

	// Resample channel PCM rate -> Opus rate if needed.
	pcm := audio.ResampleLinear(res.Transmit, rt.def.PCMRate, f.cfg.OpusHz)
	rt.pending = append(rt.pending, pcm...)
	frame := rt.enc.FrameSamples()
	for len(rt.pending) >= frame {
		chunk := rt.pending[:frame]
		rt.pending = rt.pending[frame:]
		opus, err := rt.enc.Encode(chunk)
		if err != nil {
			f.log.Printf("opus encode %s: %v", rt.def.ID, err)
			continue
		}
		for _, s := range rt.sessions {
			if err := s.client.SendOpus(opus); err != nil {
				f.log.Printf("send %s: %v", s.client.Label(), err)
			}
		}
		f.status.NoteAudio(rt.def.ID)
	}
}
