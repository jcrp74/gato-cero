//go:build windows

package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"gato-cero-go/internal/cara"
	"gato-cero-go/internal/store"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	defaultPipe := os.Getenv("GATO_PIPE_NAME")
	if defaultPipe == "" {
		defaultPipe = `\\.\pipe\gato-cero-core`
	}
	envDemo := os.Getenv("GATO_DEMO") == "1" || os.Getenv("GATO_DEMO") == "true"

	// ── CLI flags ──────────────────────────────────────────────────────────────
	demo := flag.Bool("demo", envDemo, "Enable demo mode")
	noDemo := flag.Bool("no-demo", false, "Disable demo mode")
	openCard := flag.Bool("open-card", false, "Open the card window on start")
	standalone := flag.Bool("standalone", false, "Run standalone (no IPC to gato-core)")
	mascot := flag.Bool("mascot", false, "Start in desktop mascot mode")
	skipWizard := flag.Bool("skip-wizard", false, "Skip the onboarding wizard")
	pipe := flag.String("pipe", defaultPipe, "Named pipe path for IPC")
	dataDir := flag.String("data-dir", os.Getenv("GATO_DATA_DIR"), "Data directory (default: %LOCALAPPDATA%/GatoCero)")
	exitAfterMs := flag.Int64("exit-after-ms", 0, "Auto-exit after N milliseconds (0 = never)")
	help := flag.Bool("help", false, "Show this help message")
	flag.Parse()

	if *help {
		flag.PrintDefaults()
		return
	}

	if *exitAfterMs > 0 {
		*skipWizard = true
	}
	demoMode := *demo && !*noDemo

	// ── Controller ─────────────────────────────────────────────────────────────
	cfg := cara.ControllerConfig{
		PipeName:    *pipe,
		DataDir:     *dataDir,
		Standalone:  *standalone,
		DemoMode:    demoMode,
		StartMascot: *mascot,
		SkipWizard:  *skipWizard,
	}
	ctrl, err := cara.NewController(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gato-cara: %v\n", err)
		os.Exit(1)
	}

	initialView := ctrl.GetViewModel()

	// 7/12: si esta cara la lanzó gato-core (variable GATO_PIPE_NAME) y el núcleo deja de contestar, la cara lo relanza
	// (internal/cara/revive.go). Nunca en modo autónomo ni demo.
	var reviver *cara.CoreReviver
	if os.Getenv("GATO_PIPE_NAME") != "" && !*standalone && !demoMode && *exitAfterMs == 0 {
		rd := *dataDir
		if rd == "" {
			rd = store.DefaultDataDir()
		}
		reviver = cara.NewCoreReviver(rd)
	}

	// ── Positions (NO app.Screen calls — #6592) ───────────────────────────────
	cx, cy := cara.WorkAreaBottomRight(cara.CornerWidth, cara.CornerHeight, 16)
	if initialView.HasCustomCorner {
		// Una posición guardada fuera de las pantallas actuales (otra escala, pantalla quitada) vuelve a la esquina.
		cx, cy, _ = cara.RestoreSavedPosition(initialView.CornerX, initialView.CornerY, cara.CornerWidth, cara.CornerHeight, 16)
	}
	kx, ky := cara.WorkAreaBottomRight(cara.CardWidth, cara.CardHeight, 24)

	// ── Wails app ──────────────────────────────────────────────────────────────
	faviconPNG := ctrl.TrayIconPNG()
	app := application.New(application.Options{
		Name:        "Gato Cero",
		Description: "Cazabugs determinista y soporte en tiempo real",
		Icon:        faviconPNG,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(bundledFrontendAssets()),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/wails/custom.js":
						w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
						w.Header().Set("Cache-Control", "no-store")
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte("/* gato-cara desktop runtime */\n"))
						return
					case "/favicon.ico":
						w.Header().Set("Content-Type", "image/png")
						w.Header().Set("Cache-Control", "public, max-age=86400")
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write(faviconPNG)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
	})

	// ── Windows (exactly 2, per WAILS_V3_RULES.md) ────────────────────────────
	cornerWin := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "corner",
		Title:                      "Gato Cero Esquina",
		URL:                        "/?view=corner",
		Width:                      cara.CornerWidth,
		Height:                     cara.CornerHeight,
		Frameless:                  true,
		AlwaysOnTop:                true,
		DisableResize:              true,
		DefaultContextMenuDisabled: true,
		// Transparent, no Translucent: Translucent pide a Windows un fondo de vidrio
		// (en Windows 10, ACCENT_ENABLE_BLURBEHIND; en 11, Mica/Acrylic) y la casita
		// «Invisible» se veía como un mosaico opaco. Transparent no pone fondo y la ventana
		// sigue recibiendo sus clics (dejarlos pasar está prohibido en WAILS_V3_RULES.md).
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		InitialPosition:  application.WindowXY,
		X:                cx,
		Y:                cy,
		Hidden:           initialView.PresenceMode != "desktop_mascot",
		Windows: application.WindowsWindow{
			HiddenOnTaskbar:                   true,
			DisableFramelessWindowDecorations: true,
		},
	})

	cardWin := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "card",
		Title:                      "Gato Cero",
		URL:                        "/?view=card",
		Width:                      cara.CardWidth,
		Height:                     cara.CardHeight,
		Frameless:                  true,
		DisableResize:              true,
		DefaultContextMenuDisabled: true,
		BackgroundType:             application.BackgroundTypeTranslucent,
		BackgroundColour:           application.NewRGBA(0, 0, 0, 0),
		InitialPosition:            application.WindowXY,
		X:                          kx,
		Y:                          ky,
		Hidden:                     !*openCard && initialView.WizardCompleted,
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
		},
	})

	// ── Service ────────────────────────────────────────────────────────────────
	syncVisibility := func(vm cara.ViewModel) {
		if vm.PresenceMode == "desktop_mascot" {
			cornerWin.Show()
		} else {
			cornerWin.Hide()
		}
	}

	svc := NewCaraService(ctrl, app, cornerWin, cardWin, syncVisibility)
	app.RegisterService(application.NewService(svc))

	// ── System tray ────────────────────────────────────────────────────────────
	tray := app.SystemTray.New()
	tray.SetIcon(ctrl.TrayIconPNG())
	tray.SetTooltip(fmt.Sprintf("Gato Cero · %s", initialView.HeadlineEs))

	// Left-click toggles the card window
	tray.OnClick(func() {
		svc.ToggleCard()
	})

	// Context menu (curated from tray.rs — NO "quit gato-core" option)
	menu := app.NewMenu()

	menu.Add("Abrir Gato Cero").OnClick(func(_ *application.Context) {
		svc.OpenCard()
	})

	menu.AddSeparator()

	modeLabel := "Cambiar a Mascota activa"
	if initialView.PresenceMode == "desktop_mascot" {
		modeLabel = "Cambiar a Solo bandeja"
	}
	modeItem := menu.Add(modeLabel)
	modeItem.OnClick(func(_ *application.Context) {
		cur := ctrl.GetViewModel()
		newMode := "desktop_mascot"
		if cur.PresenceMode == "desktop_mascot" {
			newMode = "tray_only"
		}
		svc.UpdateStyle(cara.StyleInput{
			CatName:          cur.CatName,
			PresenceMode:     newMode,
			Coat:             cur.Coat,
			Collar:           cur.Collar,
			HouseShape:       cur.HouseShape,
			CatSize:          cur.CatSize,
			PanelMask:        cur.PanelMask,
			Theme:            cur.Theme,
			SoundEnabled:     cur.SoundEnabled,
			PeakHoursRespect: cur.PeakHoursRespect,
		})
	})

	storeClosedItem := menu.AddCheckbox("Hoy cerré la tienda", initialView.StoreClosedToday)
	storeClosedItem.OnClick(func(_ *application.Context) {
		cur := ctrl.GetViewModel()
		svc.ToggleStoreClosed(!cur.StoreClosedToday)
	})

	menu.Add("Restaurar posición por defecto").OnClick(func(_ *application.Context) {
		svc.ResetPositions()
	})

	menu.AddSeparator()

	menu.Add("Acerca de").OnClick(func(_ *application.Context) {
		svc.OpenCard()
	})

	menu.AddSeparator()

	menu.Add("Salir de Gato Cero").OnClick(func(_ *application.Context) {
		dlg := app.Dialog.Question().
			SetTitle("Salir de Gato Cero").
			SetMessage("¿Cerrar Gato Cero y detener el vigilante en segundo plano?")
		cancelBtn := dlg.AddButton("Cancelar")
		quitBtn := dlg.AddButton("Salir")
		quitBtn.OnClick(func() {
			if reviver != nil {
				reviver.Disable() // la persona cierra Gato Cero a propósito: no relanzar el núcleo
			}
			var notifyCore func() error
			if !*standalone {
				notifyCore = func() error {
					return requestCoreShutdown(*dataDir, shutdownConfirmWait, shutdownPollStep)
				}
			}
			runTrayExit(
				func() bool { return true },
				notifyCore,
				app.Quit,
				func(msg string) {
					app.Dialog.Warning().
						SetTitle("No se pudo cerrar Gato Cero").
						SetMessage(msg).
						Show()
				},
			)
		})
		dlg.SetDefaultButton(cancelBtn)
		dlg.SetCancelButton(cancelBtn)
		dlg.Show()
	})

	tray.SetMenu(menu)

	// ── Sync goroutine (900 ms tick) ──────────────────────────────────────────
	ctx := app.Context()
	stopSync := make(chan struct{})

	go func() {
		ticker := time.NewTicker(900 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopSync:
				return
			case <-ticker.C:
				vm := ctrl.Sync()
				if reviver != nil {
					switch reviver.Observe(time.Now(), ctrl.Connected()) {
					case cara.ReviveLaunch:
						if err := launchCore(); err != nil {
							reviver.LaunchFailed()
							fmt.Fprintf(os.Stderr, "gato-cara: no se pudo relanzar gato-core: %v\n", err)
						} else {
							fmt.Fprintln(os.Stderr, "gato-cara: gato-core no contestaba; lo relancé")
						}
					case cara.ReviveQuit:
						app.Quit() // el núcleo nuevo ya abrió su propia cara
						return
					}
				}

				// Update tray icon & tooltip
				tray.SetIcon(ctrl.TrayIconPNG())
				tray.SetTooltip(fmt.Sprintf("Gato Cero · %s", vm.HeadlineEs))

				// Update corner visibility based on presence mode
				syncVisibility(vm)

				// Emit pulse events (< 4 KB, #6608 / #6619)
				cornerPulse, cardPulse := ctrl.BuildPulseEvents()
				app.Event.Emit(cara.EventNamePulse, cornerPulse)
				app.Event.Emit(cara.EventNamePulse, cardPulse)
			}
		}
	}()

	// ── Auto-exit ──────────────────────────────────────────────────────────────
	if *exitAfterMs > 0 {
		go func() {
			select {
			case <-time.After(time.Duration(*exitAfterMs) * time.Millisecond):
				app.Quit()
			case <-ctx.Done():
			}
		}()
	}

	// ── Shutdown ───────────────────────────────────────────────────────────────
	app.OnShutdown(func() {
		close(stopSync)
	})

	// ── Run ────────────────────────────────────────────────────────────────────
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "gato-cara: %v\n", err)
		os.Exit(1)
	}
}

const (
	shutdownSentinelName = "shutdown.req"
	shutdownConfirmWait  = 2 * time.Second
	shutdownPollStep     = 50 * time.Millisecond
)

// requestCoreShutdown escribe el archivo centinela en dataDir y espera hasta timeout
// a que gato-core lo elimine como confirmación de cierre ordenado.
func requestCoreShutdown(dataDir string, timeout, poll time.Duration) error {
	if dataDir == "" {
		dataDir = store.DefaultDataDir()
	}
	dataDir = filepath.Clean(dataDir)
	if err := os.MkdirAll(dataDir, 0o700); err != nil { //nolint:gosec // G703: dataDir proviene de GATO_DATA_DIR/--data-dir de la propia estación
		return fmt.Errorf("no se pudo acceder a %s: %w", dataDir, err)
	}
	path := filepath.Join(dataDir, shutdownSentinelName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte("shutdown\n"), 0o600); err != nil { //nolint:gosec // G703: centinela fijo en GATO_DATA_DIR
		return fmt.Errorf("no se pudo escribir centinela de cierre: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil { //nolint:gosec // G703: centinela fijo en GATO_DATA_DIR
		_ = os.Remove(tmp) //nolint:gosec // G703: centinela fijo en GATO_DATA_DIR
		return fmt.Errorf("no se pudo activar centinela de cierre: %w", err)
	}
	if poll <= 0 {
		poll = shutdownPollStep
	}
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); os.IsNotExist(err) { //nolint:gosec // G703: centinela fijo en GATO_DATA_DIR
			return nil
		}
		if time.Now().After(deadline) {
			_ = os.Remove(path) //nolint:gosec // G703: centinela fijo en GATO_DATA_DIR
			return fmt.Errorf("gato-core no confirmó el cierre en %s", timeout)
		}
		time.Sleep(poll)
	}
}

// runTrayExit ejecuta el cierre ordenado solo tras confirmación explícita.
// Si notifyCore falla (core no confirmó el cierre), NO cierra la ventana y muestra un aviso visible.
func runTrayExit(confirm func() bool, notifyCore func() error, quitCara func(), warn func(string)) bool {
	if confirm != nil && !confirm() {
		return false
	}
	if notifyCore != nil {
		if err := notifyCore(); err != nil {
			if warn != nil {
				warn("No se pudo cerrar el vigilante de Gato Cero: " + err.Error() + ". La ventana seguirá abierta.")
			}
			return false
		}
	}
	if quitCara != nil {
		quitCara()
	}
	return true
}
