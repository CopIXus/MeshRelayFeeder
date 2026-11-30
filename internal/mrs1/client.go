package mrs1

import (
	"bytes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	clientName       = "MeshRelayServerFeeder 1.0"
	helloPadLen      = 115
	heartbeatEvery   = 10 * time.Second
	helloTimeout     = 1500 * time.Millisecond
	authTimeout      = 3 * time.Second
	reconnectMin     = time.Second
	reconnectMax     = 30 * time.Second
	recvBufSize      = 65535
)

// SessionConfig is everything needed to sign in and stay connected.
type SessionConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	Agency   string
	Channel  int    // JOIN channel; 0 = do not JOIN (LMR gateway is forced by server)
	ForceJoin bool  // when true, JOIN even if Channel is 0
	PinnedSPK string // optional 64-hex server public key
	NeedFloor bool  // request floor before sending audio (Zello inject)
	Label     string
	Logger    *log.Logger
}

// Client is a long-lived MRS1 UDP session.
type Client struct {
	cfg SessionConfig
	log *log.Logger

	mu       sync.Mutex
	conn     *net.UDPConn
	server   *net.UDPAddr
	sid      uint32
	c2s      cipher.AEAD
	s2c      cipher.AEAD
	sendCtr  uint32
	recvMax  uint32
	recvMask uint64
	pinned   []byte
	online   atomic.Bool
	floorOn  atomic.Bool

	stopCh chan struct{}
	wg     sync.WaitGroup

	sentFrames    atomic.Uint64
	droppedFrames atomic.Uint64
	lastErrMu     sync.Mutex
	lastErr       string
}

// NewClient creates a disconnected client.
func NewClient(cfg SessionConfig) *Client {
	lg := cfg.Logger
	if lg == nil {
		lg = log.Default()
	}
	return &Client{cfg: cfg, log: lg, stopCh: make(chan struct{})}
}

// Online reports whether the secure session is established.
func (c *Client) Online() bool { return c.online.Load() }

// Sent returns Opus frames successfully sent.
func (c *Client) Sent() uint64 { return c.sentFrames.Load() }

// Dropped returns Opus frames dropped (offline or send failure).
func (c *Client) Dropped() uint64 { return c.droppedFrames.Load() }

// LastError returns the most recent client or send error.
func (c *Client) LastError() string {
	c.lastErrMu.Lock()
	defer c.lastErrMu.Unlock()
	return c.lastErr
}

func (c *Client) setLastError(msg string) {
	if msg == "" {
		return
	}
	c.lastErrMu.Lock()
	c.lastErr = msg
	c.lastErrMu.Unlock()
}

// Label returns the human label for status.
func (c *Client) Label() string {
	if c.cfg.Label != "" {
		return c.cfg.Label
	}
	return c.cfg.Username
}

// Start dials, signs in, and keeps the session alive until Stop.
func (c *Client) Start() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.run()
	}()
}

// Stop ends the session.
func (c *Client) Stop() {
	select {
	case <-c.stopCh:
	default:
		close(c.stopCh)
	}
	if c.Online() {
		_ = c.sendInner(LeavePacket())
	}
	c.mu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.mu.Unlock()
	c.wg.Wait()
	c.online.Store(false)
}

func (c *Client) run() {
	backoff := reconnectMin
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}
		established, err := c.connectOnce()
		c.online.Store(false)
		c.floorOn.Store(false)
		if err != nil {
			c.log.Printf("mrs1 %s: %v", c.Label(), err)
			c.setLastError(err.Error())
		}
		if established {
			backoff = reconnectMin
		}
		select {
		case <-c.stopCh:
			return
		case <-time.After(backoff):
		}
		if !established {
			backoff *= 2
			if backoff > reconnectMax {
				backoff = reconnectMax
			}
		}
	}
}

func (c *Client) connectOnce() (established bool, err error) {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", c.cfg.Host, c.cfg.Port))
	if err != nil {
		return false, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	c.conn = conn
	c.server = addr
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
		_ = conn.Close()
	}()

	if err := c.handshake(conn); err != nil {
		return false, err
	}
	established = true
	c.online.Store(true)

	if c.cfg.Channel > 0 || c.cfg.ForceJoin {
		ch := c.cfg.Channel
		if err := c.sendInner(JoinPacket(c.cfg.Username, ch)); err != nil {
			return established, err
		}
	}

	hb := time.NewTicker(heartbeatEvery)
	defer hb.Stop()

	errCh := make(chan error, 1)
	go func() {
		buf := make([]byte, recvBufSize)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(heartbeatEvery + 5*time.Second))
			n, err := conn.Read(buf)
			if err != nil {
				select {
				case <-c.stopCh:
					errCh <- nil
				default:
					errCh <- err
				}
				return
			}
			c.handleIncoming(buf[:n])
		}
	}()

	for {
		select {
		case <-c.stopCh:
			_ = c.sendInner(LeavePacket())
			return established, nil
		case err := <-errCh:
			if err == nil {
				return established, nil
			}
			return established, err
		case <-hb.C:
			if err := c.sendInner(HeartbeatPacket(c.cfg.Username)); err != nil {
				return established, err
			}
		}
	}
}

func (c *Client) handshake(conn *net.UDPConn) error {
	var pinned []byte
	if c.cfg.PinnedSPK != "" {
		b, err := hex.DecodeString(c.cfg.PinnedSPK)
		if err != nil || len(b) != 32 {
			return fmt.Errorf("invalid spk hex")
		}
		pinned = b
	} else if len(c.pinned) == 32 {
		pinned = c.pinned
	}

	curve := ecdh.X25519()
	eph, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	cNonce := make([]byte, 16)
	if _, err := rand.Read(cNonce); err != nil {
		return err
	}

	var cookie []byte
	var rep []byte
	for attempt := 0; attempt < 3; attempt++ {
		hello := make([]byte, 0, helloPadLen)
		hello = append(hello, PacketTypeSecHello, secVersion)
		hello = append(hello, eph.PublicKey().Bytes()...)
		hello = append(hello, cNonce...)
		if len(cookie) == 16 {
			hello = append(hello, cookie...)
		} else {
			hello = append(hello, make([]byte, 16)...)
		}
		if len(hello) < helloPadLen {
			hello = append(hello, make([]byte, helloPadLen-len(hello))...)
		}
		if _, err := conn.Write(hello); err != nil {
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(helloTimeout))
		buf := make([]byte, 512)
		n, err := conn.Read(buf)
		if err != nil {
			continue
		}
		pkt := buf[:n]
		if len(pkt) >= 18 && pkt[0] == PacketTypeSecRetry && pkt[1] == secVersion {
			cookie = append([]byte(nil), pkt[2:18]...)
			continue
		}
		if len(pkt) == 115 && pkt[0] == PacketTypeSecHelloReply && pkt[1] == secVersion {
			rep = append([]byte(nil), pkt...)
			break
		}
	}
	if rep == nil {
		return fmt.Errorf("no MRS1 hello reply from %s:%d", c.cfg.Host, c.cfg.Port)
	}

	slot := rep[2]
	eS := rep[3:35]
	S := rep[35:67]
	sNonce := rep[67:83]
	tag := rep[83:115]
	if pinned != nil && !bytes.Equal(pinned, S) {
		return fmt.Errorf("server public key does not match pinned spk")
	}

	sPub, err := curve.NewPublicKey(S)
	if err != nil {
		return err
	}
	ePub, err := curve.NewPublicKey(eS)
	if err != nil {
		return err
	}
	dhEE, err := eph.ECDH(ePub)
	if err != nil {
		return err
	}
	dhES, err := eph.ECDH(sPub)
	if err != nil {
		return err
	}
	th1 := Hash([]byte("MRS1-th1"), eph.PublicKey().Bytes(), cNonce, eS, S, sNonce)
	prk := Extract(append(dhEE, dhES...))
	tagKey := Expand(prk, "MRS1 hs tag", th1[:])
	if !hmacEqual(tag, HMACSHA256(tagKey, th1[:])) {
		return fmt.Errorf("hello tag verify failed")
	}

	v := DeriveVerifier(HashPassword(c.cfg.Password), S, c.cfg.Username)
	am := Hash([]byte("MRS1-auth"), th1[:], []byte(c.cfg.Username))
	proof := ClientProof(v, am[:])

	var plain []byte
	plain = PutStr(plain, c.cfg.Username)
	plain = PutStr(plain, c.cfg.Agency)
	plain = append(plain, 0) // flags
	plain = append(plain, proof...)
	plain = PutStr(plain, clientName)

	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	hsC2S := AEAD(Expand(prk, "MRS1 hs c2s", th1[:]))
	ct := hsC2S.Seal(nil, nonce, plain, th1[:])

	auth := make([]byte, 0, 3+32+16+12+len(ct))
	auth = append(auth, PacketTypeSecAuth, secVersion, slot)
	auth = append(auth, eph.PublicKey().Bytes()...)
	auth = append(auth, cNonce...)
	auth = append(auth, nonce...)
	auth = append(auth, ct...)
	if _, err := conn.Write(auth); err != nil {
		return err
	}

	_ = conn.SetReadDeadline(time.Now().Add(authTimeout))
	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		return fmt.Errorf("auth reply: %w", err)
	}
	ar := buf[:n]
	if len(ar) < 2+12+16 || ar[0] != PacketTypeSecAuthReply || ar[1] != secVersion {
		return fmt.Errorf("bad auth reply")
	}
	ctHash := sha256.Sum256(ct)
	th3 := Hash([]byte("MRS1-th3"), th1[:], nonce, ctHash[:])
	hsS2C := AEAD(Expand(prk, "MRS1 hs s2c", th1[:]))
	body, err := hsS2C.Open(nil, ar[2:14], ar[14:], th3[:])
	if err != nil {
		return fmt.Errorf("auth reply decrypt: %w", err)
	}
	if len(body) < 39 {
		return fmt.Errorf("auth reply too short")
	}
	status := body[0]
	ml := int(binary.BigEndian.Uint16(body[37:39]))
	if 39+ml > len(body) {
		return fmt.Errorf("auth reply message truncated")
	}
	msg := string(body[39 : 39+ml])
	if status != 1 {
		return fmt.Errorf("sign-in refused: %s", msg)
	}
	if !hmacEqual(body[5:37], ServerSignature(v, am[:])) {
		return fmt.Errorf("server signature verify failed")
	}

	sid := binary.BigEndian.Uint32(body[1:5])
	c2s := AEAD(Expand(prk, "MRS1 data c2s", th3[:]))
	s2c := AEAD(Expand(prk, "MRS1 data s2c", th3[:]))

	c.mu.Lock()
	c.sid = sid
	c.c2s = c2s
	c.s2c = s2c
	c.sendCtr = 0
	c.recvMax = 0
	c.recvMask = 0
	c.pinned = append([]byte(nil), S...)
	c.mu.Unlock()

	c.log.Printf("mrs1 %s: signed in to %s agency=%s", c.Label(), c.cfg.Host, c.cfg.Agency)
	return nil
}

func (c *Client) handleIncoming(pkt []byte) {
	if len(pkt) == 0 || pkt[0] != PacketTypeSecData {
		return // drop plaintext / forge
	}
	c.mu.Lock()
	s2c := c.s2c
	sid := c.sid
	c.mu.Unlock()
	if s2c == nil {
		return
	}
	inner, ctr, err := OpenData(s2c, sid, pkt)
	if err != nil || len(inner) == 0 {
		return
	}
	if !c.acceptCounter(ctr) {
		return
	}
	// Drop inbound audio; this feeder never keys a transmitter.
	_ = inner
}

func (c *Client) acceptCounter(ctr uint32) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctr == 0 {
		return false
	}
	if c.recvMax == 0 {
		c.recvMax = ctr
		c.recvMask = 1
		return true
	}
	if ctr > c.recvMax {
		shift := ctr - c.recvMax
		if shift >= 64 {
			c.recvMask = 1
		} else {
			c.recvMask = (c.recvMask << shift) | 1
		}
		c.recvMax = ctr
		return true
	}
	delta := c.recvMax - ctr
	if delta >= 64 {
		return false
	}
	bit := uint64(1) << delta
	if c.recvMask&bit != 0 {
		return false
	}
	c.recvMask |= bit
	return true
}

func (c *Client) sendInner(inner []byte) error {
	c.mu.Lock()
	conn := c.conn
	aead := c.c2s
	if conn == nil || aead == nil {
		c.mu.Unlock()
		return io.ErrClosedPipe
	}
	c.sendCtr++
	ctr := c.sendCtr
	sid := c.sid
	pkt := SealData(aead, sid, ctr, inner)
	c.mu.Unlock()
	_, err := conn.Write(pkt)
	return err
}

// SendOpus sends one Opus frame. When NeedFloor is set, requests the floor first.
func (c *Client) SendOpus(opus []byte) error {
	if len(opus) == 0 {
		return nil
	}
	if !c.Online() {
		c.droppedFrames.Add(1)
		return nil
	}
	if c.cfg.NeedFloor && !c.floorOn.Load() {
		pri := uint8(1)
		if err := c.sendInner(FloorRequestPacket(c.cfg.Channel, c.cfg.Username, pri)); err != nil {
			c.droppedFrames.Add(1)
			c.setLastError(err.Error())
			return err
		}
		c.floorOn.Store(true)
	}
	if err := c.sendInner(OpusAudioPacket(c.cfg.Username, opus)); err != nil {
		c.droppedFrames.Add(1)
		c.setLastError(err.Error())
		return err
	}
	c.sentFrames.Add(1)
	return nil
}

// EndTalk marks the end of a transmission (releases local floor state; server dead-man frees the floor).
func (c *Client) EndTalk() {
	c.floorOn.Store(false)
}

func hmacEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
