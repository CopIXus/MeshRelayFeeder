package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
	"github.com/CopIXus/MeshRelayFeeder/internal/console"
	"github.com/CopIXus/MeshRelayFeeder/internal/feeder"
)

// version is set at link time: go build -ldflags "-X main.version=$(git describe --always --dirty)"
var version = "dev"

func main() {
	cfgPath := flag.String("config", "config.json", "path to config JSON")
	installDir := flag.String("install-dir", "/opt/meshrelay-feeder", "install directory for updates")
	rtlConf := flag.String("rtl-airband-conf", "/etc/rtl_airband/rtl_airband.conf", "rtl_airband config path")
	writeConfigs := flag.Bool("write-configs", false, "write rtl_airband.conf from config and exit")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	lg := log.New(os.Stdout, "", log.LstdFlags|log.Lmsgprefix)
	lg.SetPrefix("feeder ")
	lg.Printf("version %s", version)

	if *writeConfigs {
		if err := console.WriteRTLAirbandPresent(*rtlConf, cfg, nil); err != nil {
			log.Fatalf("write-configs: %v", err)
		}
		lg.Printf("wrote %s", *rtlConf)
		return
	}

	f := feeder.New(cfg, lg)
	ui := console.New(console.Options{
		ConfigPath:     *cfgPath,
		InstallDir:     *installDir,
		RTLAirbandPath: *rtlConf,
		Version:        version,
		Feeder:         f,
		Logger:         lg,
	})

	go func() {
		lg.Printf("console on http://%s", cfg.StatusListen)
		if err := http.ListenAndServe(cfg.StatusListen, ui.Handler()); err != nil {
			log.Fatalf("console server: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		lg.Printf("shutting down")
		f.Stop()
	}()

	abs, _ := filepath.Abs(*cfgPath)
	lg.Printf("config %s", abs)
	if err := f.Run(); err != nil {
		log.Fatalf("run: %v", err)
	}
}
