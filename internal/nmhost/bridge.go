package nmhost

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"gato-cero-go/internal/proto"
)

// ReadFrame lee un frame Chrome Native Messaging (prefijo uint32 little-endian + payload UTF-8).
// Devuelve nil, io.EOF si el EOF es limpio al inicio del encabezado.
func ReadFrame(r io.Reader) ([]byte, error) {
	var lenBuf [4]byte
	n, err := io.ReadFull(r, lenBuf[:])
	if err != nil {
		if n == 0 && errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("nmhost: truncated u32 length header: %w", err)
	}

	length := int(binary.LittleEndian.Uint32(lenBuf[:]))
	if length == 0 || length > MaxNMMessageBytes {
		return nil, fmt.Errorf("nmhost: frame length %d outside 1..=%d", length, MaxNMMessageBytes)
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, fmt.Errorf("nmhost: reading payload: %w", err)
	}
	return payload, nil
}

// WriteFrame escribe un frame Chrome Native Messaging (uint32 LE + payload) y hace flush si es posible.
func WriteFrame(w io.Writer, payload []byte) error {
	if len(payload) == 0 {
		return fmt.Errorf("nmhost: empty payload")
	}
	if len(payload) > MaxNMMessageBytes {
		return fmt.Errorf("nmhost: frame (%d bytes) exceeds 1 MiB limit", len(payload))
	}
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(payload))) //nolint:gosec // G115: rango verificado (≤ MaxNMMessageBytes)
	if _, err := w.Write(lenBuf[:]); err != nil {
		return fmt.Errorf("nmhost: writing length prefix: %w", err)
	}
	if _, err := w.Write(payload); err != nil {
		return fmt.Errorf("nmhost: writing payload: %w", err)
	}
	if f, ok := w.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return nil
}

// ParseChromeOriginArg extrae el extension ID de un argumento de origen tipo "chrome-extension://<id>/".
func ParseChromeOriginArg(arg string) (string, bool) {
	trimmed := strings.TrimSpace(arg)
	rest, found := strings.CutPrefix(trimmed, "chrome-extension://")
	if !found {
		return "", false
	}
	id := strings.TrimRight(rest, "/")
	if id == "" {
		return "", false
	}
	return id, true
}

// TranslateChromeJSON traduce un frame JSON de Chrome a una o más solicitudes IPC tipadas.
// Primero intenta gato-heartbeat-v1 (multi-conector), luego NmMessage, y finalmente NmPayloadEnvelope.
func TranslateChromeJSON(raw []byte, defaultExtID, defaultProfile string) ([]proto.IpcRequestPayload, error) {
	// 1. Intentar heartbeat v1 multi-conector.
	if hb, err := proto.ParseHeartbeat(raw); err == nil {
		extID := hb.ExtensionID
		if strings.TrimSpace(extID) == "" {
			extID = defaultExtID
		}
		profile := hb.ProfileHint
		if strings.TrimSpace(profile) == "" {
			profile = defaultProfile
		}

		requests := make([]proto.IpcRequestPayload, 0, 1+len(hb.Apps)*2)

		var readyApps, openApps []string
		for _, app := range hb.Apps {
			if !app.Enabled || app.Status == "stub" {
				continue
			}
			appID := strings.ToLower(NormalizeAppID(app.AppID))
			if app.TabOpen {
				openApps = append(openApps, appID)
			}
			if app.StoreControlReady {
				readyApps = append(readyApps, appID)
			}
		}

		// Solicitud de heartbeat.
		pingMs := uint32(10)
		requests = append(requests, proto.IpcRequestPayload{
			RequestType: proto.IpcRequestNm,
			Payload: proto.NmMessage{
				ExtensionID:    extID,
				ChromeProfile:  profile,
				PortInstanceID: hb.PortInstanceID,
				Payload:        proto.NmPayloadHeartbeat,
				Heartbeat: &proto.HeartbeatPayload{
					ChromeRunning:         true,
					ExtensionVersion:      hb.ExtensionVersion,
					PingMs:                &pingMs,
					WorkerAsleep:          false,
					StoreControlReadyApps: readyApps,
					OpenTabApps:           openApps,
				},
			},
		})

		// Solicitudes por app habilitada (excluyendo stubs).
		for _, app := range hb.Apps {
			if !app.Enabled || app.Status == "stub" {
				continue
			}
			appID := strings.ToLower(NormalizeAppID(app.AppID))
			if app.PortalStoreState == "closed" || app.PortalStoreState == "open" {
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadPortalStoreClosed,
						PortalStoreClosed: &proto.PortalStoreClosedPayload{
							AppID:  appID,
							Closed: app.PortalStoreState == "closed",
						},
					},
				})
			}

			switch {
			case app.NeedsLogin || app.Status == "auth_wall":
				httpStatus := uint16(401)
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadAuthWall,
						AuthWall: &proto.AuthWallPayload{
							AppID:            appID,
							HTTPStatus:       &httpStatus,
							URLPath:          "/login",
							ExtensionVersion: hb.ExtensionVersion,
						},
					},
				})
			case !app.TabOpen || app.Status == "tab_orphaned":
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadTabOrphaned,
						TabOrphaned: &proto.TabOrphanedPayload{
							AppID:            appID,
							ExtensionVersion: hb.ExtensionVersion,
						},
					},
				})
			case app.Status == "capture_rot":
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadCaptureRot,
						CaptureRot: &proto.CaptureRotPayload{
							AppID:            appID,
							URLPath:          "/orders",
							CaptureShape:     json.RawMessage("{}"),
							ExtensionVersion: hb.ExtensionVersion,
						},
					},
				})
			case app.Status == "closed":
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadPortalStoreClosed,
						PortalStoreClosed: &proto.PortalStoreClosedPayload{
							AppID:  appID,
							Closed: true,
						},
					},
				})
			case app.Status == "ok":
				urlPath := "/orders"
				requests = append(requests, proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:    extID,
						ChromeProfile:  profile,
						PortInstanceID: hb.PortInstanceID,
						Payload:        proto.NmPayloadAppRead,
						AppRead: &proto.AppReadPayload{
							AppID:            appID,
							URLPath:          &urlPath,
							ExtensionVersion: hb.ExtensionVersion,
						},
					},
				})
			}
		}

		return requests, nil
	}

	// 2. Discriminar por llaves raíz para distinguir NmPayloadEnvelope vs NmMessage.
	var topKeys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &topKeys); err != nil {
		return nil, fmt.Errorf("nmhost: invalid json: %w", err)
	}
	if _, hasSchema := topKeys["schema"]; hasSchema {
		return nil, fmt.Errorf("nmhost: invalid gato-heartbeat-v1 payload")
	}

	if _, hasEvent := topKeys["event"]; hasEvent {
		var env proto.NmPayloadEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("nmhost: invalid NmPayloadEnvelope: %w", err)
		}
		nmMsg := proto.NmMessage{
			ExtensionID:   defaultExtID,
			ChromeProfile: defaultProfile,
			Payload:       env.Event,
		}
		switch v := env.Payload.(type) {
		case proto.HeartbeatPayload:
			nmMsg.Heartbeat = &v
		case proto.AppReadPayload:
			nmMsg.AppRead = &v
		case proto.CaptureRotPayload:
			nmMsg.CaptureRot = &v
		case proto.AuthWallPayload:
			nmMsg.AuthWall = &v
		case proto.TabOrphanedPayload:
			nmMsg.TabOrphaned = &v
		case proto.PortalStoreClosedPayload:
			nmMsg.PortalStoreClosed = &v
		case proto.CommandResultPayload:
			nmMsg.CommandResult = &v
		default:
			return nil, fmt.Errorf("nmhost: unsupported NmPayloadEnvelope payload")
		}
		return []proto.IpcRequestPayload{{
			RequestType: proto.IpcRequestNm,
			Payload:     nmMsg,
		}}, nil
	}

	if _, hasPayload := topKeys["payload"]; hasPayload {
		var msg proto.NmMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			return nil, fmt.Errorf("nmhost: invalid NmMessage: %w", err)
		}
		if strings.TrimSpace(msg.ExtensionID) == "" {
			msg.ExtensionID = defaultExtID
		}
		if strings.TrimSpace(msg.ChromeProfile) == "" {
			msg.ChromeProfile = defaultProfile
		}
		return []proto.IpcRequestPayload{{
			RequestType: proto.IpcRequestNm,
			Payload:     msg,
		}}, nil
	}

	return nil, fmt.Errorf("nmhost: payload is neither heartbeat, NmMessage, nor NmPayloadEnvelope")
}

// BridgeOptions configura el puente stdio.
type BridgeOptions struct {
	// CommandPollInterval: cada cuánto, mientras stdin siga abierto, se piden al núcleo las órdenes
	// gato-cmd-v1 pendientes para la extensión. 0 = nunca (modo de un solo mensaje puro).
	CommandPollInterval time.Duration
	// Logf (opcional) recibe avisos de la consulta de órdenes; solo se llama al cambiar de estado.
	Logf func(format string, args ...any)
}

// syncFrameWriter serializa las escrituras de frames: responden a latidos y escriben órdenes
// dos goroutines distintas, y un frame nunca debe intercalarse con otro.
type syncFrameWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (sw *syncFrameWriter) write(payload []byte) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return WriteFrame(sw.w, payload)
}

// RunStdioBridge ejecuta el bucle de puente stdio de Native Messaging hasta EOF, sin consultar órdenes.
func RunStdioBridge(r io.Reader, w io.Writer, extID, profile string, forward ForwardFunc) (int, error) {
	return RunStdioBridgeWithOptions(r, w, extID, profile, forward, BridgeOptions{})
}

// RunStdioBridgeWithOptions ejecuta el puente hasta EOF. Por cada frame traduce, envía las
// solicitudes a forward en orden y escribe la respuesta (igual que siempre).
//
// Con CommandPollInterval > 0, tras responder el primer frame arranca una consulta periódica
// al núcleo (NmPayloadTakeCommands) y escribe cada orden como frame gato-cmd-v1 propio. La
// primera consulta ocurre un intervalo después de esa primera respuesta: en modo de un solo
// mensaje (sendNativeMessage) Chrome cierra stdin antes, así que nunca se toma una orden que
// nadie leería. Al llegar EOF la consulta se detiene.
func RunStdioBridgeWithOptions(r io.Reader, w io.Writer, extID, profile string, forward ForwardFunc, opts BridgeOptions) (int, error) {
	out := &syncFrameWriter{w: w}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	defer func() {
		close(stop)
		wg.Wait()
	}()

	var identMu sync.Mutex
	identExt, identProfile, identPort := extID, profile, ""
	ident := func() (string, string, string) {
		identMu.Lock()
		defer identMu.Unlock()
		return identExt, identProfile, identPort
	}
	var pollOnce sync.Once
	startPoll := func() {
		if opts.CommandPollInterval <= 0 {
			return
		}
		pollOnce.Do(func() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollCommands(stop, out, ident, forward, opts)
			}()
		})
	}

	processed := 0
	for {
		raw, err := ReadFrame(r)
		if errors.Is(err, io.EOF) {
			return processed, nil
		}
		if err != nil {
			return processed, err
		}

		requests, translateErr := TranslateChromeJSON(raw, extID, profile)
		if translateErr != nil {
			resp := proto.IpcResponsePayload{
				Response: proto.IpcResponseError,
				Payload: proto.ErrorPayload{
					Code:    "NM_INVALID_JSON",
					Message: translateErr.Error(),
				},
			}
			encoded, encErr := json.Marshal(resp)
			if encErr != nil {
				return processed, encErr
			}
			if wErr := out.write(encoded); wErr != nil {
				return processed, wErr
			}
			processed++
			startPoll()
			continue
		}

		// La consulta de órdenes usa la misma identidad (extensión + perfil + puerto) que el último frame.
		if len(requests) > 0 {
			if m, ok := requests[0].Payload.(proto.NmMessage); ok {
				identMu.Lock()
				identExt, identProfile = m.ExtensionID, m.ChromeProfile
				if m.PortInstanceID != "" {
					identPort = m.PortInstanceID
				}
				identMu.Unlock()
			}
		}

		// Enviar todas las solicitudes en orden; conservar la primera de error o la última respuesta.
		var lastResp proto.IpcResponsePayload
		var firstErrResp proto.IpcResponsePayload
		hasErr := false
		for _, req := range requests {
			resp := forward(req)
			if resp.Response == proto.IpcResponseError && !hasErr {
				firstErrResp = resp
				hasErr = true
			}
			lastResp = resp
		}
		if hasErr {
			lastResp = firstErrResp
		}

		encoded, encErr := json.Marshal(lastResp)
		if encErr != nil {
			return processed, encErr
		}
		if wErr := out.write(encoded); wErr != nil {
			return processed, wErr
		}
		processed++
		startPoll()
	}
}

// pollCommands pide al núcleo las órdenes pendientes cada intervalo hasta que se cierre stop.
func pollCommands(stop <-chan struct{}, out *syncFrameWriter, ident func() (string, string, string), forward ForwardFunc, opts BridgeOptions) {
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	ticker := time.NewTicker(opts.CommandPollInterval)
	defer ticker.Stop()
	failing := false
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		select {
		case <-stop:
			return
		default:
		}
		ext, prof, portID := ident()
		resp := forward(proto.IpcRequestPayload{
			RequestType: proto.IpcRequestNm,
			Payload: proto.NmMessage{
				ExtensionID:    ext,
				ChromeProfile:  prof,
				PortInstanceID: portID,
				Payload:        proto.NmPayloadTakeCommands,
			},
		})
		payload, ok := resp.Payload.(proto.ExtCommandsPayload)
		if resp.Response != proto.IpcResponseCommands || !ok {
			if !failing {
				failing = true
				logf("take_commands sin órdenes: respuesta %s %+v", resp.Response, resp.Payload)
			}
			continue
		}
		if failing {
			failing = false
			logf("take_commands de nuevo disponible")
		}
		for _, c := range payload.Commands {
			if err := c.Validate(); err != nil {
				logf("orden descartada (%s): %v", c.CmdID, err)
				continue
			}
			encoded, err := json.Marshal(c)
			if err != nil {
				logf("orden %s no serializable: %v", c.CmdID, err)
				continue
			}
			if err := out.write(encoded); err != nil {
				logf("no se pudo escribir la orden %s: %v", c.CmdID, err)
				return
			}
		}
	}
}
