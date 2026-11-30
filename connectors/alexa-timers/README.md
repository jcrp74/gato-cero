# Puente Alexa: timers y carta del día → migajas

Cartucho para el equipo. Es una extensión de Chrome (MV3) que lee los timers que el personal pide por voz al Echo ("Alexa, pon un temporizador de pan de 10 minutos") y la lista de stock de la carta del día ("Alexa, quita cuchareable oreo de la lista stock"). Cada cambio se manda a la nube como un evento. Usa la API interna de Alexa con la sesión de Amazon del navegador, igual que los puentes de PedidosYa y Rappi.

**Empezar por [ENTREGA.md](ENTREGA.md).**

- Investigación, riesgos y fuentes: [docs/INVESTIGACION.md](docs/INVESTIGACION.md)
- Contrato de eventos, D1, integración y fase 2: [docs/ESPECIFICACION.md](docs/ESPECIFICACION.md)
- Normalizador de nombres (voz ↔ catálogo): [docs/NORMALIZADOR.md](docs/NORMALIZADOR.md)

## Estado (v0.4.0, 22 nov 2026)

| Parte | Estado |
|---|---|
| `core.js` (detección de cambios en timers y listas) | Hecho y **probado**: 25/25 pruebas en `tests/test.html` |
| Timers (creado, pausa, reanudación, terminado, cancelado) | **Probado en vivo** con un Echo Dot de pruebas |
| Lista de stock: lectura, eventos `stock.*`, panel de edición desde la PC | **Probado en vivo** (lectura, agotado y escritura desde el panel) |
| Calibración de nombres para voz | Probado con la vista previa simulada; falta usarla en vivo con la carta real |
| TTS y anuncios | Probados en vivo en español (`es-US`). El envío desde la nube es de la fase 2. |
| Worker de ingesta + esquema D1 | Ejemplo de referencia, para adaptar a la app real |
| Normalizador (nube) | Solo especificado (`docs/NORMALIZADOR.md`), a implementar por el enjambre |
| Consumo | Unos 9,8 KB y 0,4 s por consulta de timers cada 30 s, más una consulta de lista por minuto |

## Prueba con el Alexa de pruebas (30–45 min)

1. **Cargar la extensión:** `chrome://extensions` → activar "Modo de desarrollador" → "Cargar descomprimida" → elegir la carpeta `extension/`. Usar un perfil de Chrome dedicado al negocio.
2. **Iniciar sesión en Amazon** en ese perfil, con la cuenta donde está registrado el Alexa de pruebas: `https://www.amazon.com` (y abrir `https://alexa.amazon.com` si todavía carga). El inicio de sesión y el 2FA los hace una persona.
3. **Opciones** (clic derecho en el ícono → Opciones): por ahora basta con dejar `amazonPage = amazon.com`. El endpoint puede quedar vacío; los eventos se acumulan en la bandeja.
4. **Diagnóstico** (clic en el ícono → "Ejecutar diagnóstico"): deben salir ✔ "Token CSRF", "Dispositivos" y "Notificaciones".
5. Decir **"Alexa, pon un temporizador de pan de dos minutos"** → "Consultar ahora" → en "Últimos eventos" debe aparecer `timer.created` con `label: "pan"`. Esperar a que suene → `timer.finished`.
6. Recorrer la lista de verificación de [docs/INVESTIGACION.md §7](docs/INVESTIGACION.md) y anotar los resultados ahí mismo.
7. **Probar la voz:** elegir el dispositivo → "Hablar" / "Anuncio".

Si el paso 4 falla con `auth`, la sesión web normal no le sirve a Amazon para esta API. Ver "Plan B" en la investigación (§4.B).

## Conectar a la nube

1. `wrangler d1 execute <DB> --remote --file=cloud/schema.sql`
2. Montar `cloud/worker-ingest.example.js` (o su lógica dentro de la app existente) en `POST /alexa/events`, con el secreto `ALEXA_TOKENS = {"<token>":"mi-negocio"}`.
3. En Opciones: `endpointUrl` y `token`. Chrome pedirá permiso para ese dominio.

## Pruebas

- Detección de cambios: abrir `tests/test.html` en Chrome.
- Sintaxis de todos los archivos: abrir `tests/syntax.html` con un navegador que permita leer `file://` (o servir la carpeta).
- Sin interfaz (Windows, Edge):
  ```powershell
  & "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe" --headless=new --allow-file-access-from-files --dump-dom "file:///RUTA/alexa-timers/tests/test.html"
  ```
  El `<title>` del resultado dice `PASS 24/24`.

## Reglas para quien lo mantenga

- Si Amazon cambia algo, el arreglo va en `alexa-client.js` (rutas y cabeceras) o en `core.js → normalizeTimer` (nombres de campos). En ese caso, agregar una prueba en `tests/core.test.js` con el JSON nuevo.
- Nunca registrar ni mostrar valores de cookies o del csrf. El diagnóstico solo muestra nombres.
- Solo se envían timers y la lista configurada. Las alarmas, los recordatorios y las otras listas personales de la cuenta se descartan.
- Tras cambiar archivos, recargar la extensión en `chrome://extensions` (el service worker no se actualiza solo).
