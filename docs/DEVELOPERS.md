# Guía Técnica y Arquitectura Modular (Desarrolladores)

> **Destino único de compilación:** Windows 11 x64 (`CGO_ENABLED=0 GOOS=windows GOARCH=amd64`).  
> Antes de modificar código, lee [AGENTS.md](../AGENTS.md) y [WAILS_V3_RULES.md](../WAILS_V3_RULES.md).

---

## 1. Arquitectura en tiempo real

```mermaid
flowchart LR
    EXT["Extensión Chrome (MV3)<br/>PedidosYa · Rappi · inDrive · Alexa"] -->|u32-LE stdio| NM["gato-nm-host.exe"]
    NM -->|Named Pipe HKCU| CORE["gato-core.exe<br/>Motor determinista + Sanitizador C4"]
    CORE <-->|IPC local| CARA["gato-cara.exe<br/>UI Wails v3 (#corner + #card)"]
    CORE -->|HTTPS sanitizado| WORKER["Cloudflare Worker<br/>+ Durable Objects"]
    WORKER <-->|Issues & VerifyDeploy| GH["GitHub Issues<br/>Solución / Novedad"]
```

### Principios e invariantes de ingeniería (C1–C9)
- **C1 (Watchdog):** `gato-core` supervisa y relanza `gato-cara` si se cierra inesperadamente.
- **C3 (Zero Damage):** `portal_navigations_count == 0` siempre; `FocusExistingTab` solo enfoca pestañas abiertas, jamás navega ni recarga portales.
- **C4 (Zero PII):** sanitización estricta de textos y esqueletos JSON en el cliente antes de emitir telemetría; ningún secreto de GitHub vive en la PC.
- **C5 (Horas punta):** avisos no urgentes (`FISH`) se difieren fuera de horas punta salvo acción manual.
- **C6 (Comandos cerrados):** `collect_diag`, `verify_deploy`, `sync_policy`, `push_notice`, `stage_update`.
- **C7 (Actualizaciones firmadas):** verificación `SHA-256 + Ed25519` e intercambio atómico A/B sin UAC (`internal/updater`).
- **C8 (Durabilidad offline):** cola FIFO acotada en disco (`DiskRingBuffer`, deduplicación por ULID).
- **C9 (Seguridad IPC):** Named Pipe con SDDL DACL local, rechazo de clientes remotos y allowlist de extensiones Chrome autorizadas.

---

## 2. Mapa del repositorio

| Ruta | Responsabilidad |
|---|---|
| `cmd/gato-core` | Daemon residente sin ventana: motor determinista, cola offline y único emisor HTTP hacia el Worker |
| `cmd/gato-cara` | UI en **Wails v3.1.0** (`#corner` 112×108 + `#card` 408×644 + tray icon) |
| `cmd/gato-nm-host` | Puente Chrome Native Messaging (`u32-LE` por stdio) |
| `cmd/gato-setup` · `cmd/gato-uninstall` | Instalador nativo HKCU de un solo archivo y desinstalador |
| `internal/proto` · `internal/engine` | Contratos y máquina de estados en Go puro (solo stdlib, sin I/O, reloj inyectado) |
| `internal/core` · `cara` · `installer` · `store` · `ipc` · `probes` · `reporter` · `updater` | Subsistemas de servicio, vista, instalación DPAPI/HKCU, ring buffer, IPC y actualizaciones |
| `frontend/` | Interfaz WebView2 en **TypeScript 6.0.3 + Vite 8.3.8 + `@wailsio/runtime` 3.1.0** |
| `cloud/worker/` | Plano de control en **Cloudflare Workers + Durable Objects** (`NodeWatchdogDO` + `SupportHubDO`) conectado a GitHub Issues |
| `connectors/alexa-timers/` | Extensión Chrome MV3 para timers y carta del día |

---

## 3. Compilación y verificación local (Windows 11)

Requisitos fijados: **Go 1.27.4**, **Node.js 26.13.1**, **Wails CLI v3.1.0**, **golangci-lint v2.15.0**.

```powershell
# Actualizar código fuente
git pull origin main

# Verificación completa (golangci-lint, go vet, go test, npm ls, tsc --noEmit)
powershell -NoProfile -File scripts\verify.ps1

# Generar GatoCero-Setup.exe y respaldo portable ZIP en bin\beta\
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\bundle_beta.ps1

# Ejecutar la UI directo desde el código fuente
go run ./cmd/gato-cara
```

En Linux/WSL/CI también se validan pruebas con `-race` y compilación cruzada mediante `scripts/pilot1/verify.sh` y `scripts/check_rules.sh`.

---

## 4. Documentación modular relacionada

| Documento | Tema |
|---|---|
| [STATES_V2.md](STATES_V2.md) | Contrato oficial de estados (`AgentState` y `VisualState`), copy de UI y retención de 30 días |
| [ARQUITECTURA_V2_REALMS.md](ARQUITECTURA_V2_REALMS.md) | Hoja de ruta v2: Realms en Cloudflare, `CloudTransport` WebSocket Hibernation, catálogo firmado Ed25519, Sandbox `S1` y Anexo Colab |
| [MANIFIESTO.md](MANIFIESTO.md) | Edición puntual del Manifiesto Gato Cero |
