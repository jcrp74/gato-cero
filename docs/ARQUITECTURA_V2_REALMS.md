# Gato Cero v2 — Arquitectura Modular: Realms, Latidos Escalables, Conectores Certificados y Sandbox

> **Documento de continuidad y diseño arquitectónico** (corte: 29/11/2026)  
> Destino del producto de escritorio: **Windows 11 x64** (`CGO_ENABLED=0 GOOS=windows GOARCH=amd64`).  
> Este documento consolida las decisiones técnicas, análisis de costos/topes y plan de acción para evolucionar **Gato Cero** hacia una plataforma base multi-conexión gobernada por **Realms**.
>
> **Lectura previa obligatoria en el repo:** `AGENTS.md`, `WAILS_V3_RULES.md`, `docs/STATES_V2.md`, `oracle/AGENTS_rust_original.md`.

---

## 1. Estado base del repositorio (punto de partida verificado)

Al momento de redactar este documento, la rama `main` cuenta con:
- **Contratos y máquina de estados determinista (`States v2`):** `internal/proto`, `internal/engine` (`NewForApps(policy, appIDs, startMs)` ya acepta listas dinámicas de `app_id`, y `RemotePolicy` ya define `AppThresholds` por app).
- **Daemon y UI desktop (`Go 1.27.4 + Wails v3.1.0 + TypeScript 6.0.3`):** `cmd/gato-core`, `cmd/gato-cara` (`#corner` + `#card`), `cmd/gato-nm-host`, `cmd/gato-setup`, `cmd/gato-uninstall`, histórico de 30 días de "pescados", dictado Win+H y verificación Ed25519 + A/B atomic swap implementada en `internal/updater/updater.go`.
- **Plano de control Cloudflare:** `cloud/worker/` con SQLite-backed Durable Objects (`NodeWatchdogDO` por estación y `SupportHubDO` global único) + integración GitHub App/Issues.
- **CI/CD automatizado en Windows:** `.github/workflows/windows.yml` compila y publica `GatoCero-Setup.exe` y `GatoCero-Beta-win11-x64.zip` en GitHub Releases (`beta-latest` en pushes a `main` y releases formales en tags `v*`) + portada en `README.md`.

### Cambios introducidos en la sesión del 29/11/2026 (sobre `main`)
- **`151edf1` — `.github/workflows/windows.yml`:** workflow ampliado a 2 jobs (`test` + `release`). Ejecuta `scripts/check_rules.sh`, `golangci-lint v2.15.0`, `go vet`, `go test` y `frontend typecheck`; luego instala `wails3@v3.1.0`, corre `scripts/bundle_beta.ps1`, genera `SHA256SUMS.txt`, sube los artifacts `GatoCero-win11-x64` y publica/actualiza la prerelease fija `beta-latest` en `main` (o release formal en tags `v*`). *(Verificado localmente `typecheck` y reglas; la corrida completa del workflow corre en GitHub Actions `windows-latest`)*.
- **`151edf1` — `README.md`:** portada tipo landing page en español con enlace directo a `releases/download/beta-latest/GatoCero-Setup.exe`, diagrama Mermaid de flujo en tiempo real, tabla de estados `States v2`, resumen de invariantes C1/C3/C4/C9, guía de instalación/compilación y mapa del repositorio.
- **Este documento — `docs/ARQUITECTURA_V2_REALMS.md`:** auditoría de preparación para apertura pública del repo, decisiones de arquitectura v2 (`R3`, `CloudTransport` H1/H2/H3, Ed25519 + Certum/SignPath, Sandbox `S1`), plan de acción en 4 paquetes y Anexo operativo de Google Colab.

### Qué acoplamientos impiden hoy escalar como plataforma base
1. **Conectores y clientes hardcodeados en múltiples capas:**
   - `internal/core/state.go` (`known` map) y `internal/core/contract.go` (`DisplayName`).
   - `internal/cara/contract.go` (`BuildViewModel`) y `frontend/src/sprites.ts` (`connectorBadgeSpec`).
   - `cloud/worker/src/hub.mjs` (`CLIENTS`, `GITHUB_REPO` global) y `cloud/worker/src/auth.mjs` (`GATO_NODES` en un JSON plano guardado como secreto).
2. **Latidos y polling HTTP cada 60 s:** `internal/core/sync.go` (`DefaultCloudPollMs = 60000`) ejecuta `PollWorkerCommands` (`GET /api/v1/nodes/{id}/commands`) cada minuto por cada PC, despertando Worker + `NodeWatchdogDO` aunque no exista ninguna novedad.
3. **Sin separación criptográfica de conectores curados vs experimentales:** la lista de conectores y `AllowedExtensionIDs` aún no está protegida por firma Ed25519 independiente del servidor.

---

## 2. Decisiones arquitectónicas tomadas

### 2.1 Realms en Cloudflare — Arquitectura Híbrida `R3` (Elegida)

Se evaluaron tres enfoques para aislar clientes, políticas, conectores aprobados y repos destino:
- **Descartado `R1` (Solo D1 stateless):** pierde las alarmas por nodo (`setAlarm()`) de `NodeWatchdogDO`, obliga a reescribir lógica ya endurecida en `logic.mjs` / `hub.mjs` y quema el cupo de escrituras diarias si persiste heartbeats en SQL.
- **Descartado `R2` (Solo Durable Objects sin D1):** consultar el estado de toda la flota obligaría a despertar N DOs o crear un cuello de botella en un DO maestro único.
- **Elegido `R3` (Híbrido: Cloudflare D1 + `RealmHubDO` + `NodeWatchdogDO`):**

```mermaid
flowchart TB
    PC["gato-core.exe (PC Cliente)"] <-->|"wss:// (H2 Hibernation) + HTTP fallback"| EDGE["Cloudflare Worker Router"]
    EDGE -->|"1. Auth / lookup cacheado"| D1["Cloudflare D1 (control_db)<br/>realms · nodes · connectors · node_index"]
    EDGE -->|"2. Estado vivo por estación"| NDO["NodeWatchdogDO<br/>id: realm_id:node_id"]
    NDO <-->|"3. Incidentes aislados por Realm"| RDO["RealmHubDO<br/>id: realm_id"]
    RDO <-->|"4. Issues & VerifyDeploy"| GH["GitHub Repo del Realm"]
```

**Reparto estricto de responsabilidades en `R3`:**
1. **Cloudflare D1 (`control_db`, 1 sola base de datos):** almacena metadatos administrativos de **baja frecuencia de escritura**:
   - `realms`: `realm_id`, `slug`, `mode` (`prod | sandbox`), `github_repo`, `github_authors`, `quiet_hours_json`, `policy_version`, `created_at`.
   - `connectors`: catálogo curado global/por realm (`connector_id`, `version`, `manifest_json`, `ed25519_sig`, `status`: `approved | sandbox_only | deprecated`).
   - `realm_connectors`: qué conectores aprobados tiene habilitados cada Realm.
   - `nodes`: `node_id`, `realm_id`, `token_sha256`, `status` (`active | revoked`), `agent_version`.
   - `enrollment_codes`: códigos efímeros de vinculación de un solo uso (`code_hash`, `realm_id`, `expires_at`, `used_at`).
   - `node_index`: última foto resumida (`node_id`, `realm_id`, `visual_state`, `last_seen_ms`, `agent_version`), **actualizada solo en transiciones de estado o cada intervalo largo**, nunca en cada ping sano. Sirve como índice SQL instantáneo para el futuro **Gato Cero Plus**.
2. **`NodeWatchdogDO` (instanciado como `${realm_id}:${node_id}`):**
   - Cachea en su almacenamiento interno la ficha del Realm y su `policy_version`. **Resultado: 0 consultas a D1 durante tráfico normal.**
   - Mantiene deadman timer, verificación de comandos C6, deduplicación por `event_id` y sesión de WebSocket hibernada.
3. **`RealmHubDO` (evolución de `SupportHubDO`, instanciado por `realm_id`):**
   - Aísla completamente incidentes, huellas, topes horarios de issues y avisos (`Para el cliente:`) entre clientes reales y frente a `dev-sandbox`.
   - Opcional futuro: si un conector global (`pedidosya`) falla simultáneamente en varios Realms, un evento agregador anónimo (C4) puede avisar a un canal interno de devs sin mezclar issues ni datos entre clientes.

**Costos y límites operativos de Cloudflare (a vigilar):**
- **Free Plan ($0/mes):** 100k req/día en Workers, 100k req/día en DOs (SQLite), D1 5M lecturas / 100k escrituras por día. **Riesgo crítico:** corte duro hasta las 00:00 UTC al exceder el límite diario. Aceptable solo para pruebas iniciales/sandbox; **no para producción con clientes**.
- **Workers Paid ($5 USD/mes fijos):** incluye 10M req/mes en Workers (+$0.30/M), 1M req/mes en DO (+$0.15/M) + 400,000 GB-s/mes, D1 25B lecturas / 50M escrituras por mes.
- **Optimización de Cron (`*/5 * * * *`):** no despertar todos los `RealmHubDO` en cada tick del cron. Mantener en D1 (o mediante `setAlarm()` autónomo dentro de cada `RealmHubDO`) qué Realms tienen issues abiertos o verificaciones pendientes y sincronizar solo esos.

---

### 2.2 Sistema de Latidos y Canal Bidireccional (`CloudTransport`: H1 → H2, con salida a H3)

Para eliminar el cuello de botella del polling cada 60 s sin perder compatibilidad:

1. **Abstracción obligatoria en `gato-core` (`CloudTransport`):**
   Desacoplar el transporte detrás de una interfaz Go (`SendEvent`, `PollOrListenCommands`, `Close`) para que `engine`, `store` y `cara` nunca dependan del protocolo de red.
2. **Etapa inmediata (`H1`, transición limpia):**
   - Eliminar el polling separado `GET /api/v1/nodes/{id}/commands` en reposo; el endpoint `POST /api/v1/telemetry` devuelve `{ok, policy_version, commands, diag_request}` en la misma respuesta HTTP.
   - Reducción inmediata del **50%** en requests a Worker y Durable Objects.
3. **Arquitectura objetivo (`H2` — Cloudflare Durable Objects WebSocket Hibernation):**
   - `gato-core` mantiene una conexión `wss://` persistente hacia `NodeWatchdogDO` usando la **WebSocket Hibernation API** (`ctx.acceptWebSocket(ws)` + `ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"))`).
   - **Propiedades económicas y técnicas verificadas:**
     - Los `ping/pong` gestionados por `setWebSocketAutoResponse` **no despiertan al Durable Object**, consumen **0 GB-s de duración** y **0 requests facturables**.
     - Los mensajes entrantes de datos WebSocket se facturan en Cloudflare con ratio **20:1** (1 millón de mensajes = 50,000 requests facturables).
     - Los comandos salientes hacia `gato-core` (`VerifyDeploy`, `PushNotice`, `SyncPolicy`, `dev_requested`) tienen costo **$0** y latencia **< 100 ms** en tiempo real.
     - `webSocketClose` / `webSocketError` detecta caídas reales de estación sin polling constante.
     - Mantiene `POST /api/v1/telemetry` como **fallback automático** si un proxy/firewall de tienda bloquea WebSockets.
   - **Escala esperada con H2:** 500–2,000+ PCs operando dentro de **~$5–$10 USD/mes** sin VPS adicionales que administrar.
4. **Válvula de escape futura (`H3` — Broker Go/NATS en Vultr):**
   - Si en escala masiva (>5,000 PCs o streaming continuo de métricas sub-segundo) conviniera salir de Cloudflare para la capa de latidos, un `nats-server` en Go (~15–30 MB RAM en Core NATS) sobre un VPS dedicado (~$5–$6/mes) se conecta implementando la misma interfaz `CloudTransport`, asumiendo entonces la operación 24/7, TLS y alta disponibilidad del VPS.

---

### 2.3 Certificación y Curación de Conectores (Ed25519) + Firma Windows

#### Capa 1: Certificación interna de conectores (`$0`, máxima integridad)
Reutilizar las primitivas `crypto/ed25519` + `SHA-256` ya implementadas en `internal/updater/updater.go`:

- **Clave raíz Ed25519 offline:**
  - La clave pública (`32 bytes`) se embebe como constante compilada dentro de `gato-core` (y `gato-cara` si valida manifiestos visuales).
  - La clave privada **nunca** reside en el repo, GitHub Actions, Cloudflare D1 ni el Worker. Solo vive en el entorno local del responsable de curación.
- **Contrato `SignedConnectorSpec`:**
  Cada conector aprobado por el equipo se serializa de forma canónica y se firma con Ed25519:
  ```json
  {
    "schema": 1,
    "connector_id": "pedidosya",
    "display_name": "PedidosYa",
    "badge": { "label": "PY", "bg": "#e11d48", "fg": "#ffffff" },
    "transport": "chrome_nm",
    "allowed_extension_ids": ["<crx-id-32-chars>"],
    "allowed_origins": ["https://partner.pedidosya.com"],
    "min_extension_version": "1.4.0",
    "cadence_sec": 75,
    "hunting_threshold_sec": 180,
    "version": 12,
    "expires_at": "2027-12-31T23:59:59Z",
    "scope": ["global"]
  }
  ```
  Envuelto en `{ "spec": <canonical_json>, "sha256": "...", "sig_ed25519": "..." }`.
- **Garantías:**
  - Aunque la BD D1 o el Worker fueran comprometidos, **ninguna estación de producción aceptará un conector no firmado** ni modificaciones a `allowed_extension_ids` (C9) o `allowed_origins` (C3).
  - `version` monótona + `expires_at` impiden ataques de rollback con manifiestos antiguos revocados.
  - Los nuevos conectores curados se activan remotamente por `SyncPolicy` sin recompilar ni reinstalar `GatoCero-Setup.exe`.

#### Capa 2: Firma Authenticode de binarios Windows (`GatoCero-Setup.exe`)
- **Hallazgo geográfico importante:** Microsoft **Azure Artifact Signing** (antes Trusted Signing) para certificados **Public Trust** **NO soporta organizaciones registradas en Perú ni Latinoamérica** (limitado a EE. UU., Canadá, UE/EEE, Reino Unido, Australia, NZ, Japón, Corea del Sur, Singapur, Suiza, Noruega e Israel).
- **Opciones reales desde Perú cuando supere ~12+ PCs:**
  1. **Certum Standard/OV Code Signing en la nube (`SimplySign`):** ~$99–$189 USD/año (~$75–$116/año en planes multianuales vía partners), sin token USB físico, compatible con CI/CD (`scripts/sign_binaries.ps1`).
  2. **SignPath Foundation ($0 / Gratis):** firma OV gestionada en HSM desde GitHub Actions **sin costo**, condicionada a que el repositorio firmado sea **Open Source** (licencia OSI aprobada y revisión de SignPath). Es viable si el agente cliente base vive en un repo público limpio y los conectores privados/nube en otro. *(30/11/2026: con la licencia elegida, PolyForm Noncommercial 1.0.0, que no es una licencia aprobada por la OSI, esta opción gratuita no aplica.)*

---

### 2.4 Canal Sandbox para Desarrolladores — Opción `S1` (Elegida)

**Principio innegociable:** *el binario de producción jamás debe aceptar flags (`--sandbox`), variables de entorno ni respuestas del servidor que desactiven la verificación de firmas.*

**Implementación por Go Build Tags (`//go:build !sandbox` vs `//go:build sandbox`):**
1. **Binario de Producción (`go build`, estándar en `GatoCero-Setup.exe`):**
   - Incluye solo `ProdCatalogPubKey`.
   - El código de modo sandbox queda excluido en compilación.
   - Rechaza conectores sin firma Ed25519 válida de producción.
2. **Binario Dev (`go build -tags sandbox`, compilado como artifact aparte `GatoCero-Sandbox.exe`):**
   - Incluye `SandboxCatalogPubKey` (y permite conectores locales experimentales en loopback).
   - **Anclado por código al Realm `dev-sandbox`:** no acepta tokens de clientes reales de producción ni envía incidencias a repos de clientes.
   - `gato-cara` muestra un distintivo visible `SANDBOX` para evitar cualquier confusión visual.
3. **Ciclo de vida de un conector nuevo:**
   1. Desarrollo y pruebas en vivo contra el Realm `dev-sandbox` (repo GitHub de ensayos).
   2. Auditoría de invariantes C3/C4/C9.
   3. Firma local offline con la clave de producción (`gatoctl sign-connector`).
   4. Publicación en D1 → propagación en caliente vía `SyncPolicy` a los Realms autorizados.

---

### 2.5 Vectores transversales obligatorios

1. **Provisionamiento de estaciones sin JSON manual:**
   Añadir flujo de **`enrollment_code`** de un solo uso (ej. `XXXX-9999`, vigencia 15 min) generado desde el plano de control para un Realm. El wizard de `gato-cara` (o parámetro del instalador) canjea el código vía HTTPS por `{node_id, realm_id, station_token}` y lo sella con Windows DPAPI (`internal/store`). Se conserva `estacion.json` como vía alternativa para despliegues desatendidos.
2. **Protección contra Thundering Herd:**
   Todo loop de reconexión (`CloudTransport`) y `FlushRingBuffer` en `gato-core` debe implementar **Exponential Backoff + Jitter aleatorio** para evitar picos simultáneos tras caídas regionales de internet o Cloudflare.
3. **Versionado de contrato y Auto-Actualización (`updater.go`):**
   Incluir `protocol_version` y `min_agent_version` en el handshake y en `SignedConnectorSpec`. Si un cliente antiguo requiere actualización para leer nuevos conectores, coordinarlo con `StageUpdate` + `updater.go` (A/B + verificación de salud).
4. **Meta-salud del agente (observabilidad ligera):**
   Emitir un resumen diario compacto (sin PII): versión de `gato-core`/`gato-cara`, versiones activas de extensiones Chrome, conteo de reinicios WebView2/C1 y descartes del `DiskRingBuffer`.
5. **Preparación para apertura pública del repo y futuro "Gato Cero Plus":**
   - Antes de convertir el repo en público:
     - Sacar todo rastro de clientes/repos reales (nombres de clientes y repos de CRM) de código/configuración hacia Realms en D1 o variables de entorno.
     - Retirar o purgar documentos internos con rutas locales y enlaces privados (`HANDOFF.md`, `TRASPASO.md`, `docs/ENTREGA_ANTIGRAVITY.md`, `docs/DOSSIER_MAESTRO_extracto.md`, `docs/informe-nocturno.html`).
     - Ejecutar escaneo completo de historial Git (`gitleaks detect`) y reescribir historial si hubiera restos antiguos.
     - Añadir `LICENSE`, `SECURITY.md` y protección de rama en `main` + aprobación obligatoria de workflows en PRs de forks.
   - **Base de "Gato Cero Plus":** SPA futura en **Cloudflare Pages** protegida con **Cloudflare Zero Trust Access** (**$0/mes hasta 50 usuarios/devs** sin cargos automáticos), leyendo el índice `node_index` en D1 + estado en vivo de `NodeWatchdogDO` / `RealmHubDO` (arrancando su prototipo sobre `/api/v1/ctl/realms/dev-sandbox/overview`).

---

## 3. Plan de acción por paquetes para Claude

> **Regla operativa:** mantener `AGENTS.md` y `WAILS_V3_RULES.md` intactos en cada paquete (solo biblioteca estándar en `proto`/`engine`, `CGO_ENABLED=0`, 2 ventanas Wails v3, sin `IgnoreMouseEvents`, sin `fetch` externo en `frontend/`).

### Paquete 1 — Catálogo dinámico de conectores en el cliente (`proto`, `engine`, `core`, `cara`, `frontend`)
- **Objetivo:** eliminar todo hardcodeo de conectores (`pedidosya`, `rappi`, `indrive`, `alexa` y el CRM del cliente) en lógica y UI.
- **Alcance:**
  - Definir `ConnectorSpec` (`ID`, `DisplayName`, `BadgeLabel`, `BadgeBg`, `BadgeFg`, `Transport`, `AllowedExtensionIDs`, `AllowedOrigins`, `MinExtensionVersion`, `CadenceSec`, `HuntingThresholdSec`) en `internal/proto`.
  - Sustituir `known` map (`internal/core/state.go`), `CanonicalAppID`/`DisplayName` (`internal/core/contract.go`) y `connectorBadgeSpec` (`frontend/src/sprites.ts`) por lectura dinámica desde la política activa (manteniendo compatibilidad de migración con `prefs.json` existentes).
  - En `engine.StateEngine`, actualizar dinámicamente la lista de apps monitoreadas al recibir una nueva política vía `SyncPolicy` sin perder estado de apps que permanecen activas.
- **Verificación:** `scripts\verify.ps1`, `scripts/check_rules.sh`, tests con N conectores arbitrarios (0 menciones fijas requeridas en `cara`/`frontend`).

### Paquete 2 — Certificación Ed25519 de conectores y canal `S1` (`sandbox` build tag)
- **Objetivo:** blindar la curación de conectores y separar compilación de producción vs desarrollo.
- **Alcance:**
  - Crear `internal/proto/catalog_verify.go` (go puro, `crypto/ed25519` + `crypto/sha256`, reloj inyectado para validar `expires_at` y versión monótona).
  - Separar llaves públicas y política de aceptación mediante `//go:build !sandbox` (`ProdCatalogPubKey`, firma obligatoria) vs `//go:build sandbox` (`SandboxCatalogPubKey`, anclado a `dev-sandbox`, flag visual `IsSandbox` en `CoreSnapshot`).
  - Añadir subcomando/herramienta CLI (`cmd/gato-sign` o dentro de `cloud/gatoctl`) para generar pares de claves Ed25519 y firmar archivos `ConnectorSpec`.
  - Actualizar `.github/workflows/windows.yml` para compilar también el artifact `GatoCero-Sandbox.exe` (como artifact interno de Actions, no en Release pública de clientes).
- **Verificación:** tests de firma válida, firma alterada, firma expirada, downgrade de versión y rechazo de conectores sin firma en build sin `-tags sandbox`.

### Paquete 3 — Realms en Cloudflare Worker (`D1` + `RealmHubDO` + `H1` consolidado)
- **Objetivo:** reemplazar `GATO_NODES` y `CLIENTS` estáticos por Realms aislados en D1 y consolidar requests.
- **Alcance:**
  - Definir migración SQL D1 (`realms`, `nodes`, `connectors`, `realm_connectors`, `enrollment_codes`, `node_index`) y añadir binding `CONTROL_DB` en `cloud/worker/wrangler.toml`.
  - Refactorizar `SupportHubDO` → `RealmHubDO` (`idFromName(realmId)`) con `github_repo`, `github_authors` y límites por Realm; enrutar webhooks de GitHub por `repository.full_name` hacia el Realm propietario.
  - Migrar `NodeWatchdogDO` a ID compuesto `${realm_id}:${node_id}` con caché local de política/realm.
  - Consolidar `{commands, policy_version}` en la respuesta de `POST /api/v1/telemetry` (reducción del 50% en invocaciones DO) + implementar `Exponential Backoff + Jitter` en `internal/core/sync.go` y `internal/reporter`.
  - Crear el Realm `dev-sandbox` y endpoint `GET /api/v1/ctl/overview` leyendo `node_index` de D1.
- **Verificación:** suite `cloud/worker/test/*.test.mjs` con tests de aislamiento entre Realms (ningún webhook/issue/token de Realm A puede leer o mutar Realm B) + test Go de backoff/jitter y consolidación de ack.

### Paquete 4 — Transporte `CloudTransport` con WebSocket Hibernation (`H2`) + `enrollment_code`
- **Objetivo:** llevar los latidos a escala de cientos/miles de nodos en tiempo real (<100 ms) con costo mínimo.
- **Alcance:**
  - Extraer interfaz `CloudTransport` en `internal/reporter` con implementación `WebSocketTransport` (handshake `wss://`, keepalive con ping/pong compatible con `setWebSocketAutoResponse`, fallback automático a HTTP `POST /telemetry`).
  - Implementar en `NodeWatchdogDO` la **WebSocket Hibernation API** (`ctx.acceptWebSocket`, `ctx.setWebSocketAutoResponse`, `webSocketMessage`, `webSocketClose`).
  - Añadir flujo `POST /api/v1/enroll` (canje de `enrollment_code` de un solo uso por token de estación) en Worker y en el wizard inicial de `gato-cara`.
- **Verificación:** pruebas de hibernación/reconexión, corte abrupto de socket → alarma deadman, fallback HTTP cuando WebSocket falla, y test de `enrollment_code` expirado/reutilizado.

---
