# Estados v2 — Contrato de Gato Cero

> Evolución deliberada respecto a `oracle/gato-proto` (que se conserva en solo lectura como referencia histórica de Rust).
> Diseñado para optimizar dos vectores: **(1) escala automática sin peso acumulado** y **(2) satisfacción del cliente con mínimo consumo de recursos, atención y tokens**.

## 1. Estados de máquina (`AgentState`)

Prioridad global: `OFFLINE > NEEDS_YOU > HUNTING > PROWLING > ALL_CLEAR` (con excepción de `QuietHours` / `StoreClosedToday` frente a `NEEDS_YOU` real).

| Estado v2 (wire) | Alias legado v1 (aceptado en `UnmarshalText`) | Semántica | Red / Tokens |
|---|---|---|---|
| `ALL_CLEAR` | `HEALTHY` | Evidencia fresca de que todos los latidos activos están saludables. | Heartbeat normal |
| `PROWLING` | `RECOVERING` | **Incertidumbre / vigilancia pasiva (no-bug).** Cualquier situación donde no se puede asegurar `ALL_CLEAR` ni confirmar fallo (arranque, tropiezo aislado, confirmación pendiente). | **0 alertas, 0 ruido** |
| `HUNTING` | `HUNTING` | **Canal bidireccional de fallo/diagnóstico.** Un solo estado con `hunting_origin`: `local_alert` (fallo confirmado desde la PC hacia devs) o `dev_requested` (solicitud de diagnóstico desde devs hacia la PC vía respuesta de heartbeat). | Envío acotado y sanitizado C4 |
| `NEEDS_YOU` | `NEEDS_HUMAN` | Requiere acción puntual del cliente (ej. sesión vencida). Invariante C3: solo enfoca la pestaña, nunca toca portales. | 0 navegación |
| `OFFLINE` | `OFFLINE` | Sin conexión a internet confirmada (> umbral). Cola local en `DiskRingBuffer`. | Cola local |

## 2. Estados visuales (`VisualState`)

Agrega dos estados visuales explícitos sobre `AgentState`:

- **`STORE_CLOSED`** (separado de `OFFLINE`): gato durmiendo **a color y ronroneando**, sin ícono de error. Se activa cuando `StoreClosedToday` o `QuietHours` silencian el estado sin pérdida real de internet.
- **`OFFLINE`**: gato durmiendo **a color, sin ronroneo**, con el **ícono clásico de Wi-Fi rojo con símbolo de prohibido** (canvas + tray).
- **`FISH`**: *"Te traje algo"* (Solución = Novedad). Cada entrega se guarda en el **Histórico de Pescados** (retención fija de **30 días**, máx. 50 entradas) para calificación diferida tras probar la solución, con recordatorio único no intrusivo al cierre de jornada (`StoreClosedToday` / `QuietHours`).

## 3. Copy oficial de UI

- `ALL_CLEAR` → `"Todos los latidos saludables"`
- `FISH` → `"Te traje algo"`
- `PROWLING` → Gato atento/agazapado, pasivo
- `HUNTING` → Error encontrado (servicio caído) / cazando solución (recopilación de datos para desarrolladores)
- `NEEDS_YOU` → `"Vamos a <App>!"` (C3: sin tocar portales)
