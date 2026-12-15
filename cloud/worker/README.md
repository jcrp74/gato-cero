# Worker de Gato Cero: conexión con GitHub Issues

## Qué hace
| Momento | Acción |
|---|---|
| Fallo detectado | Busca el problema conocido por su huella `app/código/versión`. Si existe, anota la estación (un comentario la primera vez). Si no, abre un issue con `gato-cero`, `nuevo`, `error`, la etiqueta del cliente y `critico` cuando corresponde. |
| Botón de reportar | Cada reporte es un issue con CRM, parte, urgencia, qué pasó y fecha, más estación y detalle técnico. |
| Cierre como completado | `nuevo`/`en-proceso`/`en-despliegue` se cambian por `resuelto`; cada estación afectada comprueba. Tres fallos reabren el issue. |
| Aviso al cliente | Solo si un autor de `GATO_AUTHORS` escribió un comentario que empieza con `Para el cliente:` (las líneas con `- ` son pasos). Un aviso de un cierre anterior no se reutiliza: tras reabrir, escribe uno nuevo. |
| Cierre como descartado o duplicado | `no-se-hace`. Duplicado: comentar `Duplicado de #N`. |
| Reaparece tras comprobado | Reabre el mismo issue. |
| Opinión negativa | Reabre, solo si el issue afecta a esa estación. La positiva no cierra nada. |

Problema conocido escrito a mano: etiqueta `gato-cero` y en el cuerpo `<!-- gato:fp=rappi/CAPTURE_ROT -->`.

## Configuración
Variables en `wrangler.toml`: `GITHUB_REPO`, `GATO_AUTHORS`, `GATO_MAX_NEW_ISSUES_PER_HOUR`, `DEADMAN_SILENCE_MIN`.

Secretos (`wrangler secret put NOMBRE`):

| Nombre | Contenido |
|---|---|
| `GATO_NODES` | JSON de huellas de estaciones (`node new-node-token.mjs`) |
| `GATO_CTL_TOKEN` | clave del plano de control |
| `GITHUB_APP_ID` | client ID de la GitHub App |
| `GITHUB_APP_PRIVATE_KEY` | contenido del archivo `.pem` (PKCS#1 o PKCS#8) |
| `GITHUB_WEBHOOK_SECRET` | secreto del webhook de la App |
| `WHATSAPP_WEBHOOK_SECRET` | opcional, avisos del taller |

GitHub App: permiso de repositorio **Issues: read and write**; eventos **Issues** e **Issue comment**;
webhook en `https://<worker>/api/v1/webhooks/github`; instalada solo en el repo de `GITHUB_REPO`.

Estado: `GET /api/v1/ctl/health`. Repaso manual: `POST /api/v1/ctl/sync` (corre solo cada 5 minutos).

### Realms: una central, un realm por CRM (29/11/2026)
Sin `GATO_REALMS` todo funciona como arriba («modo único»). Con `GATO_REALMS` (secreto, para que el repo no nombre clientes):

```json
{"ejemplo": {"name": "Restaurante Ejemplo", "label": "crm", "repo": "dueño/repo-del-crm", "authors": "usuario-gh",
             "hours": "lun-sab 10:00-22:00; dom 09:00-18:00",
             "badge": {"label": "RE", "bg": "#0f766e", "fg": "#ffffff"},
             "connectors": [{"id": "pedidosya"}, {"id": "rappi"}, {"id": "alexa"}]}}
```

- Cada realm tiene su registro central (Durable Object `realm:<id>`), su repo de issues y su propia GitHub App, con
  sus secretos de sufijo `__<ID>`: `GITHUB_APP_ID__EJEMPLO`, `GITHUB_APP_PRIVATE_KEY__EJEMPLO`,
  `GITHUB_WEBHOOK_SECRET__EJEMPLO` (opcional `GITHUB_APP_INSTALLATION_ID__EJEMPLO`). Un realm nunca usa los secretos
  sin sufijo ni los de otro realm. Con el límite de 128 variables por Worker alcanza para unos 40 realms.
- Las estaciones dicen su realm en `GATO_NODES` (`{"node": "caja-1", "realm": "ejemplo"}`); su libreta es
  `<realm>:<estación>`, así dos realms pueden tener una estación con el mismo nombre.
- Webhook de la App de cada realm: `https://<worker>/api/v1/webhooks/github/<id>`.
- Alta de la App: `GET /api/v1/setup/github?s=<GATO_SETUP_STATE>&realm=<id>`; el código se recoge con
  `GET /api/v1/ctl/setup/github?realm=<id>`.
- Plano de control: `GET /api/v1/ctl/realms`; `?realm=<id>` en `issues`, `health` y `sync`; estaciones como
  `/api/v1/ctl/nodes/<realm>:<estación>/status`.
- Horario (`hours`, del realm o de la estación): `"10:00-22:30"` todos los días, o por días:
  `"lun-sab 10:00-22:00; dom 09:00-18:00"` (hora de Lima). Fuera de horario, una PC apagada no abre issue.
- Ajustes puntuales sin reescribir `GATO_REALMS`: secreto `GATO_REALM_OVERRIDES`, JSON por realm, p. ej.
  `{"ejemplo": {"allow_store_control": true}}`. Se aplica encima de `policy` al armar la política del realm. Solo
  acepta claves de la lista cerrada (hoy `allow_store_control`, booleano); si falta o el JSON no sirve, se ignora.
- Autores (`authors`): solo ellos pueden escribir «Para el cliente:». No hay autor por defecto: un realm sin
  `authors` (y sin `GATO_AUTHORS`) no manda avisos al cliente.
- Perfil visible en la PC (`name`, `badge`, `connectors`, y ajustes de política en `policy`): la PC no trae ningún
  cliente escrito. `GET /api/v1/ctl/nodes/<realm>:<estación>/realm-policy` muestra la política que recibiría la
  estación y `POST` la encola como `sync_policy` (política completa: los valores por defecto más el perfil del realm,
  así una PC con un programa anterior no queda con umbrales en cero). Sin perfil, la PC muestra «CRM» y el id de la
  estación.

## Límites conocidos
- El servidor quita correos, enlaces, claves y números largos; no reconoce nombres ni direcciones.
- El programa de la PC todavía no envía campos separados de zona y urgencia: la urgencia crítica se deduce de «No entran pedidos».
- El taller todavía no envía sus avisos a este Worker.
