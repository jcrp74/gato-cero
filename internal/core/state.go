package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gato-cero-go/internal/engine"
	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
	"gato-cero-go/internal/store"
	"gato-cero-go/internal/updater"
)

// CoreService es el servicio central thread-safe de gato-core.
type CoreService struct { //nolint:revive // nombre paritario con crate gato-core del oráculo Rust
	mu     sync.Mutex
	inner  *coreInner
	worker reporter.CloudReporter
	crm    reporter.ConnectorPauseReporter
	clock  probes.Clock
}

// coreInner agrupa el estado mutable de CoreService.
type coreInner struct {
	config                  Config
	token                   string
	crmToken                string
	engine                  *engine.StateEngine
	policy                  proto.RemotePolicy
	prefs                   proto.UserPreferences
	ring                    *store.DiskRingBuffer
	ulid                    *proto.ULIDGenerator
	startMs                 uint64
	clockOffsetMs           uint64
	simTabs                 []proto.SimTab
	lastFocusToast          *string
	extCmds                 map[string]*extCmd
	focusToastCmdID         string
	activeNotice            *proto.FishNotice
	activeIssue             *proto.IssueSummary
	snoozeUntilMs           *uint64
	lastSyncMs              *uint64
	simulatedOffline        bool
	demoOverrideQuietHours  bool
	lastNegativeControlNote *string
	forcedLocalHM           *[2]uint8
	lastExtensionVersion    *string
	pendingNotices          []proto.FishNotice
	fishHistory             []proto.FishHistoryItem
	huntingOrigin           string
	localIngestToken        string
	wakeCloudCh             chan struct{}
	pendingUpdate           *updater.Staged
	updateLauncher          InstallerLauncher
	startupWindowUntilMs    uint64 // fin de la ventana de instalación del primer arranque del día (0 = sin ventana)
	humanActivity           bool   // la persona tocó la tarjeta en este arranque: no se instala sola en la ventana de arranque
	clock                   probes.Clock
	storeStates             map[string]*storeChannelState
	portalClosedDates       map[string]string
	portCaps                map[string]*portCapability
	pendingCRMPauses        []reporter.ConnectorPauseNotice
	lastTickWallMs          uint64
	lastTickMonoMs          uint64
	hasLastClockSample      bool
	clockWarning            string
}

// Open crea un CoreService con reloj de sistema y WorkerClient real cuando hay WorkerURL.
func Open(cfg Config) (*CoreService, error) {
	stCfg := store.LoadStationConfig(cfg.DataDir)
	if (strings.TrimSpace(cfg.WorkerURL) == "" || cfg.WorkerURL == proto.DefaultWorkerURL) &&
		stCfg.WorkerURL != "" && strings.TrimSpace(os.Getenv("GATO_WORKER_URL")) == "" {
		cfg.WorkerURL = stCfg.WorkerURL
	}
	if strings.TrimSpace(cfg.CRMURL) == "" && stCfg.CRMURL != "" && strings.TrimSpace(os.Getenv("GATO_CRM_URL")) == "" {
		cfg.CRMURL = stCfg.CRMURL
	}
	var wc reporter.CloudReporter
	if strings.TrimSpace(cfg.WorkerURL) != "" {
		wc = reporter.NewWorkerClient(cfg.WorkerURL, 0)
	}
	return OpenWithDeps(cfg, probes.SystemClock{}, wc)
}

// OpenWithDeps crea un CoreService inyectando reloj y reporter (útil en pruebas).
func OpenWithDeps(cfg Config, clk probes.Clock, wc reporter.CloudReporter) (*CoreService, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	stCfg := store.LoadStationConfig(cfg.DataDir)
	if (strings.TrimSpace(cfg.NodeID) == "" || cfg.NodeID == proto.DefaultNodeID) &&
		stCfg.NodeID != "" && strings.TrimSpace(os.Getenv("GATO_NODE_ID")) == "" {
		cfg.NodeID = stCfg.NodeID
	}
	if strings.TrimSpace(cfg.NodeID) == "" {
		cfg.NodeID = store.DefaultNodeIDFromEnv()
	}
	if strings.TrimSpace(cfg.CRMURL) == "" && stCfg.CRMURL != "" && strings.TrimSpace(os.Getenv("GATO_CRM_URL")) == "" {
		cfg.CRMURL = stCfg.CRMURL
	}
	if cfg.RingMaxBytes <= 0 {
		cfg.RingMaxBytes = store.DefaultRingMaxBytes
	}
	if cfg.LocalTickMs == 0 {
		cfg.LocalTickMs = DefaultLocalTickMs
	}
	if cfg.PollIntervalMs == 0 {
		cfg.PollIntervalMs = DefaultCloudPollMs
	}
	token := cfg.TokenOverride
	if token == "" {
		token = store.NewTokenStore(cfg.DataDir).LoadOrDefault()
	}
	crmToken := strings.TrimSpace(cfg.CRMToken)
	if crmToken == "" {
		crmToken = store.NewCRMTokenStore(cfg.DataDir).LoadOptional("GATO_CRM_TOKEN")
	}
	var crmClient reporter.ConnectorPauseReporter
	if strings.TrimSpace(cfg.CRMURL) != "" {
		crmClient = reporter.NewCRMClient(cfg.CRMURL, 0)
	}
	policy := loadPolicy(cfg.DataDir)
	prefs := store.LoadPreferences(cfg.DataDir)
	if !prefs.WizardCompleted && (prefs.CatName == "" || prefs.CatName == "Mishi") {
		prefs.CatName = store.DefaultCatNameFromEnv()
	} else if prefs.CatName == "" {
		prefs.CatName = "Mishi"
	}
	ring, err := store.OpenRingBuffer(filepath.Join(cfg.DataDir, "events.ring.jsonl"), cfg.RingMaxBytes)
	if err != nil {
		return nil, err
	}
	nowMs := clk.NowMs()
	var eng *engine.StateEngine
	if len(cfg.LocalApps) > 0 {
		eng = engine.NewForApps(policy, cfg.LocalApps, nowMs)
	} else {
		eng = engine.New(policy, nowMs)
	}
	if prefs.StoreClosedToday {
		_ = eng.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: true}})
	}
	for _, a := range prefs.DisabledAppsToday {
		_ = eng.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppDisabledToday, AppDisabledToday: &proto.SignalAppDisabledToday{AppID: a, Disabled: true}})
	}
	seed := nowMs ^ (uint64(os.Getpid()) << 16) ^ 0x4741544F //nolint:gosec // G115: pid positivo en Windows/Linux
	ci := &coreInner{
		config: cfg, token: token, crmToken: crmToken, engine: eng, policy: policy, prefs: prefs,
		ring: ring, ulid: proto.NewULIDGenerator(seed), startMs: nowMs,
		simTabs:          defaultSimTabs(),
		fishHistory:      store.LoadFishHistory(cfg.DataDir, nowMs),
		localIngestToken: store.GenerateEphemeralToken(),
		wakeCloudCh:      make(chan struct{}, 1),
		clock:            clk,
	}
	ci.checkCalendarRollover(nowMs)
	ci.resetSimTabs()
	return &CoreService{inner: ci, worker: wc, crm: crmClient, clock: clk}, nil
}

// SetForcedLocalHM fija la hora y minuto local simulada (nil para desactivar).
func (cs *CoreService) SetForcedLocalHM(hm *[2]uint8) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.inner.forcedLocalHM = hm
}

// LocalIngestToken devuelve el token efímero exclusivo para el servidor loopback (nunca la clave de nube).
func (cs *CoreService) LocalIngestToken() string {
	if t := strings.TrimSpace(os.Getenv("GATO_LOCAL_INGEST_TOKEN")); t != "" {
		return t
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.inner.localIngestToken
}

func (ci *coreInner) nowMs() uint64 {
	return ci.clock.NowMs() + ci.clockOffsetMs
}

func (ci *coreInner) currentLocalHM() (uint8, uint8) {
	if ci.forcedLocalHM != nil {
		return ci.forcedLocalHM[0], ci.forcedLocalHM[1]
	}
	return ci.clock.LocalHourMinute()
}

func (ci *coreInner) isPeakNow() bool {
	h, m := ci.currentLocalHM()
	return proto.IsPeakHour(h, m, ci.policy.PeakHours)
}

func (ci *coreInner) isQuietNow() bool {
	h, m := ci.currentLocalHM()
	return proto.IsQuietHour(h, m, ci.prefs.QuietHours)
}

func (ci *coreInner) savePrefs() {
	_ = store.SavePreferences(ci.config.DataDir, ci.prefs)
}

func (ci *coreInner) savePolicy() {
	data, _ := json.MarshalIndent(ci.policy, "", "  ")
	tmp := filepath.Join(ci.config.DataDir, "policy.json.tmp")
	_ = os.WriteFile(tmp, data, 0o600) //nolint:gosec // G304: ruta local controlada
	_ = os.Remove(filepath.Join(ci.config.DataDir, "policy.json"))
	_ = os.Rename(tmp, filepath.Join(ci.config.DataDir, "policy.json"))
}

func (ci *coreInner) resetSimTabs() {
	ci.simTabs = defaultSimTabs()
	for appID := range ci.engine.Apps() {
		ci.ensureSimTab(appID)
	}
}

func (ci *coreInner) ensureSimTab(appID string) {
	norm := strings.ToLower(strings.TrimSpace(appID))
	if norm == "" || norm == "extension" {
		return
	}
	for _, t := range ci.simTabs {
		if strings.EqualFold(t.AppID, norm) {
			return
		}
	}
	nextID := uint32(107)
	for _, t := range ci.simTabs {
		if t.TabID >= nextID {
			nextID = t.TabID + 1
		}
	}
	ci.simTabs = append(ci.simTabs, proto.SimTab{
		TabID: nextID, AppID: norm, Title: AppDisplayNameFor(ci.policy, norm) + " Portal", URLPath: "/orders",
	})
}

func (ci *coreInner) ensureLocalChannel(appID string, nowMs uint64) {
	norm := strings.ToLower(strings.TrimSpace(appID))
	if norm == "" || norm == "extension" {
		return
	}
	known := map[string]bool{"pedidosya": true, "rappi": true, "indrive": true, "alexa": true, "endpoint-local": true, "crm": true}
	if _, ok := ci.policy.Connector(norm); ok {
		known[norm] = true
	}
	if !known[norm] {
		for _, t := range ci.policy.AppThresholds {
			if strings.EqualFold(t.AppID, norm) {
				known[norm] = true
				break
			}
		}
	}
	if !known[norm] {
		return
	}
	if _, exists := ci.engine.Apps()[norm]; !exists {
		ci.engine.RegisterApp(norm, nowMs)
		for _, a := range ci.prefs.DisabledAppsToday {
			if strings.EqualFold(a, norm) {
				_ = ci.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppDisabledToday, AppDisabledToday: &proto.SignalAppDisabledToday{AppID: norm, Disabled: true}})
			}
		}
		if ci.prefs.StoreClosedToday {
			_ = ci.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: true}})
		}
	}
	ci.ensureSimTab(norm)
}

func (ci *coreInner) ensureSignalChannel(sig *proto.Signal, nowMs uint64) {
	switch sig.Kind {
	case proto.SignalKindAppReadOk:
		if sig.AppReadOk != nil {
			ci.ensureLocalChannel(sig.AppReadOk.AppID, nowMs)
		}
	case proto.SignalKindCaptureRotObserved:
		if sig.CaptureRotObserved != nil {
			ci.ensureLocalChannel(sig.CaptureRotObserved.AppID, nowMs)
		}
	case proto.SignalKindTabOrphaned:
		if sig.TabOrphaned != nil {
			ci.ensureLocalChannel(sig.TabOrphaned.AppID, nowMs)
		}
	case proto.SignalKindPortalStoreClosed:
		if sig.PortalStoreClosed != nil {
			ci.ensureLocalChannel(sig.PortalStoreClosed.AppID, nowMs)
		}
	case proto.SignalKindAppDisabledToday:
		if sig.AppDisabledToday != nil {
			ci.ensureLocalChannel(sig.AppDisabledToday.AppID, nowMs)
		}
	case proto.SignalKindUserReport:
		if sig.UserReport != nil {
			ci.ensureLocalChannel(sig.UserReport.AppID, nowMs)
		}
	case proto.SignalKindAuthWallDetected:
		if sig.AuthWallDetected != nil {
			ci.ensureLocalChannel(sig.AuthWallDetected.AppID, nowMs)
			for i := range ci.simTabs {
				if strings.EqualFold(ci.simTabs[i].AppID, sig.AuthWallDetected.AppID) {
					ci.simTabs[i].AuthWall = true
					ci.simTabs[i].URLPath = proto.SanitizeURLPath(sig.AuthWallDetected.URLPath)
				}
			}
		}
	}
}

func (ci *coreInner) recordEvent(nowMs uint64, source proto.EventSource, incident *proto.IncidentCandidate, summaryEs string) proto.TelemetryEvent {
	seq := ci.ring.NextSeq()
	eventID := ci.ulid.Generate(nowMs)
	ev := ci.engine.BuildTelemetryEvent(nowMs, eventID, seq, ci.config.NodeID, proto.DefaultAgentVersion, source, incident)
	sanitized := proto.SanitizeEvent(ev)
	stored, _ := ci.ring.Push(sanitized, summaryEs)
	if incident != nil {
		var issueID uint64
		if ci.activeIssue != nil && ci.activeIssue.IssueID > 0 {
			issueID = ci.activeIssue.IssueID
		}
		ci.activeIssue = &proto.IssueSummary{
			IssueID: issueID, Code: incident.Code, AppID: incident.AppID,
			TitleEs: IncidentTitleEsFor(ci.policy, incident.Code, incident.AppID),
			Status:  "open", OpenedAt: proto.FormatUTCISO8601(nowMs),
		}
		select {
		case ci.wakeCloudCh <- struct{}{}:
		default:
		}
	}
	return stored
}

func (ci *coreInner) deliverNotice(noticeID string, issueID *uint64, title, bodyEs string, kind proto.NoticeKind, guideSteps []string, ignorePeakHours bool) proto.FishNotice {
	return ci.deliverOrQueueNotice(noticeID, issueID, title, bodyEs, kind, guideSteps, ignorePeakHours)
}

func (ci *coreInner) verifyDeployCheck() bool {
	if ci.engine.GlobalState() != proto.AgentStateHealthy {
		return false
	}
	needed := ci.policy.HealthyConfirmations
	for _, app := range ci.engine.Apps() {
		if !app.DisabledToday && !app.PortalStoreClosed {
			if app.State != proto.AgentStateHealthy || app.ConsecutiveOk < needed {
				return false
			}
		}
	}
	return true
}

func loadPolicy(dataDir string) proto.RemotePolicy {
	data, err := os.ReadFile(filepath.Join(dataDir, "policy.json")) //nolint:gosec // G304: ruta local controlada
	if err != nil {
		return proto.DefaultRemotePolicy()
	}
	var p proto.RemotePolicy
	if err := json.Unmarshal(data, &p); err != nil {
		return proto.DefaultRemotePolicy()
	}
	return p.Normalized()
}

func defaultSimTabs() []proto.SimTab {
	return []proto.SimTab{
		{TabID: 100, AppID: "crm", Title: proto.GenericCRMName, URLPath: "/dashboard"},
		{TabID: 101, AppID: "pedidosya", Title: "PedidosYa Partner", URLPath: "/orders"},
		{TabID: 102, AppID: "rappi", Title: "Rappi Aliados", URLPath: "/orders"},
	}
}
