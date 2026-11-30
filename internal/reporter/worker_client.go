package reporter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gato-cero-go/internal/proto"
)

// WorkerClient implementa CloudReporter usando net/http estándar.
type WorkerClient struct {
	baseURL string
	client  *http.Client
}

// HTTPStatusError indica que el Worker devolvió un código fuera de 200..299.
type HTTPStatusError struct {
	Op         string
	StatusCode int
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("reporter: %s: unexpected HTTP status %d", e.Op, e.StatusCode)
}

// NewWorkerClient crea un WorkerClient con la URL base y timeout dados.
// Si timeout <= 0 se usa DefaultHTTPTimeout. Recorta barras finales de baseURL.
func NewWorkerClient(baseURL string, timeout time.Duration) *WorkerClient {
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	baseURL = strings.TrimRight(baseURL, "/")
	return &WorkerClient{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// SendTelemetry sanitiza el evento (C4) y lo envía al Worker vía POST.
func (w *WorkerClient) SendTelemetry(ctx context.Context, bearerToken string, ev proto.TelemetryEvent) (TelemetryAck, int, error) {
	ev = proto.SanitizeEvent(ev)

	body, err := json.Marshal(ev)
	if err != nil {
		return TelemetryAck{}, 0, fmt.Errorf("reporter: marshal telemetry: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.baseURL+"/api/v1/telemetry", bytes.NewReader(body))
	if err != nil {
		return TelemetryAck{}, 0, fmt.Errorf("reporter: new request: %w", err)
	}
	w.setHeaders(req, bearerToken, true)

	resp, err := w.client.Do(req)
	if err != nil {
		return TelemetryAck{}, 0, fmt.Errorf("reporter: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, MaxHTTPResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return TelemetryAck{}, resp.StatusCode, fmt.Errorf("reporter: read response: %w", err)
	}
	if len(data) > MaxHTTPResponseBytes {
		return TelemetryAck{}, resp.StatusCode, fmt.Errorf("reporter: C2 violation: response exceeds %d bytes", MaxHTTPResponseBytes)
	}

	var ack TelemetryAck
	if err := json.Unmarshal(data, &ack); err != nil {
		return TelemetryAck{}, resp.StatusCode, fmt.Errorf("reporter: decode ack: %w", err)
	}
	return ack, resp.StatusCode, nil
}

// FetchCommands obtiene los comandos pendientes del plano de control.
func (w *WorkerClient) FetchCommands(ctx context.Context, bearerToken string, nodeID string) ([]QueuedControlCommand, error) {
	endpoint := w.baseURL + "/api/v1/nodes/" + url.PathEscape(nodeID) + "/commands"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("reporter: new request: %w", err)
	}
	w.setHeaders(req, bearerToken, false)

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reporter: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, MaxHTTPResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("reporter: read response: %w", err)
	}
	if len(data) > MaxHTTPResponseBytes {
		return nil, fmt.Errorf("reporter: C2 violation: response exceeds %d bytes", MaxHTTPResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{Op: "fetch_commands", StatusCode: resp.StatusCode}
	}

	var pr PendingCommandsResponse
	if err := json.Unmarshal(data, &pr); err != nil {
		return nil, fmt.Errorf("reporter: decode commands: %w", err)
	}
	return pr.Commands, nil
}

// ReportCommandResult envía el resultado de un comando al Worker.
func (w *WorkerClient) ReportCommandResult(ctx context.Context, bearerToken string, nodeID string, res CommandResultReport) error {
	body, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("reporter: marshal result: %w", err)
	}

	endpoint := w.baseURL + "/api/v1/nodes/" + url.PathEscape(nodeID) + "/command-result"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("reporter: new request: %w", err)
	}
	w.setHeaders(req, bearerToken, true)

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("reporter: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, MaxHTTPResponseBytes+1)
	if _, err := io.ReadAll(limited); err != nil {
		return fmt.Errorf("reporter: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPStatusError{Op: "report_command_result", StatusCode: resp.StatusCode}
	}
	return nil
}

// SendFeedback sanitiza comentario y snapshot (C4) y envía feedback al Worker.
func (w *WorkerClient) SendFeedback(ctx context.Context, bearerToken string, nodeID string, fb FeedbackReport) error {
	if fb.Comment != nil {
		sanitized := proto.SanitizeText(*fb.Comment)
		fb.Comment = &sanitized
	}
	fb.Snapshot = proto.SanitizeEvent(fb.Snapshot)

	body, err := json.Marshal(fb)
	if err != nil {
		return fmt.Errorf("reporter: marshal feedback: %w", err)
	}

	endpoint := w.baseURL + "/api/v1/nodes/" + url.PathEscape(nodeID) + "/feedback"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("reporter: new request: %w", err)
	}
	w.setHeaders(req, bearerToken, true)

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("reporter: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, MaxHTTPResponseBytes+1)
	if _, err := io.ReadAll(limited); err != nil {
		return fmt.Errorf("reporter: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPStatusError{Op: "send_feedback", StatusCode: resp.StatusCode}
	}
	return nil
}

func (w *WorkerClient) setHeaders(req *http.Request, bearerToken string, withContentType bool) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "gato-core/0.1")
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	if withContentType {
		req.Header.Set("Content-Type", "application/json")
	}
}
