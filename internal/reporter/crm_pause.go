package reporter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// CRMClient envía avisos informativos de pausa/cierre de conectores a POST /api/endpoint/conector-pausa del CRM.
type CRMClient struct {
	baseURL string
	client  *http.Client
}

// NewCRMClient crea un CRMClient con la URL base y timeout dados.
func NewCRMClient(baseURL string, timeout time.Duration) *CRMClient {
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	return &CRMClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// SendConnectorPause envía un aviso informativo (no error) al endpoint de pausa del CRM.
// HTTP 204 (interruptor apagado en el CRM) se trata como éxito sin error ni reintentos.
func (c *CRMClient) SendConnectorPause(ctx context.Context, bearerToken string, notice ConnectorPauseNotice) error {
	if c == nil || c.baseURL == "" {
		return nil
	}
	body, err := json.Marshal(notice)
	if err != nil {
		return fmt.Errorf("reporter: marshal connector pause: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/endpoint/conector-pausa", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("reporter: new crm request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "gato-core/0.1")
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}

	resp, err := c.client.Do(req) //nolint:gosec // G704: baseURL proviene de configuración local de la estación
	if err != nil {
		return fmt.Errorf("reporter: crm do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, MaxHTTPResponseBytes+1)
	if _, err := io.ReadAll(limited); err != nil {
		return fmt.Errorf("reporter: crm read response: %w", err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return &HTTPStatusError{Op: "send_connector_pause", StatusCode: resp.StatusCode}
}
