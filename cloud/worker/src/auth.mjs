/**
 * Gato Cero — autenticación. Sin claves por defecto: si no hay configuración, todo se rechaza.
 *
 * - Estaciones: secreto GATO_NODES = JSON {"<sha256 hex de la clave>": {"node": "...", "realm": "ejemplo",
 *   "hours": "10:00-22:30"}}. Cada clave sirve solo para su estación. El Worker nunca guarda la clave.
 * - Plano de control: secreto GATO_CTL_TOKEN, distinto de cualquier clave de estación.
 */

const enc = new TextEncoder();

function toHex(buf) {
  return Array.from(new Uint8Array(buf))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

export async function sha256Hex(text) {
  return toHex(await globalThis.crypto.subtle.digest("SHA-256", enc.encode(text)));
}

export async function computeHmacSha256Hex(secret, message) {
  const key = await globalThis.crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return toHex(await globalThis.crypto.subtle.sign("HMAC", key, enc.encode(message)));
}

export function timingSafeEqualStr(a, b) {
  if (typeof a !== "string" || typeof b !== "string" || a.length !== b.length || a.length === 0) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

export function bearerToken(headers) {
  const m = (headers.get("authorization") || "").match(/^Bearer\s+(.+)$/i);
  return m ? m[1].trim() : "";
}

export function nodeRegistry(env) {
  try {
    const parsed = JSON.parse(env.GATO_NODES || "{}");
    return parsed && typeof parsed === "object" ? parsed : {};
  } catch {
    return {};
  }
}

/** Datos de una estación por su identificador (para avisos que no llegan con su clave). */
export function nodeMetaById(env, nodeId) {
  return Object.values(nodeRegistry(env)).find((e) => e && e.node === nodeId) || null;
}

/** Devuelve la ficha de la estación dueña de la clave, o null. `demo` solo lo pasa el servidor local. */
export async function authNode(headers, env, demo = null) {
  const token = bearerToken(headers);
  if (!token) return null;
  if (demo && timingSafeEqualStr(token, demo.token)) return { node: null, client: "default", anyNode: true };
  const registry = nodeRegistry(env);
  const hash = await sha256Hex(token);
  const entry = Object.prototype.hasOwnProperty.call(registry, hash) ? registry[hash] : null;
  return entry && typeof entry.node === "string" ? entry : null;
}

export function authCtl(headers, env, demo = null) {
  const expected = demo ? demo.ctlToken : env.GATO_CTL_TOKEN;
  return timingSafeEqualStr(bearerToken(headers), expected || "");
}

/** Firma HMAC-SHA256 de un cuerpo, en cualquiera de las cabeceras indicadas. */
export async function validSignature(headers, rawBody, secret, headerNames) {
  if (!secret) return false;
  for (const name of headerNames) {
    const given = (headers.get(name) || "").trim().replace(/^sha256=/i, "").toLowerCase();
    if (given && timingSafeEqualStr(given, await computeHmacSha256Hex(secret, rawBody))) return true;
  }
  return false;
}
