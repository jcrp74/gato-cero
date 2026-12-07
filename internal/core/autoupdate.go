package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/updater"
)

// Tiempos de la actualización automática.
const (
	UpdateFirstCheckDelay = 2 * time.Minute
	UpdateCheckInterval   = 30 * time.Minute
	updateMarkerName      = "applied_update.json"
)

// UpdateChecker devuelve un instalador más nuevo ya verificado, o updater.ErrNoUpdate.
type UpdateChecker interface {
	Check(ctx context.Context) (*updater.Staged, error)
}

// InstallerLauncher ejecuta el instalador como proceso separado.
type InstallerLauncher interface {
	Launch(path string, args ...string) error
}

// UpdateOutcome es el resultado de una revisión.
type UpdateOutcome int

// Resultados posibles de RunUpdateCheck.
const (
	UpdateNone UpdateOutcome = iota
	UpdateDeferred
	UpdateLaunched
	UpdateFailed
)

type appliedUpdateMarker struct {
	Version      string `json:"version"`
	FromVersion  string `json:"from_version"`
	ChangelogURL string `json:"changelog_url,omitempty"`
}

// UpdatesDir es la carpeta donde se guardan los instaladores bajados.
func UpdatesDir(dataDir string) string {
	return filepath.Join(dataDir, "updates")
}

// Horario de instalación automática (decisión de JC, 30/11 14:58): de 00:00 a 09:59 hora de la PC.
// 7/12 (T-gato-autoreparacion): la caja del local se APAGA de noche, así que además se instala sola en la ventana del
// PRIMER arranque del día (StartupInstallWindow desde que arranca el núcleo), si la persona todavía no tocó la tarjeta.
// Fuera de eso solo se avisa «Hay una actualización pendiente» con instalación de 1 clic.
const autoInstallEndHour = 10

// StartupInstallWindow es cuánto dura la ventana de instalación del primer arranque del día. La primera revisión
// es a los 2 min (UpdateFirstCheckDelay); el resto deja tiempo a la descarga (hasta 64 MiB).
const StartupInstallWindow = 15 * time.Minute

const startupWindowName = "startup_window.json"

// updateBlockReason dice por qué no se instala sola ahora ("" = se puede). Se evalúa DESPUÉS de bajar y verificar,
// bajo s.mu, justo antes de lanzar el instalador.
func (ci *coreInner) updateBlockReason() string {
	if ci.activeIssue != nil && ci.activeIssue.Status == "open" {
		return "incidente abierto"
	}
	if h, _ := ci.currentLocalHM(); h < autoInstallEndHour {
		return ""
	}
	if ci.inStartupWindow() {
		return ""
	}
	return "fuera del horario 00:00-10:00 y del arranque del día"
}

func (ci *coreInner) inStartupWindow() bool {
	return ci.startupWindowUntilMs != 0 && ci.nowMs() <= ci.startupWindowUntilMs && !ci.humanActivity
}

// OpenStartupInstallWindow abre la ventana de instalación si este es el primer arranque del núcleo en el día local
// `day` (AAAA-MM-DD). Lo recuerda en updates/startup_window.json: un relanzamiento a mediodía (caída, vigilante,
// instalador) es el segundo arranque del día y no abre otra ventana. Devuelve true si la abrió.
func (s *CoreService) OpenStartupInstallWindow(day string, d time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(UpdatesDir(s.inner.config.DataDir), startupWindowName)
	var prev struct {
		Day string `json:"day"`
	}
	if data, err := os.ReadFile(path); err == nil { //nolint:gosec // G304: ruta propia en LOCALAPPDATA
		_ = json.Unmarshal(data, &prev)
	}
	if day == "" || prev.Day == day || d <= 0 {
		return false
	}
	data, _ := json.Marshal(struct {
		Day string `json:"day"`
	}{day})
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return false // sin poder recordarlo, no se abre: evita abrir una ventana en cada arranque
	}
	s.inner.startupWindowUntilMs = s.inner.nowMs() + uint64(d/time.Millisecond)
	return true
}

func (ci *coreInner) pendingUpdateVersion() string {
	if ci.pendingUpdate == nil {
		return ""
	}
	return ci.pendingUpdate.Version
}

// launchStagedLocked registra el evento, deja el marcador y lanza el instalador (requiere s.mu).
func (ci *coreInner) launchStagedLocked(staged *updater.Staged, launcher InstallerLauncher, how string) error {
	if launcher == nil {
		return errors.New("core: sin lanzador de actualizaciones")
	}
	marker := appliedUpdateMarker{Version: staged.Version, FromVersion: proto.DefaultAgentVersion, ChangelogURL: staged.ChangelogURL}
	markerPath := filepath.Join(UpdatesDir(ci.config.DataDir), updateMarkerName)
	data, _ := json.Marshal(marker)
	_ = os.MkdirAll(filepath.Dir(markerPath), 0o700)
	if err := os.WriteFile(markerPath, data, 0o600); err != nil {
		return err
	}
	ci.recordEvent(ci.nowMs(), proto.EventSourceStartupCheck, nil, "Actualizando a v"+staged.Version+" ("+how+")")
	if err := launcher.Launch(staged.Path, "-silent"); err != nil {
		_ = os.Remove(markerPath)
		ci.recordEvent(ci.nowMs(), proto.EventSourceStartupCheck, nil, "No se pudo iniciar la actualización a v"+staged.Version)
		return err
	}
	ci.pendingUpdate = nil
	return nil
}

// installPendingUpdateByClick instala la actualización pendiente porque la persona hizo clic (requiere s.mu).
func (ci *coreInner) installPendingUpdateByClick() {
	if ci.pendingUpdate == nil {
		return
	}
	_ = ci.launchStagedLocked(ci.pendingUpdate, ci.updateLauncher, "1 clic")
}

// RunUpdateCheck revisa si hay versión nueva. Entre 00:00 y 10:00 y sin incidente abierto la instala sola
// (instalador con -silent: cierra los programas, reemplaza y vuelve a abrir). Si no, la deja pendiente
// para que la tarjeta ofrezca instalarla con 1 clic.
func (s *CoreService) RunUpdateCheck(ctx context.Context, chk UpdateChecker, launcher InstallerLauncher) (UpdateOutcome, error) {
	staged, err := chk.Check(ctx)
	if errors.Is(err, updater.ErrNoUpdate) {
		return UpdateNone, nil
	}
	if err != nil {
		return UpdateFailed, err
	}
	s.mu.Lock()
	s.inner.updateLauncher = launcher
	if reason := s.inner.updateBlockReason(); reason != "" {
		s.inner.pendingUpdate = staged
		s.mu.Unlock()
		return UpdateDeferred, nil
	}
	err = s.inner.launchStagedLocked(staged, launcher, "automática")
	s.mu.Unlock()
	if err != nil {
		return UpdateFailed, err
	}
	_ = s.FlushRingBuffer(ctx)
	return UpdateLaunched, nil
}

// AnnounceAppliedUpdate se llama al arrancar: si la actualización anterior quedó aplicada,
// muestra el aviso con el enlace al changelog; si no, lo registra. Devuelve true si avisó.
func (s *CoreService) AnnounceAppliedUpdate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	markerPath := filepath.Join(UpdatesDir(s.inner.config.DataDir), updateMarkerName)
	data, err := os.ReadFile(markerPath) //nolint:gosec // G304: ruta propia en LOCALAPPDATA
	if err != nil {
		return false
	}
	_ = os.Remove(markerPath)
	var m appliedUpdateMarker
	if json.Unmarshal(data, &m) != nil || m.Version == "" {
		return false
	}
	nowMs := s.inner.nowMs()
	if m.Version != proto.DefaultAgentVersion {
		s.inner.recordEvent(nowMs, proto.EventSourceStartupCheck, nil, "La actualización a v"+m.Version+" no se aplicó (sigue v"+proto.DefaultAgentVersion+")")
		return false
	}
	s.inner.recordEvent(nowMs, proto.EventSourceStartupCheck, nil, "Gato Cero se actualizó a v"+m.Version)
	body := "Gato Cero se actualizó a v" + m.Version + "."
	link := ""
	if strings.HasPrefix(m.ChangelogURL, updater.AllowedChangelogPrefix) {
		link = m.ChangelogURL
		body += " Qué cambió: el botón «Ver qué cambió» abre en tu navegador la lista pública de cambios de Gato Cero en GitHub (" +
			m.ChangelogURL + "). Solo se abre si haces clic."
	}
	notice := s.inner.deliverNotice("update-"+m.Version, nil, "Gato Cero se actualizó", body, proto.NoticeKindInfo, nil, false)
	if link != "" {
		s.inner.setNoticeLink(notice.NoticeID, link)
	}
	return true
}

func (ci *coreInner) setNoticeLink(noticeID, link string) {
	if ci.activeNotice != nil && ci.activeNotice.NoticeID == noticeID {
		ci.activeNotice.LinkURL = link
	}
	for i := range ci.pendingNotices {
		if ci.pendingNotices[i].NoticeID == noticeID {
			ci.pendingNotices[i].LinkURL = link
		}
	}
}

// StartAutoUpdateLoop revisa 2 min después de arrancar y luego cada 30 min.
// after se inyecta (time.After en producción) para probar sin esperar.
func (s *CoreService) StartAutoUpdateLoop(ctx context.Context, chk UpdateChecker, launcher InstallerLauncher, after func(time.Duration) <-chan time.Time) (stop func()) {
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait := UpdateFirstCheckDelay
		for {
			select {
			case <-after(wait):
			case <-loopCtx.Done():
				return
			}
			_, _ = s.RunUpdateCheck(loopCtx, chk, launcher)
			wait = UpdateCheckInterval
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
