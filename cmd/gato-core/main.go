// Package main ejecuta gato-core, el daemon sin ventana de Gato Cero en Windows 11.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gato-cero-go/internal/core"
	"gato-cero-go/internal/ipc"
	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
	"gato-cero-go/internal/store"
	"gato-cero-go/internal/updater"
)

func main() {
	cfg := core.DefaultConfig()
	var watchCara string
	var noWatchCara bool
	var caraArgs []string
	var localAppsCSV string
	var ingestPort uint
	var sealToken string
	var saveStation bool
	var noAutoUpdate bool

	flags := flag.NewFlagSet("gato-core", flag.ContinueOnError)
	flags.StringVar(&cfg.PipeName, "pipe", cfg.PipeName, "Windows Named Pipe path")
	flags.StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "Data directory")
	flags.StringVar(&cfg.WorkerURL, "worker-url", cfg.WorkerURL, "Cloudflare Worker base URL")
	flags.StringVar(&cfg.NodeID, "node-id", cfg.NodeID, "Station node ID")
	flags.Uint64Var(&cfg.PollIntervalMs, "poll-ms", cfg.PollIntervalMs, "Control Plane poll interval in ms")
	flags.StringVar(&cfg.TokenOverride, "token", cfg.TokenOverride, "DPAPI token override")
	flags.StringVar(&sealToken, "seal-token", "", "Seal station token into DPAPI and save station.json, then exit")
	flags.BoolVar(&saveStation, "save-station", false, "Save station.json (node-id, worker-url), then exit")
	flags.BoolVar(&noAutoUpdate, "no-autoupdate", false, "Disable automatic updates")
	flags.StringVar(&watchCara, "watch-cara", "", "Supervise and auto-relaunch gato-cara.exe")
	flags.BoolVar(&noWatchCara, "no-watch-cara", false, "Disable gato-cara supervision")
	flags.BoolVar(&cfg.IgnorePeakHoursDemo, "ignore-peak-hours", cfg.IgnorePeakHoursDemo, "Deliver notices immediately during peak hours")
	flags.StringVar(&localAppsCSV, "local-apps", "", "Initial local apps CSV (pedidosya,rappi,indrive,alexa)")
	flags.UintVar(&ingestPort, "local-ingest-port", uint(cfg.LocalIngestPort), "Optional 127.0.0.1 Bearer-auth HTTP ingest port")
	flags.Func("cara-arg", "Argument forwarded to supervised gato-cara process (repeatable)", func(val string) error {
		caraArgs = append(caraArgs, val)
		return nil
	})

	flags.Usage = func() {
		fmt.Fprintf(os.Stderr, "gato-core %s — Headless Windows watchdog daemon for Gato Cero\n\n", proto.DefaultAgentVersion)
		fmt.Fprintf(os.Stderr, "OPTIONS:\n")
		flags.PrintDefaults()
	}

	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(flags.Args()) > 0 {
		fmt.Fprintf(os.Stderr, "error: unknown argument: %s\n", flags.Args()[0])
		os.Exit(1)
	}

	if sealToken != "" || saveStation {
		if sealToken != "" {
			if err := store.NewTokenStore(cfg.DataDir).SaveToken(sealToken); err != nil {
				fmt.Fprintf(os.Stderr, "error: failed to seal station token: %v\n", err)
				os.Exit(1)
			}
		}
		if err := store.SaveStationConfig(cfg.DataDir, store.StationConfig{
			NodeID:    cfg.NodeID,
			WorkerURL: cfg.WorkerURL,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "error: failed to save station config: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("SEAL STATION: OK")
		return
	}

	if cfg.PollIntervalMs < 100 || cfg.PollIntervalMs > 300000 {
		fmt.Fprintf(os.Stderr, "error: --poll-ms must be between 100 and 300000\n")
		os.Exit(1)
	}
	if ingestPort > 65535 {
		fmt.Fprintf(os.Stderr, "error: --local-ingest-port must be <= 65535\n")
		os.Exit(1)
	}
	cfg.LocalIngestPort = uint16(ingestPort) //nolint:gosec // G115: verificado <= 65535

	if localAppsCSV != "" {
		cfg.LocalApps = core.ParseLocalAppsCSV(localAppsCSV)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	svc, err := core.Open(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fatal: failed to initialize service: %v\n", err)
		os.Exit(1)
	}

	ipcSrv, err := ipc.StartServer(cfg.PipeName, svc.HandleIPC)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fatal: failed to bind Named Pipe '%s': %v\n", cfg.PipeName, err)
		os.Exit(1)
	}
	clearShutdownSentinel(cfg.DataDir)
	stopSentinel := startShutdownWatcher(ctx, cfg.DataDir, shutdownPollInterval, cancel)

	var localIngest *reporter.LocalIngestServer
	if cfg.LocalIngestPort > 0 {
		token := svc.LocalIngestToken()
		localIngest, err = reporter.StartLocalIngestServer(cfg.LocalIngestPort, token, svc)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to bind loopback ingest 127.0.0.1:%d: %v\n", cfg.LocalIngestPort, err)
		} else {
			fmt.Fprintf(os.Stderr, "[gato-core] loopback HTTP ingest active at http://%s\n", localIngest.Addr())
		}
	}

	svc.AnnounceAppliedUpdate()
	bgStop := svc.StartBackgroundLoop(ctx)
	updStop := startAutoUpdate(ctx, svc, cfg.DataDir, noAutoUpdate)

	var watchdog *probes.Watchdog
	if !noWatchCara && watchCara != "" {
		env := append(os.Environ(),
			"GATO_PIPE_NAME="+cfg.PipeName,
			"GATO_NODE_ID="+cfg.NodeID,
			"GATO_WORKER_URL="+cfg.WorkerURL,
			"GATO_DATA_DIR="+cfg.DataDir,
		)
		if cfg.LocalIngestPort > 0 {
			env = append(env,
				"GATO_LOCAL_INGEST_PORT="+strconv.FormatUint(uint64(cfg.LocalIngestPort), 10),
				"GATO_LOCAL_INGEST_TOKEN="+svc.LocalIngestToken(),
			)
		}

		wdCfg := probes.WatchdogConfig{
			Program:       watchCara,
			Args:          caraArgs,
			Env:           env,
			StableResetMs: probes.WatchdogStableResetMs,
			BackoffMs:     probes.DefaultWatchdogBackoffMs(),
		}
		watchdog = probes.StartWatchdog(ctx, wdCfg, &probes.OSProcessStarter{}, probes.SystemClock{}, nil)
	}

	fmt.Fprintf(os.Stderr, "[gato-core] ready pid=%d node=%s pipe=%s worker=%s data_dir=%s\n",
		os.Getpid(), cfg.NodeID, cfg.PipeName, cfg.WorkerURL, filepath.Base(cfg.DataDir))

	<-ctx.Done()
	stopSentinel()
	updStop()
	bgStop()
	if watchdog != nil {
		watchdog.Stop()
	}
	if localIngest != nil {
		_ = localIngest.Close()
	}
	_ = ipcSrv.Close()
}

// startAutoUpdate arma la actualización automática (no corre en compilaciones locales).
func startAutoUpdate(ctx context.Context, svc *core.CoreService, dataDir string, disabled bool) (stop func()) {
	if disabled || proto.DefaultAgentVersion == proto.DevAgentVersion {
		return func() {}
	}
	pub, err := updater.ReleasePublicKey()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: autoupdate off: %v\n", err)
		return func() {}
	}
	chk := &updater.Checker{
		HTTP:           &http.Client{Timeout: 10 * time.Minute},
		ManifestURL:    updater.DefaultManifestURL,
		PublicKey:      pub,
		CurrentVersion: proto.DefaultAgentVersion,
		UpdatesDir:     core.UpdatesDir(dataDir),
		MaxBytes:       updater.MaxInstallerBytes,
	}
	// 7/12: la caja del local se apaga de noche; el primer arranque del día abre una ventana corta de instalación.
	if svc.OpenStartupInstallWindow(time.Now().Format("2006-01-02"), core.StartupInstallWindow) {
		fmt.Fprintf(os.Stderr, "[gato-core] primer arranque del día: puede instalar una versión nueva en los próximos %s\n", core.StartupInstallWindow)
	}
	return svc.StartAutoUpdateLoop(ctx, chk, updater.ProcessLauncher{}, time.After)
}

const (
	shutdownSentinelName = "shutdown.req"
	shutdownPollInterval = 150 * time.Millisecond
)

func shutdownSentinelPath(dataDir string) string {
	return filepath.Join(dataDir, shutdownSentinelName)
}

// clearShutdownSentinel elimina cualquier centinela viejo al arrancar para no cerrar el core de entrada.
func clearShutdownSentinel(dataDir string) {
	if strings.TrimSpace(dataDir) == "" {
		return
	}
	_ = os.Remove(shutdownSentinelPath(dataDir))
}

// startShutdownWatcher vigila el archivo centinela en dataDir; al detectarlo lo borra
// (confirmando a gato-cara el cierre ordenado) y dispara onTrigger para cancelar ctx.
func startShutdownWatcher(ctx context.Context, dataDir string, interval time.Duration, onTrigger func()) func() {
	if strings.TrimSpace(dataDir) == "" {
		return func() {}
	}
	if interval <= 0 {
		interval = shutdownPollInterval
	}
	path := shutdownSentinelPath(dataDir)
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				if _, err := os.Stat(path); err == nil {
					if rmErr := os.Remove(path); rmErr != nil && !os.IsNotExist(rmErr) {
						continue
					}
					if onTrigger != nil {
						onTrigger()
					}
					return
				}
			}
		}
	}()
	return func() {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
		<-doneCh
	}
}
