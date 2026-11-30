# Wails v3.1.0 Cheatsheet (Firmas reales extraídas con `go doc`)

> Módulo fijado: `github.com/wailsapp/wails/v3 v3.1.0` | Frontend: `@wailsio/runtime@3.1.0`
> Compilación obligatoria: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64` (sin `-tags mcp`).

## 1. Aplicación y Servicios (`github.com/wailsapp/wails/v3/pkg/application`)

```go
func New(appOptions Options) *App
func Get() *App
func AssetFileServerFS(assets fs.FS) http.Handler
func BundledAssetFileServer(assets fs.FS) http.Handler
func NewService[T any](instance *T) Service
func NewServiceWithOptions[T any](instance *T, options ServiceOptions) Service
func RegisterEvent[Data any](name string)
func NewRGB(red, green, blue uint8) RGBA
func NewRGBA(red, green, blue, alpha uint8) RGBA
```

### `application.Options` y `application.WindowsOptions`
```go
type Options struct {
    Name           string
    Description    string
    Icon           []byte
    Services       []Service
    Assets         AssetOptions // Assets: AssetOptions{Handler: AssetFileServerFS(assets)}
    Windows        WindowsOptions
    SingleInstance *SingleInstanceOptions
    OnShutdown     func()
    ShouldQuit     func() bool
    ErrorHandler   func(err error)
}
type WindowsOptions struct {
    WndClass                      string
    DisableQuitOnLastWindowClosed bool   // mantiene gato-cara viva en bandeja
    WebviewUserDataPath           string
    WebviewBrowserPath            string // vacío = WebView2 Evergreen de Windows 11
    AdditionalBrowserArgs         []string
    UseVisualHosting              bool
}
```

### Métodos principales de `*application.App` y ciclo de vida de `Service`
```go
func (a *App) Run() error
func (a *App) Quit()
func (a *App) RegisterService(service Service)
func (a *App) OnShutdown(f func())
func (a *App) Context() context.Context

type ServiceStartup interface { ServiceStartup(ctx context.Context, options ServiceOptions) error }
type ServiceShutdown interface { ServiceShutdown() error }
```
> **Bug #6587:** métodos exportados de un `Service` solo reciben/devuelven structs simples serializables a JSON (sin canales, funciones, interfaces ni mapas con clave no-`string`).

## 2. Ventanas (`app.Window` — `*WindowManager` y `*WebviewWindow`)
```go
func (wm *WindowManager) NewWithOptions(windowOptions WebviewWindowOptions) *WebviewWindow
func (wm *WindowManager) GetByName(name string) (Window, bool)
func (wm *WindowManager) GetAll() []Window
```

### `WebviewWindowOptions` y `WindowsWindow` (`#corner` 112x108 y `#card` 408x644)
```go
type WebviewWindowOptions struct {
    Name, Title, URL           string // ej. URL: "/?view=corner" o "/#corner"
    Width, Height              int
    MinWidth, MinHeight        int
    MaxWidth, MaxHeight        int
    AlwaysOnTop, Frameless     bool
    DisableResize, Hidden      bool
    HideOnFocusLost            bool
    HideOnEscape               bool
    DefaultContextMenuDisabled bool
    BackgroundType             BackgroundType      // BackgroundTypeSolid, BackgroundTypeTranslucent
    BackgroundColour           RGBA
    InitialPosition            WindowStartPosition // WindowCentered, WindowXY
    X, Y                       int
    Windows                    WindowsWindow
    // PROHIBIDO por WAILS_V3_RULES.md: IgnoreMouseEvents
}
type WindowsWindow struct {
    BackdropType                      BackdropType
    DisableIcon, DisableMenu          bool
    Theme                             Theme
    DisableFramelessWindowDecorations bool
    HiddenOnTaskbar                   bool // true en #corner (sin barra de tareas)
}
```

### Métodos clave de `*WebviewWindow`
```go
func (w *WebviewWindow) Show() Window
func (w *WebviewWindow) Hide() Window
func (w *WebviewWindow) Focus()
func (w *WebviewWindow) Close()
func (w *WebviewWindow) SetPosition(x int, y int)
func (w *WebviewWindow) SetSize(width, height int) Window
func (w *WebviewWindow) SetAlwaysOnTop(b bool) Window
func (w *WebviewWindow) Bounds() Rect
func (w *WebviewWindow) IsVisible() bool
func (w *WebviewWindow) OnWindowEvent(eventType events.WindowEventType, cb func(event *WindowEvent)) func()
```
> **Bug #6592:** NO llamar a `app.Screen.GetAll()` / `GetPrimary()` durante el arranque; si se consulta después, proteger con fallback seguro.

## 3. Eventos (`app.Event` — `*EventManager`) y Bandeja (`app.SystemTray`)

```go
// Eventos Go -> Frontend y escuchas en Go
func (em *EventManager) Emit(name string, data ...any) bool
func (em *EventManager) EmitEvent(event *CustomEvent) bool
func (em *EventManager) On(name string, callback func(event *CustomEvent)) func()
func (em *EventManager) Off(name string)

// System Tray (app.SystemTray.New())
func (stm *SystemTrayManager) New() *SystemTray
func (s *SystemTray) SetIcon(icon []byte) *SystemTray
func (s *SystemTray) SetDarkModeIcon(icon []byte) *SystemTray
func (s *SystemTray) SetTooltip(tooltip string)
func (s *SystemTray) SetMenu(menu *Menu) *SystemTray
func (s *SystemTray) AttachWindow(window Window) *SystemTray
func (s *SystemTray) OnClick(handler func()) *SystemTray
func (s *SystemTray) Destroy()

// Menús (app.NewMenu() / application.NewMenu())
func (m *Menu) Add(label string) *MenuItem
func (m *Menu) AddCheckbox(label string, enabled bool) *MenuItem
func (m *Menu) AddSeparator()
```
> **Bugs #6608 y #6619:** `Emit` / `w.EmitEvent` llegan a **todas** las ventanas y pierden mensajes >8 KB. Mantener payloads **< 4 KB** e incluir siempre `"target": "corner" | "card"`; para snapshots grandes el frontend invoca un método Go enlazado.

## 4. Frontend (`@wailsio/runtime` 3.1.0, TypeScript 6.0.3)

```ts
import { Events, Call, Window } from "@wailsio/runtime";

// Suscripción con filtro obligatorio por ventana (#6608):
const off = Events.On("gato:state", (ev) => {
  if (ev.data?.target !== myTarget) return;
});
await Events.Emit("cara:ready", { target: myTarget });

// Llamada a servicios Go (preferir bindings generados con `wails3 generate bindings`):
const snap = await Call.ByName("main.CaraService.GetSnapshot");
await Window.Hide(); // opera sobre la ventana actual (`thisWindow`)
```
