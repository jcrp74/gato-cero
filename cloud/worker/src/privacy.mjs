/**
 * Gato Cero — limpieza en el servidor de todo lo que viaja a GitHub.
 *
 * El programa de la PC ya limpia (C4, internal/proto/sanitizer.go); aquí se repite porque el
 * Worker no puede confiar en lo que recibe. NO detecta nombres ni direcciones escritos en prosa.
 */

export const REDACTED = "[REDACTED]";
const SECRET_PREFIXES = ["eyj", "ghp_", "gho_", "ghs_", "github_pat_", "sk-", "sk_", "pk_", "tok_", "xoxb-", "aiza"];
const SECRET_KEYS = /(token|secret|key|pass|auth|session|cookie|store_id)[^=]*=/i;
const SKELETON_TYPES = new Set(["string", "number", "boolean", "null", "truncated"]);

/** Identificador técnico (app, código, versión, estación): solo caracteres seguros. */
export function cleanId(raw, max = 40, fallback = "") {
  return String(raw ?? "").replace(/[^A-Za-z0-9._-]/g, "").slice(0, max) || fallback;
}

function looksSecret(token) {
  const t = token.replace(/^[,.;:!?()[\]{}"']+|[,.;:!?()[\]{}"']+$/g, "");
  const lower = t.toLowerCase();
  if (t.length >= 10 && SECRET_PREFIXES.some((p) => lower.startsWith(p))) return true;
  if (SECRET_KEYS.test(t)) return true;
  if (/^[0-9a-f]{16,}$/i.test(t)) return true;
  return t.length >= 20 && (t.match(/\d/g) || []).length >= 3;
}

/** Texto libre: quita enlaces, correos, claves y números largos (teléfonos, documentos). */
export function cleanText(raw, max = 500) {
  const words = String(raw ?? "")
    .replace(/[\u0000-\u001f\u007f]+/g, " ")
    .split(/\s+/)
    .filter(Boolean);
  const out = [];
  let hideNext = false;
  for (const w of words) {
    const lower = w.toLowerCase();
    if (hideNext) {
      out.push(REDACTED);
      hideNext = false;
    } else if (["bearer", "token:", "apikey:", "password:", "clave:", "contraseña:"].includes(lower)) {
      out.push(w);
      hideNext = true;
    } else if (lower.includes("://") || lower.startsWith("www.") || /[^\s@]+@[^\s@]+\.[^\s@]+/.test(w) || looksSecret(w)) {
      out.push(REDACTED);
    } else {
      out.push(w);
    }
  }
  return out
    .join(" ")
    .replace(/\+?\(?\d(?:[ \-.()+]{0,2}\d){6,}\)?/g, REDACTED)
    .slice(0, max);
}

/** Dentro de un bloque de código GitHub no interpreta Markdown ni notifica menciones. */
export function codeBlock(text, lang = "text") {
  return `\`\`\`${lang}\n${String(text).replace(/`/g, "'")}\n\`\`\``;
}

function sensitiveSegment(seg) {
  const digits = (seg.match(/\d/g) || []).length;
  return seg.includes("@") || digits >= 6 || seg.length >= 16 || (seg.length >= 10 && digits >= 3);
}

export function cleanPath(raw) {
  let p = String(raw ?? "").split("#")[0].split("?")[0].trim();
  p = p.replace(/^[a-z][a-z0-9+.-]*:\/\/[^/]*/i, "").replace(/^\/\/[^/]*/, "");
  const segs = p
    .split("/")
    .filter((s) => s && s !== "." && s !== "..")
    .map((s) => (sensitiveSegment(s) ? ":id" : cleanId(s, 30, ":id")));
  return `/${segs.join("/")}`.slice(0, 60);
}

/** Conserva solo nombres de campos y tipos; ningún valor real. */
export function skeleton(value, depth = 0) {
  if (depth >= 8) return "truncated";
  if (value === null) return "null";
  if (Array.isArray(value)) return value.length ? [skeleton(value[0], depth + 1)] : [];
  if (typeof value === "object") {
    const out = {};
    for (const key of Object.keys(value).slice(0, 40)) {
      out[sensitiveSegment(key) ? ":id" : cleanId(key, 40, ":id")] = skeleton(value[key], depth + 1);
    }
    return out;
  }
  if (typeof value === "string") return SKELETON_TYPES.has(value) ? value : "string";
  return typeof value;
}
