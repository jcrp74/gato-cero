# AGENTS.md — gato-cero-go

> **DESTINO ÚNICO: WINDOWS 11 x64.** Todo binario de este repo se ejecuta en Windows.
> `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`. Nada de rutas `/home`, `/tmp`, systemd,
> señales POSIX ni permisos `chmod` dentro del código del producto.

## Qué es
**Cazabugs determinista y canal de soporte técnico en tiempo real** para Windows, diseñado como un
compañero de escritorio amigable y transparente que brinda tranquilidad y seguridad al cliente
(invariantes C3/C4: nunca navega ni toca portales por su cuenta; sanitiza todo en origen).

- **Por qué vive en la PC + extensión de Chrome existente:** La plataforma principal (CRM/ERP) vive
  en la nube (**stack Cloudflare + servidor en Vultr**). Los aplicativos externos sin API oficial
  estable (**PedidosYa, Rappi, inDrive, Alexa**, entre otros conectores dinámicos) pueden cambiar
  rutas, selectores o esquemas en cualquier momento y requieren vivir en la PC del cliente mediante
  la extensión de Chrome ya existente.
- **Ciclo completo en tiempo real:** (1) Caza fallos reales de cualquier conector registrado y de la
  conexión con el CRM/ERP descartando falsas alarmas; (2) reporta vía `gato-core` → **Cloudflare
  Worker** → **GitHub** (donde viven los reportes, bugs conocidos y soluciones) y el plano de control
  Cloudflare/Vultr; (3) cuando se despliega una solución en tiempo real (`VerifyDeploy` / `PushNotice`
  / `SyncPolicy`), avisa al operador en lenguaje claro (*"traer el pescado"*) y recoge su confirmación.

## Lee antes de escribir código
1. `WAILS_V3_RULES.md` — reglas obligatorias; `scripts/check_rules.sh` las hace cumplir.
     sanitizer, control, ulid). Portar uno sin leer sus dependencias produce tipos inventados.

## Versiones fijadas (no cambiar sin commit propio y `verify` en verde)
| Herramienta | Versión |
|---|---|
| Go | 1.27.4 |
| Wails v3 (CLI y módulo) | v3.1.0 |
| `@wailsio/runtime` | 3.1.0 |
| TypeScript | 6.0.3 |
| Vite | 8.3.8 |
| golangci-lint | v2.15.0 |
| Node (local) | 26.13.1 LTS |

Wails v3.1.0 tiene bugs abiertos que nos afectan, sin corrección publicada (al 27/11/2026):
#6608 (EmitEvent llega a todas las ventanas), #6592 (GetAllScreens aborta el arranque),
#6587 (pánico al serializar), #6619 (eventos >8 KB se pierden). Mitigaciones en
`WAILS_V3_RULES.md`. Subir de versión solo cuando una versión semanal incluya sus PRs
(#6609, #6598, #6588).

## Arquitectura
- `internal/proto`, `internal/engine`: **solo biblioteca estándar**, cero I/O, reloj inyectado.
- `internal/store`, `probes`, `reporter`, `updater`, `ipc`: I/O. Lo específico de Windows va en
  archivos `*_windows.go` detrás de interfaces, con un doble falso para pruebas.
- `cmd/gato-core`: daemon sin ventana. **Es el único que envía reportes** (net/http → Worker).
- `cmd/gato-cara`: UI Wails (dos ventanas). Nunca habla con la red; solo con `gato-core` por IPC.
- `cmd/gato-nm-host`: puente Chrome Native Messaging (u32-LE por stdio).

## Verificación
- Linux/WSL/CI (compilando para Windows): `bash scripts/pilot1/verify.sh` (incluye `-race` y fuzz).
- Windows: `powershell -NoProfile -File scripts\verify.ps1` (sin `-race`: requiere cgo).
- Tests: `t.Parallel()`, sin `time.Sleep`; el tiempo siempre se inyecta.

## Prohibido
Secretos, tokens o nombres legales en archivos, commits o logs. Alias permitidos: JC, Renato, María.
Excepción (decisión de JC, 30/11/2026): el nombre legal de la empresa titular (Visor Perú E.I.R.L.) puede ir
solo en LICENSE, NOTICE, LICENCIA-COMERCIAL.md y CONTRIBUTING.md. Para nombres de personas la regla no cambia.
