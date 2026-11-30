// Package engine contains the deterministic state machine implementation.
package engine

import (
	"sort"
	"strings"

	"gato-cero-go/internal/proto"
)

// AppRuntimeState represents the per-app runtime tracking state inside StateEngine.
type AppRuntimeState struct {
	AppID                string
	State                proto.AgentState
	Capture              proto.CaptureStatus
	LastReadMs           uint64
	ConsecutiveOk        uint32
	CaptureRotStreak     uint32
	PortalStoreClosed    bool
	DisabledToday        bool
	ActiveIncident       *proto.IncidentCandidate
	LastExtensionVersion *string
}

// StateEngine represents the deterministic, I/O-free state engine with injectable clock (now_ms: uint64).
type StateEngine struct {
	policy                proto.RemotePolicy
	osOnline              bool
	networkOfflineSinceMs *uint64
	osOfflineConfirmed    bool
	chromeRunning         bool
	lastPingMs            *uint32
	workerState           proto.AgentState
	failedPings           uint32
	firstFailedPingMs     *uint64
	workerOkStreak        uint32
	workerStallEmitted    bool
	storeClosedToday      bool
	quietHoursActive      bool
	apps                  map[string]*AppRuntimeState
	globalState           proto.AgentState
	lastNowMs             uint64
}

// Default monitored apps for a station without a realm catalog.
var defaultMonitoredApps = []string{"pedidosya", "rappi"}

// New creates a new engine monitoring DEFAULT_MONITORED_APPS.
func New(policy proto.RemotePolicy, startMs uint64) *StateEngine {
	return NewForApps(policy, defaultMonitoredApps, startMs)
}

// NewForApps creates a new engine monitoring an explicit set of app_ids.
func NewForApps(policy proto.RemotePolicy, appIDs []string, startMs uint64) *StateEngine {
	apps := make(map[string]*AppRuntimeState)
	for _, id := range appIDs {
		norm := strings.ToLower(id)
		apps[norm] = &AppRuntimeState{
			AppID:                norm,
			State:                proto.AgentStateHealthy,
			Capture:              proto.CaptureStatusOk,
			LastReadMs:           startMs,
			ConsecutiveOk:        2,
			CaptureRotStreak:     0,
			PortalStoreClosed:    false,
			DisabledToday:        false,
			ActiveIncident:       nil,
			LastExtensionVersion: nil,
		}
	}

	return &StateEngine{
		policy:                policy,
		osOnline:              true,
		networkOfflineSinceMs: nil,
		osOfflineConfirmed:    false,
		chromeRunning:         true,
		lastPingMs:            uint32Ptr(12),
		workerState:           proto.AgentStateHealthy,
		failedPings:           0,
		firstFailedPingMs:     nil,
		workerOkStreak:        2,
		workerStallEmitted:    false,
		storeClosedToday:      false,
		quietHoursActive:      false,
		apps:                  apps,
		globalState:           proto.AgentStateHealthy,
		lastNowMs:             startMs,
	}
}

// RegisterApp registers an additional monitored app (e.g. "indrive", "alexa") at now_ms.
func (se *StateEngine) RegisterApp(appID string, nowMs uint64) {
	norm := strings.ToLower(appID)
	if _, exists := se.apps[norm]; !exists {
		se.apps[norm] = &AppRuntimeState{
			AppID:                norm,
			State:                proto.AgentStateHealthy,
			Capture:              proto.CaptureStatusOk,
			LastReadMs:           nowMs,
			ConsecutiveOk:        2,
			CaptureRotStreak:     0,
			PortalStoreClosed:    false,
			DisabledToday:        false,
			ActiveIncident:       nil,
			LastExtensionVersion: nil,
		}
	}
}

// Policy returns the current policy.
func (se *StateEngine) Policy() proto.RemotePolicy {
	return se.policy
}

// SetPolicy sets a new policy.
func (se *StateEngine) SetPolicy(policy proto.RemotePolicy) {
	se.policy = policy
}

// GlobalState returns the global state.
func (se *StateEngine) GlobalState() proto.AgentState {
	return se.globalState
}

// WorkerState returns the worker state.
func (se *StateEngine) WorkerState() proto.AgentState {
	return se.workerState
}

// IsOsOfflineConfirmed returns whether OS offline is confirmed.
func (se *StateEngine) IsOsOfflineConfirmed() bool {
	return se.osOfflineConfirmed
}

// IsStoreClosedToday returns whether store is closed today.
func (se *StateEngine) IsStoreClosedToday() bool {
	return se.storeClosedToday
}

// IsQuietHoursActive returns whether quiet hours are active.
func (se *StateEngine) IsQuietHoursActive() bool {
	return se.quietHoursActive
}

// Apps returns all apps.
func (se *StateEngine) Apps() map[string]*AppRuntimeState {
	return se.apps
}

// App returns a specific app by ID.
func (se *StateEngine) App(appID string) *AppRuntimeState {
	app, exists := se.apps[strings.ToLower(appID)]
	if !exists {
		return nil
	}
	return app
}

// Layers returns the telemetry layers.
func (se *StateEngine) Layers() proto.TelemetryLayers {
	return proto.TelemetryLayers{
		OsOnline:        se.osOnline,
		ChromeRunning:   se.chromeRunning,
		ExtensionPingMs: se.lastPingMs,
	}
}

// Process processes a single Signal at injectable clock now_ms and returns the deterministic transition output.
func (se *StateEngine) Process(nowMs uint64, signal proto.Signal) proto.EngineOutput {
	nowMs = maxUint64(nowMs, se.lastNowMs)
	se.lastNowMs = nowMs

	prevGlobalState := se.globalState
	var suppressedBy *proto.NegativeControlReason
	var emittedIncident *proto.IncidentCandidate
	recoveredApps := make([]string, 0)

	switch signal.Kind {
	case proto.SignalKindReset:
		se.reset(nowMs)
	case proto.SignalKindChromeStatus:
		if signal.ChromeStatus != nil {
			se.chromeRunning = signal.ChromeStatus.Running
		}
	case proto.SignalKindQuietHoursStatus:
		if signal.QuietHoursStatus != nil {
			se.quietHoursActive = signal.QuietHoursStatus.Active
		}
	case proto.SignalKindStoreClosedToday:
		if signal.StoreClosedToday != nil {
			se.storeClosedToday = signal.StoreClosedToday.Closed
			if signal.StoreClosedToday.Closed {
				suppressedBy = protoPtr(proto.NegativeControlReasonStoreClosedToday)
				for _, app := range se.apps {
					app.State = proto.AgentStateHealthy
					app.CaptureRotStreak = 0
					app.ActiveIncident = nil
					app.LastReadMs = nowMs
				}
			} else {
				// Fresh clock anchor on store reopen so we don't trigger stale alerts immediately.
				for _, app := range se.apps {
					app.LastReadMs = nowMs
				}
			}
		}
	case proto.SignalKindAppDisabledToday:
		if signal.AppDisabledToday != nil {
			norm := strings.ToLower(signal.AppDisabledToday.AppID)
			app, exists := se.apps[norm]
			if !exists {
				app = &AppRuntimeState{
					AppID:                norm,
					State:                proto.AgentStateHealthy,
					Capture:              proto.CaptureStatusOk,
					LastReadMs:           nowMs,
					ConsecutiveOk:        2,
					CaptureRotStreak:     0,
					PortalStoreClosed:    false,
					DisabledToday:        false,
					ActiveIncident:       nil,
					LastExtensionVersion: nil,
				}
				se.apps[norm] = app
			}
			app.DisabledToday = signal.AppDisabledToday.Disabled
			app.LastReadMs = nowMs
			if signal.AppDisabledToday.Disabled {
				suppressedBy = protoPtr(proto.NegativeControlReasonAppDisabledToday)
				app.State = proto.AgentStateHealthy
				app.CaptureRotStreak = 0
				app.ActiveIncident = nil
			}
		}
	case proto.SignalKindPortalStoreClosed:
		if signal.PortalStoreClosed != nil {
			norm := strings.ToLower(signal.PortalStoreClosed.AppID)
			app, exists := se.apps[norm]
			if !exists {
				app = &AppRuntimeState{
					AppID:                norm,
					State:                proto.AgentStateHealthy,
					Capture:              proto.CaptureStatusOk,
					LastReadMs:           nowMs,
					ConsecutiveOk:        2,
					CaptureRotStreak:     0,
					PortalStoreClosed:    false,
					DisabledToday:        false,
					ActiveIncident:       nil,
					LastExtensionVersion: nil,
				}
				se.apps[norm] = app
			}
			app.PortalStoreClosed = signal.PortalStoreClosed.Closed
			app.LastReadMs = nowMs
			if signal.PortalStoreClosed.Closed {
				suppressedBy = protoPtr(proto.NegativeControlReasonPortalStoreClosed)
				app.State = proto.AgentStateHealthy
				app.Capture = proto.CaptureStatusClosed
				app.CaptureRotStreak = 0
				app.ActiveIncident = nil
			} else {
				app.Capture = proto.CaptureStatusOk
			}
		}
	case proto.SignalKindNetworkStatus:
		if signal.NetworkStatus != nil {
			if !signal.NetworkStatus.Online {
				se.osOnline = false
				since := se.networkOfflineSinceMs
				if since == nil {
					since = &nowMs
					se.networkOfflineSinceMs = since
				}
				if saturatingSub(nowMs, *since) >= se.policy.OfflineThresholdMs() {
					se.osOfflineConfirmed = true
				} else {
					// Brief outage < 20s: negative control, 0 alerts.
					suppressedBy = protoPtr(proto.NegativeControlReasonBriefNetworkFlap)
				}
			} else {
				wasBrief := se.networkOfflineSinceMs != nil && !se.osOfflineConfirmed
				wasConfirmedOffline := se.osOfflineConfirmed

				se.osOnline = true
				se.networkOfflineSinceMs = nil
				se.osOfflineConfirmed = false

				if wasBrief {
					suppressedBy = protoPtr(proto.NegativeControlReasonBriefNetworkFlap)
				}
				if wasConfirmedOffline {
					// Do not blame any app for time spent offline.
					for _, app := range se.apps {
						if app.State == proto.AgentStateHealthy {
							app.LastReadMs = nowMs
						}
					}
				}
			}
		}
	case proto.SignalKindExtensionPingResult:
		if signal.ExtensionPingResult != nil {
			// Negative control 1b evaluated FIRST: MV3 Service Worker asleep -> 0 alerts!
			if !signal.ExtensionPingResult.Ok && signal.ExtensionPingResult.WorkerAsleep {
				suppressedBy = protoPtr(proto.NegativeControlReasonWorkerAsleep)
			} else if signal.ExtensionPingResult.Ok {
				se.lastPingMs = signal.ExtensionPingResult.LatencyMs
				se.failedPings = 0
				se.firstFailedPingMs = nil
				se.workerStallEmitted = false
				if se.workerState != proto.AgentStateHealthy {
					se.workerOkStreak = se.workerOkStreak + 1
					if se.workerOkStreak >= se.policy.HealthyConfirmations {
						se.workerState = proto.AgentStateHealthy
					} else {
						se.workerState = proto.AgentStateRecovering
					}
				}
			} else if !se.osOfflineConfirmed && se.storeClosedToday {
				// Con el SO confirmado sin red nunca se escala el bloqueo del worker.
				suppressedBy = protoPtr(proto.NegativeControlReasonStoreClosedToday)
			} else {
				se.lastPingMs = nil
				se.workerOkStreak = 0
				se.failedPings = se.failedPings + 1
				first := se.firstFailedPingMs
				if first == nil {
					first = &nowMs
					se.firstFailedPingMs = first
				}

				if se.workerState == proto.AgentStateHealthy {
					se.workerState = proto.AgentStateRecovering
				}

				elapsed := saturatingSub(nowMs, *first)
				if se.failedPings >= se.policy.WorkerStallPings &&
					elapsed >= se.policy.WorkerStallMs {
					se.workerState = proto.AgentStateHunting
					if !se.workerStallEmitted {
						se.workerStallEmitted = true
						emittedIncident = &proto.IncidentCandidate{
							Code:             proto.IncidentCodeWorkerStall,
							AppID:            "extension",
							Source:           proto.EventSourceProactiveWatchdog,
							ExtensionVersion: nil,
							UserNote:         nil,
							URLPath:          nil,
							CaptureShape:     nil,
						}
					}
				}
			}
		}
	case proto.SignalKindAppReadOk:
		if signal.AppReadOk != nil {
			norm := strings.ToLower(signal.AppReadOk.AppID)
			healthyNeeded := se.policy.HealthyConfirmations
			app, exists := se.apps[norm]
			if !exists {
				app = &AppRuntimeState{
					AppID:                norm,
					State:                proto.AgentStateHealthy,
					Capture:              proto.CaptureStatusOk,
					LastReadMs:           nowMs,
					ConsecutiveOk:        2,
					CaptureRotStreak:     0,
					PortalStoreClosed:    false,
					DisabledToday:        false,
					ActiveIncident:       nil,
					LastExtensionVersion: nil,
				}
				se.apps[norm] = app
			}

			app.LastReadMs = nowMs
			app.CaptureRotStreak = 0
			app.PortalStoreClosed = false
			if signal.AppReadOk.ExtensionVersion != nil {
				app.LastExtensionVersion = signal.AppReadOk.ExtensionVersion
			}
			app.ConsecutiveOk = app.ConsecutiveOk + 1

			if app.State != proto.AgentStateHealthy {
				if app.ConsecutiveOk >= healthyNeeded {
					app.State = proto.AgentStateHealthy
					app.Capture = proto.CaptureStatusOk
					app.ActiveIncident = nil
					recoveredApps = append(recoveredApps, norm)
				} else {
					// First valid read moves toward recovery, still not Healthy until 2 consecutive OKs.
					app.State = proto.AgentStateRecovering
				}
			} else {
				app.Capture = proto.CaptureStatusOk
			}
		}
	case proto.SignalKindCaptureRotObserved:
		if signal.CaptureRotObserved != nil {
			norm := strings.ToLower(signal.CaptureRotObserved.AppID)
			if reason := se.negativeControlForApp(norm); reason != nil {
				suppressedBy = reason
			} else if !se.osOfflineConfirmed {
				confirmNeeded := se.policy.CaptureRotConfirmations
				app, exists := se.apps[norm]
				if !exists {
					app = &AppRuntimeState{
						AppID:                norm,
						State:                proto.AgentStateHealthy,
						Capture:              proto.CaptureStatusOk,
						LastReadMs:           nowMs,
						ConsecutiveOk:        2,
						CaptureRotStreak:     0,
						PortalStoreClosed:    false,
						DisabledToday:        false,
						ActiveIncident:       nil,
						LastExtensionVersion: nil,
					}
					se.apps[norm] = app
				}
				if signal.CaptureRotObserved.ExtensionVersion != nil {
					app.LastExtensionVersion = signal.CaptureRotObserved.ExtensionVersion
				}
				app.ConsecutiveOk = 0
				app.CaptureRotStreak = app.CaptureRotStreak + 1

				if app.CaptureRotStreak >= confirmNeeded {
					if app.State != proto.AgentStateNeedsHuman {
						app.State = proto.AgentStateHunting
					}
					app.Capture = proto.CaptureStatusRot
					candidate := proto.IncidentCandidate{
						Code:             proto.IncidentCodeCaptureRot,
						AppID:            norm,
						Source:           proto.EventSourceProactiveWatchdog,
						ExtensionVersion: app.LastExtensionVersion,
						UserNote:         nil,
						URLPath:          protoPtr(proto.SanitizeURLPath(signal.CaptureRotObserved.URLPath)),
						CaptureShape:     protoPtr(proto.SanitizeJSONSkeleton(signal.CaptureRotObserved.CaptureShape)),
					}
					app.ActiveIncident = &candidate
					emittedIncident = &candidate
				} else if app.State == proto.AgentStateHealthy {
					app.State = proto.AgentStateRecovering
				}
			}
		}
	case proto.SignalKindAuthWallDetected:
		if signal.AuthWallDetected != nil {
			norm := strings.ToLower(signal.AuthWallDetected.AppID)
			isAuthWall := (signal.AuthWallDetected.StatusCode != nil && (*signal.AuthWallDetected.StatusCode == 401 || *signal.AuthWallDetected.StatusCode == 403)) ||
				strings.Contains(strings.ToLower(signal.AuthWallDetected.URLPath), "/login")
			if isAuthWall {
				if reason := se.businessClosureForApp(norm); reason != nil {
					suppressedBy = reason
				} else {
					app, exists := se.apps[norm]
					if !exists {
						app = &AppRuntimeState{
							AppID:                norm,
							State:                proto.AgentStateHealthy,
							Capture:              proto.CaptureStatusOk,
							LastReadMs:           nowMs,
							ConsecutiveOk:        2,
							CaptureRotStreak:     0,
							PortalStoreClosed:    false,
							DisabledToday:        false,
							ActiveIncident:       nil,
							LastExtensionVersion: nil,
						}
						se.apps[norm] = app
					}
					if signal.AuthWallDetected.ExtensionVersion != nil {
						app.LastExtensionVersion = signal.AuthWallDetected.ExtensionVersion
					}
					app.ConsecutiveOk = 0
					app.State = proto.AgentStateNeedsHuman
					app.Capture = proto.CaptureStatusAuthWall
					candidate := proto.IncidentCandidate{
						Code:             proto.IncidentCodeAuthWall,
						AppID:            norm,
						Source:           proto.EventSourceProactiveWatchdog,
						ExtensionVersion: app.LastExtensionVersion,
						UserNote:         nil,
						URLPath:          protoPtr(proto.SanitizeURLPath(signal.AuthWallDetected.URLPath)),
						CaptureShape:     nil,
					}
					app.ActiveIncident = &candidate
					emittedIncident = &candidate
				}
			}
		}
	case proto.SignalKindTabOrphaned:
		if signal.TabOrphaned != nil {
			norm := strings.ToLower(signal.TabOrphaned.AppID)
			if reason := se.negativeControlForApp(norm); reason != nil {
				suppressedBy = reason
			} else if !se.osOfflineConfirmed {
				app, exists := se.apps[norm]
				if !exists {
					app = &AppRuntimeState{
						AppID:                norm,
						State:                proto.AgentStateHealthy,
						Capture:              proto.CaptureStatusOk,
						LastReadMs:           nowMs,
						ConsecutiveOk:        2,
						CaptureRotStreak:     0,
						PortalStoreClosed:    false,
						DisabledToday:        false,
						ActiveIncident:       nil,
						LastExtensionVersion: nil,
					}
					se.apps[norm] = app
				}
				if signal.TabOrphaned.ExtensionVersion != nil {
					app.LastExtensionVersion = signal.TabOrphaned.ExtensionVersion
				}
				app.ConsecutiveOk = 0
				if app.State != proto.AgentStateNeedsHuman {
					app.State = proto.AgentStateHunting
				}
				app.Capture = proto.CaptureStatusOrphaned
				candidate := proto.IncidentCandidate{
					Code:             proto.IncidentCodeTabOrphaned,
					AppID:            norm,
					Source:           proto.EventSourceProactiveWatchdog,
					ExtensionVersion: app.LastExtensionVersion,
					UserNote:         nil,
					URLPath:          nil,
					CaptureShape:     nil,
				}
				app.ActiveIncident = &candidate
				emittedIncident = &candidate
			}
		}
	case proto.SignalKindUserReport:
		if signal.UserReport != nil {
			norm := strings.ToLower(signal.UserReport.AppID)
			app, exists := se.apps[norm]
			if !exists {
				app = &AppRuntimeState{
					AppID:                norm,
					State:                proto.AgentStateHealthy,
					Capture:              proto.CaptureStatusOk,
					LastReadMs:           nowMs,
					ConsecutiveOk:        2,
					CaptureRotStreak:     0,
					PortalStoreClosed:    false,
					DisabledToday:        false,
					ActiveIncident:       nil,
					LastExtensionVersion: nil,
				}
				se.apps[norm] = app
			}
			if signal.UserReport.ExtensionVersion != nil {
				app.LastExtensionVersion = signal.UserReport.ExtensionVersion
			}
			app.ConsecutiveOk = 0
			if app.State != proto.AgentStateNeedsHuman {
				app.State = proto.AgentStateHunting
			}
			var sanitizedNote *string
			if signal.UserReport.Note != nil {
				cleanNote := proto.SanitizeText(*signal.UserReport.Note)
				sanitizedNote = &cleanNote
			}
			candidate := proto.IncidentCandidate{
				Code:             proto.IncidentCodeUserReport,
				AppID:            norm,
				Source:           proto.EventSourceUserReport,
				ExtensionVersion: app.LastExtensionVersion,
				UserNote:         sanitizedNote,
				URLPath:          nil,
				CaptureShape:     nil,
			}
			app.ActiveIncident = &candidate
			emittedIncident = &candidate
		}
	case proto.SignalKindTick:
		tickSuppressed, tickIncident := se.evaluateTick(nowMs)
		suppressedBy = tickSuppressed
		emittedIncident = tickIncident
	}

	// Also update network outage confirmation whenever clock advances on any signal.
	if !se.osOnline {
		if se.networkOfflineSinceMs != nil {
			if saturatingSub(nowMs, *se.networkOfflineSinceMs) >= se.policy.OfflineThresholdMs() {
				se.osOfflineConfirmed = true
			}
		}
	}

	se.globalState = se.computeGlobalState()

	return proto.EngineOutput{
		PrevGlobalState: prevGlobalState,
		GlobalState:     se.globalState,
		StateChanged:    prevGlobalState != se.globalState,
		SuppressedBy:    suppressedBy,
		EmittedIncident: emittedIncident,
		RecoveredApps:   recoveredApps,
	}
}

// EvaluateTick evaluates time-based transitions on Signal::Tick.
func (se *StateEngine) evaluateTick(nowMs uint64) (*proto.NegativeControlReason, *proto.IncidentCandidate) {
	// 1. Check OS network outage >= 20 s first.
	if !se.osOnline {
		if se.networkOfflineSinceMs != nil {
			if saturatingSub(nowMs, *se.networkOfflineSinceMs) >= se.policy.OfflineThresholdMs() {
				se.osOfflineConfirmed = true
				// While offline, do not escalate any app or emit incidents accusing apps.
				return nil, nil
			}
			return protoPtr(proto.NegativeControlReasonBriefNetworkFlap), nil
		}
	}

	// 2. Check store closed today (negative control).
	if se.storeClosedToday {
		return protoPtr(proto.NegativeControlReasonStoreClosedToday), nil
	}

	// 3. Check worker stall elapsed >= 10 s with >= 3 failed pings.
	if se.failedPings >= se.policy.WorkerStallPings {
		if se.firstFailedPingMs != nil {
			if saturatingSub(nowMs, *se.firstFailedPingMs) >= se.policy.WorkerStallMs {
				se.workerState = proto.AgentStateHunting
				if !se.workerStallEmitted {
					se.workerStallEmitted = true
					return nil, &proto.IncidentCandidate{
						Code:             proto.IncidentCodeWorkerStall,
						AppID:            "extension",
						Source:           proto.EventSourceProactiveWatchdog,
						ExtensionVersion: nil,
						UserNote:         nil,
						URLPath:          nil,
						CaptureShape:     nil,
					}
				}
			}
		}
	}

	// 4. Check quiet hours negative control for proactive staleness escalations.
	if se.quietHoursActive {
		return protoPtr(proto.NegativeControlReasonQuietHours), nil
	}

	// 5. Per-app staleness evaluation using per-app thresholds.
	var emitted *proto.IncidentCandidate
	var suppressed *proto.NegativeControlReason

	appIDs := make([]string, 0, len(se.apps))
	for id := range se.apps {
		appIDs = append(appIDs, id)
	}
	sort.Strings(appIDs)

	for _, appID := range appIDs {
		threshold := se.policy.ThresholdFor(appID)
		app := se.apps[appID]

		if app.DisabledToday {
			suppressed = protoPtr(proto.NegativeControlReasonAppDisabledToday)
			continue
		}
		if app.PortalStoreClosed {
			suppressed = protoPtr(proto.NegativeControlReasonPortalStoreClosed)
			continue
		}
		if app.State == proto.AgentStateNeedsHuman {
			continue
		}

		ageMs := saturatingSub(nowMs, app.LastReadMs)
		if ageMs >= threshold.HuntingThresholdMs() {
			wasHunting := app.State == proto.AgentStateHunting
			app.State = proto.AgentStateHunting
			app.ConsecutiveOk = 0
			if !wasHunting && emitted == nil {
				candidate := proto.IncidentCandidate{
					Code:             proto.IncidentCodeReadTimeout,
					AppID:            app.AppID,
					Source:           proto.EventSourceProactiveWatchdog,
					ExtensionVersion: app.LastExtensionVersion,
					UserNote:         nil,
					URLPath:          nil,
					CaptureShape:     nil,
				}
				app.ActiveIncident = &candidate
				emitted = &candidate
			}
		} else if ageMs > threshold.RecoveringThresholdMs() &&
			app.State == proto.AgentStateHealthy {
			app.State = proto.AgentStateRecovering
			app.ConsecutiveOk = 0
		}
	}

	return suppressed, emitted
}

// BusinessClosureForApp checks whether business closures suppress an alert for app_id.
func (se *StateEngine) businessClosureForApp(appID string) *proto.NegativeControlReason {
	if se.storeClosedToday {
		return protoPtr(proto.NegativeControlReasonStoreClosedToday)
	}
	app, exists := se.apps[appID]
	if !exists {
		return nil
	}
	if app.DisabledToday {
		return protoPtr(proto.NegativeControlReasonAppDisabledToday)
	}
	if app.PortalStoreClosed {
		return protoPtr(proto.NegativeControlReasonPortalStoreClosed)
	}
	return nil
}

// NegativeControlForApp checks negative controls for non-AuthWall proactive alerts.
// Developer hunting (CAPTURE_ROT, TAB_ORPHANED) remains active 24/7 while the PC is on and online;
// QuietHours only suppresses passive ReadTimeout staleness in evaluateTick and client UI/audio notices.
func (se *StateEngine) negativeControlForApp(appID string) *proto.NegativeControlReason {
	return se.businessClosureForApp(appID)
}

// ComputeGlobalState computes global state with priority `Offline > NeedsHuman > Hunting > Recovering > Healthy`,
// applying the exact `03-diseno-ajustado.md` exception:
// an `Offline` during declared `QuietHours` does NOT beat a real `NeedsHuman` of another app.
func (se *StateEngine) computeGlobalState() proto.AgentState {
	anyRealNeedsHuman := false
	for _, app := range se.apps {
		if !se.storeClosedToday &&
			!app.DisabledToday &&
			!app.PortalStoreClosed &&
			app.State == proto.AgentStateNeedsHuman {
			anyRealNeedsHuman = true
			break
		}
	}

	if se.osOfflineConfirmed {
		if se.quietHoursActive && anyRealNeedsHuman {
			return proto.AgentStateNeedsHuman
		}
		return proto.AgentStateOffline
	}

	worst := se.workerState
	for _, app := range se.apps {
		if se.storeClosedToday || app.DisabledToday || app.PortalStoreClosed {
			continue
		}
		if app.State.Severity() > worst.Severity() {
			worst = app.State
		}
	}
	return worst
}

// Reset resets the engine.
func (se *StateEngine) reset(nowMs uint64) {
	se.osOnline = true
	se.networkOfflineSinceMs = nil
	se.osOfflineConfirmed = false
	se.chromeRunning = true
	se.lastPingMs = uint32Ptr(12)
	se.workerState = proto.AgentStateHealthy
	se.failedPings = 0
	se.firstFailedPingMs = nil
	se.workerOkStreak = se.policy.HealthyConfirmations
	se.workerStallEmitted = false
	se.storeClosedToday = false
	se.quietHoursActive = false
	for _, app := range se.apps {
		app.State = proto.AgentStateHealthy
		app.Capture = proto.CaptureStatusOk
		app.LastReadMs = nowMs
		app.ConsecutiveOk = se.policy.HealthyConfirmations
		app.CaptureRotStreak = 0
		app.PortalStoreClosed = false
		app.DisabledToday = false
		app.ActiveIncident = nil
	}
	se.globalState = proto.AgentStateHealthy
}

// BuildTelemetryEvent builds a C4-sanitized TelemetryEvent v1.1 representing the current engine state at now_ms.
func (se *StateEngine) BuildTelemetryEvent(
	nowMs uint64,
	eventID string,
	seq uint64,
	nodeID string,
	agentVersion string,
	source proto.EventSource,
	incident *proto.IncidentCandidate,
) proto.TelemetryEvent {
	apps := make(map[string]proto.AppTelemetry)
	for id, app := range se.apps {
		apps[id] = proto.AppTelemetry{
			State:          app.State,
			LastReadAgeSec: saturatingSub(nowMs, app.LastReadMs) / 1000,
			Capture:        app.Capture,
		}
	}

	var payload *proto.IncidentPayload
	if incident != nil {
		payload = &proto.IncidentPayload{
			Code:             incident.Code,
			App:              incident.AppID,
			ExtensionVersion: incident.ExtensionVersion,
			UserNote:         incident.UserNote,
			URLPath:          incident.URLPath,
			CaptureShape:     incident.CaptureShape,
		}
	}

	ev := proto.TelemetryEvent{
		SchemaVersion:      proto.TelemetrySchemaVersion,
		EventID:            eventID,
		Seq:                seq,
		NodeID:             nodeID,
		AgentVersion:       agentVersion,
		Timestamp:          proto.FormatUTCISO8601(nowMs),
		State:              se.globalState,
		Source:             source,
		Layers:             se.Layers(),
		Apps:               apps,
		Incident:           payload,
		TelemetryWindowSec: se.policy.TelemetryWindowSec,
	}

	return proto.SanitizeEvent(ev)
}

// Helper functions
func maxUint64(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}

func protoPtr[T any](v T) *T {
	return &v
}

func uint32Ptr(v uint32) *uint32 {
	return &v
}

// saturatingSub resta sin desbordar (equivale a u64::saturating_sub en Rust).
func saturatingSub(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
