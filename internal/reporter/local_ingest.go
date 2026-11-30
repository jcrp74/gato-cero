package reporter

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"gato-cero-go/internal/proto"
)

// LocalIngestServer is a loopback-only HTTP ingest server for local connectors and CRM agents.
type LocalIngestServer struct {
	listener net.Listener
	server   *http.Server
}

// StartLocalIngestServer starts the loopback-only HTTP ingest server on 127.0.0.1:<port>.
func StartLocalIngestServer(port uint16, expectedToken string, handler LocalIngestHandler) (*LocalIngestServer, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("local_ingest: listen %s: %w", addr, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/endpoint-heartbeat", func(w http.ResponseWriter, r *http.Request) {
		handleEndpointHeartbeat(w, r, expectedToken, handler)
	})
	mux.HandleFunc("/local/v1/nm", func(w http.ResponseWriter, r *http.Request) {
		handleNm(w, r, expectedToken, handler)
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       2 * time.Second,
	}

	lis := &LocalIngestServer{
		listener: listener,
		server:   srv,
	}

	go func() {
		_ = srv.Serve(listener)
	}()

	return lis, nil
}

// Addr returns the local address the server is listening on.
func (s *LocalIngestServer) Addr() string {
	return s.listener.Addr().String()
}

// Port returns the port the server is listening on.
func (s *LocalIngestServer) Port() uint16 {
	tcpAddr, ok := s.listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0
	}
	if tcpAddr.Port < 0 || tcpAddr.Port > 65535 {
		return 0
	}
	return uint16(tcpAddr.Port) //nolint:gosec // G115: rango verificado
}

// Close shuts down the local ingest server gracefully.
func (s *LocalIngestServer) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
}

// authenticate validates the Bearer token using constant-time comparison.
func authenticate(r *http.Request, expectedToken string) bool {
	auth := r.Header.Get("Authorization")
	const prefixLen = 7 // "Bearer "
	if len(auth) <= prefixLen {
		return false
	}
	if !strings.EqualFold(auth[:prefixLen], "Bearer ") {
		return false
	}
	provided := strings.TrimSpace(auth[prefixLen:])
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expectedToken)) == 1
}

// writeJSON writes a JSON response with the given HTTP status code.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readBody reads the request body up to MaxLocalIngestBytes, returning a 413 error if exceeded.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxLocalIngestBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]interface{}{
				"ok":    false,
				"error": "payload_too_large",
			})
			return nil, fmt.Errorf("payload_too_large")
		}
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok":    false,
			"error": "read_error",
		})
		return nil, err
	}
	return body, nil
}

// handleEndpointHeartbeat processes POST /local/v1/endpoint-heartbeat.
func handleEndpointHeartbeat(w http.ResponseWriter, r *http.Request, expectedToken string, handler LocalIngestHandler) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"ok":    false,
			"error": "method_not_allowed",
		})
		return
	}
	if !authenticate(r, expectedToken) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{
			"ok":    false,
			"error": "unauthorized",
		})
		return
	}

	body, err := readBody(w, r)
	if err != nil {
		return
	}

	var hb LocalEndpointHeartbeat
	if len(body) > 0 {
		if err := json.Unmarshal(body, &hb); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"ok":    false,
				"error": fmt.Sprintf("invalid heartbeat JSON: %v", err),
			})
			return
		}
	}

	if hb.AppID == "" {
		hb.AppID = DefaultEndpointAppID
	}
	if hb.Ok == nil {
		t := true
		hb.Ok = &t
	}

	state, err := handler.HandleEndpointHeartbeat(hb)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"state": state.String(),
	})
}

// handleNm processes POST /local/v1/nm.
func handleNm(w http.ResponseWriter, r *http.Request, expectedToken string, handler LocalIngestHandler) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"ok":    false,
			"error": "method_not_allowed",
		})
		return
	}
	if !authenticate(r, expectedToken) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{
			"ok":    false,
			"error": "unauthorized",
		})
		return
	}

	body, err := readBody(w, r)
	if err != nil {
		return
	}

	var msg proto.NmMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok":    false,
			"error": fmt.Sprintf("invalid NmMessage JSON: %v", err),
		})
		return
	}

	resp := handler.HandleNmMessage(msg)
	if resp.Response == proto.IpcResponseError {
		writeJSON(w, http.StatusBadRequest, resp)
		return
	}

	writeJSON(w, http.StatusOK, resp)
}
