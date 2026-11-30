package tak

import (
	"bufio"
	"log"
	"net"
	"time"
)

// GeoListener accepts SDRTrunk GeoEventJsonExporter connections on :29500.
type GeoListener struct {
	Addr   string
	Client *Client
	Log    *log.Logger
	stop   chan struct{}
}

// Start listens until Stop.
func (g *GeoListener) Start() {
	if g.stop == nil {
		g.stop = make(chan struct{})
	}
	go g.loop()
}

// Stop closes the listener loop.
func (g *GeoListener) Stop() {
	select {
	case <-g.stop:
	default:
		close(g.stop)
	}
}

func (g *GeoListener) logf(f string, a ...any) {
	if g.Log != nil {
		g.Log.Printf("geo: "+f, a...)
	}
}

func (g *GeoListener) loop() {
	addr := g.Addr
	if addr == "" {
		addr = "127.0.0.1:29500"
	}
	for {
		select {
		case <-g.stop:
			return
		default:
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			g.logf("listen %s: %v", addr, err)
			time.Sleep(2 * time.Second)
			continue
		}
		g.logf("listening on %s for SDRTrunk GPS", addr)
		go func() {
			<-g.stop
			_ = ln.Close()
		}()
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case <-g.stop:
					return
				default:
					_ = ln.Close()
					break
				}
				break
			}
			g.logf("SDRTrunk geo connected from %s", conn.RemoteAddr())
			go g.handle(conn)
		}
	}
}

func (g *GeoListener) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReaderSize(conn, 64*1024)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		if g.Client != nil {
			g.Client.HandleGeoLine(line)
		}
	}
}
