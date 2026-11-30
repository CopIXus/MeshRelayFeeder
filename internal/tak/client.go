package tak

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

const (
	certBackoff     = 5 * time.Minute
	keepalivePeriod = 30 * time.Second
	readStretch     = 120 * time.Second
)

// Config is TAK streaming settings (client cert required for v1).
type Config struct {
	Enabled    bool     `json:"enabled"`
	Host       string   `json:"host"`
	Port       int      `json:"port"` // CoT TLS, typically 8089
	CertFile   string   `json:"cert_file,omitempty"`
	KeyFile    string   `json:"key_file,omitempty"`
	CAFile     string   `json:"ca_file,omitempty"`
	Insecure   bool     `json:"insecure_skip_verify,omitempty"`
	Allowlist  []string `json:"allowlist"` // radio IDs; empty = drop all GPS (safe default)
	Callsign   string   `json:"callsign,omitempty"`
	SystemID   string   `json:"system_id,omitempty"`
}

// Client maintains a TLS CoT stream and filters by allowlist.
type Client struct {
	cfg Config
	log *log.Logger

	mu     sync.Mutex
	conn   net.Conn
	online bool
	sent   uint64
	detail string
	allow  map[string]bool
}

// NewClient builds a TAK client.
func NewClient(cfg Config, lg *log.Logger) *Client {
	if lg == nil {
		lg = log.Default()
	}
	c := &Client{cfg: cfg, log: lg, allow: map[string]bool{}}
	for _, id := range cfg.Allowlist {
		if id != "" {
			c.allow[id] = true
		}
	}
	return c
}

// Status is console-facing.
type Status struct {
	Enabled bool   `json:"enabled"`
	Online  bool   `json:"online"`
	Host    string `json:"host,omitempty"`
	Sent    uint64 `json:"sent"`
	Detail  string `json:"detail,omitempty"`
	AllowN  int    `json:"allowlist_count"`
}

// Snapshot returns link state.
func (c *Client) Snapshot() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{
		Enabled: c.cfg.Enabled,
		Online:  c.online,
		Host:    c.cfg.Host,
		Sent:    c.sent,
		Detail:  c.detail,
		AllowN:  len(c.allow),
	}
}

// Start reconnect loop.
func (c *Client) Start() {
	if !c.cfg.Enabled || c.cfg.Host == "" {
		c.mu.Lock()
		c.detail = "disabled"
		c.mu.Unlock()
		return
	}
	go c.loop()
}

// Stop closes the connection.
func (c *Client) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.online = false
}

func (c *Client) loop() {
	backoff := time.Second
	certWarned := false
	for {
		if c.certsMissing() {
			if !certWarned {
				c.mu.Lock()
				c.detail = "client cert missing — enroll via POST /api/tak/enroll, import P12, or place cert.pem, key.pem, and ca.pem on disk"
				c.online = false
				c.mu.Unlock()
				certWarned = true
			}
			time.Sleep(certBackoff)
			continue
		}
		certWarned = false
		err := c.dial()
		if err != nil {
			c.mu.Lock()
			c.detail = err.Error()
			c.online = false
			c.mu.Unlock()
			c.log.Printf("tak: %v", err)
			sleep := backoff
			if c.certsMissing() {
				sleep = certBackoff
			}
			time.Sleep(sleep)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		c.serve()
	}
}

func (c *Client) certsMissing() bool {
	for _, p := range []string{c.cfg.CertFile, c.cfg.KeyFile} {
		if p == "" {
			return true
		}
		if _, err := os.Stat(p); err != nil {
			return true
		}
	}
	return false
}

func (c *Client) dial() error {
	port := c.cfg.Port
	if port == 0 {
		port = 8089
	}
	if c.certsMissing() {
		return fmt.Errorf("client cert files missing (cert_file=%q key_file=%q)", c.cfg.CertFile, c.cfg.KeyFile)
	}
	cert, err := tls.LoadX509KeyPair(c.cfg.CertFile, c.cfg.KeyFile)
	if err != nil {
		return fmt.Errorf("load client cert %q/%q: %w — check enrollment or P12 import", c.cfg.CertFile, c.cfg.KeyFile, err)
	}
	tlsCfg := &tls.Config{
		Certificates:       []tls.Certificate{cert},
		InsecureSkipVerify: c.cfg.Insecure,
		MinVersion:         tls.VersionTLS12,
	}
	if c.cfg.CAFile != "" {
		pem, err := os.ReadFile(c.cfg.CAFile)
		if err != nil {
			return err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return fmt.Errorf("no CA certs in %s", c.cfg.CAFile)
		}
		tlsCfg.RootCAs = pool
		tlsCfg.InsecureSkipVerify = false
	}
	addr := fmt.Sprintf("%s:%d", c.cfg.Host, port)
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, tlsCfg)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	c.mu.Lock()
	c.conn = conn
	c.online = true
	c.detail = "connected"
	c.mu.Unlock()
	c.log.Printf("tak: connected to %s", addr)
	return nil
}

func (c *Client) serve() {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	buf := make([]byte, 4096)
	nextKeepalive := time.Now().Add(keepalivePeriod)
	for {
		d := time.Until(nextKeepalive)
		if d <= 0 {
			if err := c.sendKeepalive(conn); err != nil {
				c.log.Printf("tak: keepalive: %v", err)
				c.disconnect(conn)
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(readStretch))
			nextKeepalive = time.Now().Add(keepalivePeriod)
			d = keepalivePeriod
		}
		_ = conn.SetReadDeadline(time.Now().Add(minDuration(d, readStretch)))
		_, err := conn.Read(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if err != io.EOF {
				c.log.Printf("tak: read: %v", err)
			}
			c.disconnect(conn)
			return
		}
	}
}

func (c *Client) sendKeepalive(conn net.Conn) error {
	uid := fmt.Sprintf("MeshRelayFeeder-%s-ping", c.cfg.SystemID)
	if uid == "MeshRelayFeeder--ping" {
		uid = "MeshRelayFeeder-ping"
	}
	xml := BuildHeartbeatCoT(uid)
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := io.WriteString(conn, xml)
	return err
}

func (c *Client) disconnect(conn net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == conn {
		_ = conn.Close()
		c.conn = nil
		c.online = false
		c.detail = "disconnected"
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

// PublishLocation sends CoT if radio_id is allowlisted.
func (c *Client) PublishLocation(loc Location) error {
	if !c.cfg.Enabled {
		return nil
	}
	if len(c.allow) == 0 || !c.allow[loc.RadioID] {
		return nil // safe default: no GPS until allowlisted
	}
	if loc.SystemID == "" {
		loc.SystemID = c.cfg.SystemID
	}
	if loc.Callsign == "" && c.cfg.Callsign != "" {
		loc.Callsign = c.cfg.Callsign + "-" + loc.RadioID
	}
	xml := BuildDetectionCoT(loc)
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("tak offline")
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, xml); err != nil {
		return err
	}
	c.mu.Lock()
	c.sent++
	c.mu.Unlock()
	return nil
}

// GeoFrame is sdr2tak.location.v1 from SDRTrunk.
type GeoFrame struct {
	Schema     string  `json:"schema"`
	RadioID    string  `json:"radio_id"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	AltitudeM  float64 `json:"altitude_m"`
	ObservedAt string  `json:"observed_at"`
	SystemID   string  `json:"system_id"`
	Callsign   string  `json:"source_alias"`
}

// HandleGeoLine parses one NDJSON geo line and publishes if allowed.
func (c *Client) HandleGeoLine(line []byte) {
	var fr GeoFrame
	if err := json.Unmarshal(line, &fr); err != nil {
		return
	}
	if fr.Schema != "" && fr.Schema != "sdr2tak.location.v1" {
		return
	}
	if fr.RadioID == "" || fr.Latitude == 0 && fr.Longitude == 0 {
		return
	}
	t, _ := time.Parse(time.RFC3339Nano, fr.ObservedAt)
	_ = c.PublishLocation(Location{
		RadioID:    fr.RadioID,
		Callsign:   fr.Callsign,
		Lat:        fr.Latitude,
		Lon:        fr.Longitude,
		AltitudeM:  fr.AltitudeM,
		ObservedAt: t,
		SystemID:   fr.SystemID,
	})
}
