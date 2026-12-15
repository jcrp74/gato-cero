// Package core implementa CoreService, el servicio central sin ventana de gato-core:
// integra StateEngine, DiskRingBuffer (C2/C4/C8), TokenStore DPAPI, WorkerClient
// hacia Cloudflare/Vultr/GitHub, LocalIngestServer loopback, validación C9,
// diferimiento en horas punta (C5), comandos cerrados C6 y escenas diagnósticas.
package core

import (
	"os"
	"strconv"
	"strings"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/store"
)

// PortalNavigationsCount es el contador invariante C3: gato-core JAMÁS navega ni abre URLs.
const PortalNavigationsCount uint64 = 0

// Intervalos por defecto: reloj local rápido (1 s, costo $0) vs consulta a la nube (60 s).
const (
	DefaultLocalTickMs uint64 = 1000
	DefaultCloudPollMs uint64 = 60000
)

// Config agrupa toda la configuración de arranque de gato-core.
type Config struct {
	NodeID                string
	WorkerURL             string
	CRMURL                string
	CRMToken              string
	PipeName              string
	DataDir               string
	RingMaxBytes          int
	LocalTickMs           uint64
	PollIntervalMs        uint64
	IgnorePeakHoursDemo   bool
	AllowStoreControlDemo bool
	TokenOverride         string
	LocalApps             []string
	LocalIngestPort       uint16
}

// ControlExecResult resume el resultado de ejecutar un ControlCommand C6.
type ControlExecResult struct {
	Ok       bool
	Diag     *proto.NodeDiagSnapshot
	Verified *bool
	Message  *string
}

// ParseLocalAppsCSV convierte una lista separada por comas (p. ej. "pedidosya,rappi,indrive,alexa")
// en una lista sin duplicados y normalizada en minúsculas ("indriver" -> "indrive").
func ParseLocalAppsCSV(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		norm := CanonicalAppID(part)
		if norm != "" && !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

// CanonicalAppID normaliza un identificador de conector en minúsculas ("indriver" -> "indrive").
func CanonicalAppID(raw string) string {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "indriver" {
		return "indrive"
	}
	return norm
}

// DefaultConfig construye la configuración por defecto leyendo variables GATO_*.
func DefaultConfig() Config {
	nodeID := strings.TrimSpace(os.Getenv("GATO_NODE_ID"))
	if nodeID == "" {
		nodeID = proto.DefaultNodeID
	}
	workerURL := strings.TrimSpace(os.Getenv("GATO_WORKER_URL"))
	if workerURL == "" {
		workerURL = proto.DefaultWorkerURL
	}
	pipeName := strings.TrimSpace(os.Getenv("GATO_PIPE_NAME"))
	if pipeName == "" {
		pipeName = proto.DefaultPipeName
	}
	dataDir := strings.TrimSpace(os.Getenv("GATO_DATA_DIR"))
	if dataDir == "" {
		dataDir = store.DefaultDataDir()
	}
	ignorePeak := false
	if v := strings.TrimSpace(os.Getenv("GATO_IGNORE_PEAK_HOURS")); v == "1" || strings.EqualFold(v, "true") {
		ignorePeak = true
	}
	var ingestPort uint16
	if pStr := strings.TrimSpace(os.Getenv("GATO_LOCAL_INGEST_PORT")); pStr != "" {
		if p, err := strconv.ParseUint(pStr, 10, 16); err == nil && p > 0 {
			ingestPort = uint16(p)
		}
	}
	return Config{
		NodeID:              nodeID,
		WorkerURL:           workerURL,
		CRMURL:              strings.TrimSpace(os.Getenv("GATO_CRM_URL")),
		CRMToken:            strings.TrimSpace(os.Getenv("GATO_CRM_TOKEN")),
		PipeName:            pipeName,
		DataDir:             dataDir,
		RingMaxBytes:        store.DefaultRingMaxBytes,
		LocalTickMs:         DefaultLocalTickMs,
		PollIntervalMs:      DefaultCloudPollMs,
		IgnorePeakHoursDemo: ignorePeak,
		LocalApps:           ParseLocalAppsCSV(os.Getenv("GATO_LOCAL_APPS")),
		LocalIngestPort:     ingestPort,
	}
}

// AppDisplayName devuelve el nombre legible genérico de cada conector conocido (sin realm).
// Con política de realm, usar AppDisplayNameFor.
func AppDisplayName(appID string) string {
	switch CanonicalAppID(appID) {
	case "pedidosya":
		return "PedidosYa"
	case "rappi":
		return "Rappi"
	case "indrive":
		return "inDrive"
	case "alexa":
		return "Alexa"
	case "crm":
		return proto.GenericCRMName
	case "endpoint-local":
		return "Endpoint local"
	default:
		return strings.TrimSpace(appID)
	}
}

// AppDisplayNameFor devuelve el nombre del conector según el catálogo del realm de la política;
// el CRM toma el nombre del realm ("CRM <nombre>") y, si falta, el genérico.
func AppDisplayNameFor(policy proto.RemotePolicy, appID string) string {
	id := CanonicalAppID(appID)
	if c, ok := policy.Connector(id); ok && strings.TrimSpace(c.DisplayName) != "" {
		return strings.TrimSpace(c.DisplayName)
	}
	if id == "crm" && policy.Realm != nil && strings.TrimSpace(policy.Realm.Name) != "" {
		return proto.GenericCRMName + " " + strings.TrimSpace(policy.Realm.Name)
	}
	return AppDisplayName(id)
}

// IncidentTitleEs devuelve el título en español claro para un IncidentCode y conector.
func IncidentTitleEs(code proto.IncidentCode, appID string) string {
	return incidentTitleEsNamed(code, AppDisplayName(appID))
}

// IncidentTitleEsFor es IncidentTitleEs con los nombres del realm de la política.
func IncidentTitleEsFor(policy proto.RemotePolicy, code proto.IncidentCode, appID string) string {
	return incidentTitleEsNamed(code, AppDisplayNameFor(policy, appID))
}

func incidentTitleEsNamed(code proto.IncidentCode, app string) string {
	switch code {
	case proto.IncidentCodeWorkerStall:
		return "Extensión sin respuesta"
	case proto.IncidentCodeCaptureRot:
		return "Cambio de formato en " + app
	case proto.IncidentCodeNetworkFlap:
		return "Corte prolongado de red"
	case proto.IncidentCodeAuthWall:
		return app + " pide iniciar sesión"
	case proto.IncidentCodeTabOrphaned:
		return "Pestaña de " + app + " desacoplada"
	case proto.IncidentCodeReadTimeout:
		return app + " sin lecturas recientes"
	case proto.IncidentCodeUserReport:
		return "Reporte manual en " + app
	default:
		return "Incidencia en " + app
	}
}
