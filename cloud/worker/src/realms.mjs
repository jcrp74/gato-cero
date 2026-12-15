/**
 * Gato Cero — realms: un realm por CRM, todos en una sola central (decisión de JC, 29/11/2026).
 *
 * Sin GATO_REALMS la central funciona como antes («modo único»): un solo repo (GITHUB_REPO), una sola
 * App de GitHub (GITHUB_APP_*), una sola libreta central ("hub") y las estaciones por su nombre.
 *
 * Con GATO_REALMS (secreto, JSON; nunca en wrangler.toml, para que el repo no nombre clientes):
 *   {"ejemplo": {"name": "Restaurante Ejemplo", "label": "crm", "repo": "dueño/repo", "authors": "usuario-gh",
 *                "hours": "lun-sab 10:00-22:00; dom 09:00-18:00",
 *                "badge": {"label": "RE", "bg": "#0f766e", "fg": "#ffffff"},
 *                "connectors": [{"id": "pedidosya"}, {"id": "rappi"}], "policy": {"peak_hours": [...]}}}
 * name, badge y connectors llegan a la pantalla de la PC con la política del realm
 * (POST /api/v1/ctl/nodes/:id/realm-policy). Sin ellos la PC muestra un nombre genérico.
 * Cada realm tiene sus propios secretos de GitHub, con el sufijo de su id en mayúsculas:
 *   GITHUB_APP_ID__EJEMPLO, GITHUB_APP_PRIVATE_KEY__EJEMPLO, GITHUB_WEBHOOK_SECRET__EJEMPLO
 *   (opcionales: GITHUB_APP_INSTALLATION_ID__EJEMPLO, GITHUB_TOKEN__EJEMPLO para ensayos).
 * Un realm nunca usa los secretos sin sufijo ni los de otro realm.
 * Las estaciones (GATO_NODES) dicen su realm con "realm" (o, como antes, "client").
 */

export const REALM_ID_RE = /^[a-z][a-z0-9-]{0,31}$/;
const SECRET_KEYS = [
  "GITHUB_APP_ID",
  "GITHUB_APP_PRIVATE_KEY",
  "GITHUB_APP_INSTALLATION_ID",
  "GITHUB_WEBHOOK_SECRET",
  "GITHUB_TOKEN",
];

/** Lista de realms declarados; {} en modo único o si el JSON no sirve. */
export function realmRegistry(env = {}) {
  if (!env.GATO_REALMS) return {};
  try {
    const parsed = JSON.parse(env.GATO_REALMS);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const out = {};
    for (const [id, cfg] of Object.entries(parsed)) {
      if (REALM_ID_RE.test(id) && cfg && typeof cfg === "object" && typeof cfg.repo === "string") out[id] = cfg;
    }
    return out;
  } catch {
    return {};
  }
}

export function multiRealm(env = {}) {
  return Object.keys(realmRegistry(env)).length > 0;
}

/** Realm por defecto: GATO_DEFAULT_REALM si existe, si no el primero; "default" en modo único. */
export function defaultRealm(env = {}) {
  const ids = Object.keys(realmRegistry(env));
  if (!ids.length) return String(env.GATO_DEFAULT_REALM || "default");
  return ids.includes(env.GATO_DEFAULT_REALM) ? env.GATO_DEFAULT_REALM : ids[0];
}

/** Realm de una estación según su ficha de GATO_NODES. */
export function realmOfEntry(env, entry) {
  const id = String(entry?.realm || entry?.client || "");
  if (!multiRealm(env)) return id || defaultRealm(env);
  return realmRegistry(env)[id] ? id : null;
}

export function realmExists(env, realm) {
  return multiRealm(env) ? Boolean(realmRegistry(env)[realm]) : true;
}

const suffix = (realm) => `__${String(realm).toUpperCase().replace(/-/g, "_")}`;

/**
 * Variables con las que trabaja un realm. En modo único devuelve env tal cual.
 * En multi-realm, repo, autores y secretos de GitHub salen solo de ese realm.
 */
export function realmEnv(env = {}, realm) {
  const registry = realmRegistry(env);
  const cfg = registry[realm];
  if (!Object.keys(registry).length) return env;
  const out = { ...env };
  for (const key of SECRET_KEYS) {
    const v = cfg ? env[`${key}${suffix(realm)}`] : undefined;
    if (v) out[key] = v;
    else delete out[key];
  }
  out.GITHUB_REPO = cfg ? cfg.repo : "";
  out.GATO_AUTHORS = (cfg && cfg.authors) || env.GATO_AUTHORS || "";
  out.GATO_REALM = realm;
  out.GATO_REALM_NAME = (cfg && cfg.name) || realm;
  out.GATO_REALM_LABEL = (cfg && cfg.label) || "";
  out.GATO_REALM_HOURS = (cfg && cfg.hours) || "";
  return out;
}

/** Nombre de la libreta central del realm. En modo único sigue siendo "hub" (compatibilidad). */
export function hubName(env, realm) {
  return multiRealm(env) ? `realm:${realm}` : "hub";
}

/** Nombre de la libreta de una estación. Dos realms pueden tener una estación con el mismo nombre. */
export function nodeName(env, realm, nodeId) {
  return multiRealm(env) ? `${realm}:${nodeId}` : String(nodeId);
}

/** Ficha que recibe la libreta de una estación: realm, cliente (= realm) y horario. */
export function nodeMeta(env, realm, entry) {
  const cfg = realmRegistry(env)[realm];
  return {
    realm,
    client: multiRealm(env) ? realm : entry?.client || realm,
    hours: entry?.hours || cfg?.hours || null,
  };
}

/**
 * Política por defecto de la PC (espejo de proto.DefaultRemotePolicy en Go). Se manda completa para que
 * una estación con un programa anterior (que reemplaza la política entera) no quede con umbrales en cero.
 */
export const DEFAULT_STATION_POLICY = Object.freeze({
  version: 1,
  app_thresholds: [
    { app_id: "pedidosya", expected_cadence_sec: 75, hunting_threshold_sec: 180 },
    { app_id: "rappi", expected_cadence_sec: 200, hunting_threshold_sec: 900 },
    { app_id: "indrive", expected_cadence_sec: 120, hunting_threshold_sec: 600 },
    { app_id: "alexa", expected_cadence_sec: 30, hunting_threshold_sec: 180 },
  ],
  peak_hours: [
    { start_hour: 12, start_minute: 0, end_hour: 16, end_minute: 0 },
    { start_hour: 19, start_minute: 0, end_hour: 20, end_minute: 0 },
  ],
  offline_threshold_sec: 20,
  worker_stall_ms: 10000,
  worker_stall_pings: 3,
  capture_rot_confirmations: 2,
  healthy_confirmations: 2,
  telemetry_window_sec: 60,
  allowed_extension_ids: [],
  allowed_chrome_profiles: [],
});

const BADGE_LABEL_RE = /^[\p{L}\p{N}]{1,3}$/u;
const COLOR_RE = /^#[0-9a-fA-F]{3,8}$/;
const CONNECTOR_ID_RE = /^[a-z][a-z0-9_-]{0,31}$/;

function cleanBadge(b) {
  if (!b || typeof b !== "object") return undefined;
  const label = String(b.label || "").trim();
  if (!BADGE_LABEL_RE.test(label)) return undefined;
  const out = { label };
  if (COLOR_RE.test(String(b.bg || ""))) out.bg = b.bg;
  if (COLOR_RE.test(String(b.fg || ""))) out.fg = b.fg;
  return out;
}

/**
 * Ajustes puntuales de la política por realm, sin tocar GATO_REALMS (15/12/2026).
 * Secreto o variable GATO_REALM_OVERRIDES, JSON: {"<realm>": {"allow_store_control": true}}.
 * Solo se aceptan las claves de OVERRIDE_KEYS con su tipo exacto; lo demás se ignora. Si falta o el
 * JSON no sirve, devuelve {} y la política queda igual que sin la variable.
 */
const OVERRIDE_KEYS = Object.freeze({ allow_store_control: "boolean" });

export function realmOverrides(env = {}, realm) {
  if (!env.GATO_REALM_OVERRIDES) return {};
  let parsed;
  try {
    parsed = typeof env.GATO_REALM_OVERRIDES === "string" ? JSON.parse(env.GATO_REALM_OVERRIDES) : env.GATO_REALM_OVERRIDES;
  } catch {
    return {};
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
  const entry = Object.prototype.hasOwnProperty.call(parsed, realm) ? parsed[realm] : null;
  if (!entry || typeof entry !== "object" || Array.isArray(entry)) return {};
  const out = {};
  for (const [key, type] of Object.entries(OVERRIDE_KEYS)) {
    if (Object.prototype.hasOwnProperty.call(entry, key) && typeof entry[key] === type) out[key] = entry[key];
  }
  return out;
}

/**
 * Política que la central manda a una estación del realm (comando sync_policy): la política por defecto,
 * los ajustes de "policy" del realm y su perfil visible (nombre, insignia y catálogo de conectores).
 */
export function realmPolicy(env, realm) {
  const cfg = realmRegistry(env)[realm] || {};
  const name = String(cfg.name || env.GATO_REALM_NAME || "").trim().slice(0, 60);
  const overrides = cfg.policy && typeof cfg.policy === "object" && !Array.isArray(cfg.policy) ? cfg.policy : {};
  const policy = {
    ...structuredClone(DEFAULT_STATION_POLICY),
    ...structuredClone(overrides),
    ...realmOverrides(env, realm),
  };
  delete policy.realm;
  delete policy.connectors;
  policy.version =
    Number.isSafeInteger(cfg.policy_version) && cfg.policy_version > 0 ? cfg.policy_version : Math.max(2, Number(policy.version) || 0);
  const profile = { id: realm };
  if (name) profile.name = name;
  const badge = cleanBadge(cfg.badge);
  if (badge) profile.badge = badge;
  policy.realm = profile;
  if (Array.isArray(cfg.connectors)) {
    policy.connectors = cfg.connectors
      .filter((c) => c && typeof c === "object" && CONNECTOR_ID_RE.test(String(c.id || "")))
      .slice(0, 32)
      .map((c) => {
        const out = { id: c.id };
        const dn = String(c.display_name || c.name || "").trim().slice(0, 40);
        if (dn) out.display_name = dn;
        const cb = cleanBadge(c.badge);
        if (cb) out.badge = cb;
        return out;
      });
  }
  return policy;
}
