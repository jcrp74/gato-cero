# WAILS_V3_RULES.md

> Destino único: **Windows 11 x64**. Estas reglas son obligatorias. `scripts/check_rules.sh`
> falla el build si detecta una violación de las marcadas con **[auto]**.

## 1. Solo Wails v3 — nada de v2
- **[auto]** Prohibido importar `github.com/wailsapp/wails/v2` o cualquier `.../v2/pkg/runtime`.
- **[auto]** Prohibido `wails.Run(`, `runtime.EventsEmit`, `runtime.EventsOn` y la carpeta `wailsjs/`.
- Usar la API v3: `application.New(application.Options{...})`, `app.Window.NewWithOptions(...)`,
  servicios registrados con `application.NewService(...)`, eventos con `app.Event.Emit`.
- Si dudas de una firma, mira el código del módulo en `$(go env GOMODCACHE)/github.com/wailsapp/wails/v3@v3.1.0/`
  o genera un ejemplo con `wails3 init -n tmp -t vanilla-ts` fuera del repo. **No escribas de memoria.**
- Bindings: `wails3 generate bindings`; el frontend importa de `@wailsio/runtime` 3.1.0.

## 2. Compilación
- **[auto]** `CGO_ENABLED=0` siempre. Build: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`.
- **[auto]** Prohibido `-tags mcp` (servicio MCP de Wails) en builds de producción y en scripts de release.
- Sin dependencias C. WebView2 es el de Windows 11 (Evergreen); no se empaqueta.

## 3. Ventanas
- Exactamente 2 ventanas:
  - `#corner`: `112x108`, sin marco, siempre encima, sin barra de tareas.
  - `#card`: `408x644`, sin marco.
- **[auto]** Prohibido `IgnoreMouseEvents` (ventanas transparentes que dejan pasar clics):
  el área clicable se controla con el tamaño de la ventana, no con transparencia.
- **#6608**: `EmitEvent` llega a todas las ventanas. Todo payload de evento lleva
  `"target": "corner" | "card"` y el frontend descarta los que no son suyos.
- **#6592**: no llamar a la API de pantallas (`Screens`) en el arranque; si se necesita,
  manejar el error y usar un valor por defecto.
- **#6587**: métodos enlazados solo devuelven structs simples serializables (sin canales,
  funciones, interfaces ni mapas con claves no-string).
- **#6619**: eventos pequeños (< 4 KB). Para datos grandes, el frontend los pide con una llamada.

## 4. Red y reportes
- **[auto]** El frontend (`frontend/`) no hace `fetch` a hosts externos.
- Solo `cmd/gato-core` envía reportes, con `net/http`, al Cloudflare Worker. El Worker tiene el
  token de GitHub; **ningún secreto vive en la PC**. Si WebView2 falla, el reporte sigue saliendo.

## 5. Instalación
- Binarios en `%LOCALAPPDATA%\Programs\GatoCero\`; configuración en `HKCU` (nunca `HKLM`,
  nunca requiere administrador).
- Rutas siempre con `os.UserConfigDir()`, `os.Getenv("LOCALAPPDATA")` o `filepath.Join`;
  **[auto]** prohibido codificar `C:\Users\...` o `/home/...` en el código.
