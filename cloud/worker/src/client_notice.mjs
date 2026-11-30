/**
 * Gato Cero — zonas de conectores y extractor determinista de avisos al cliente.
 *
 * Prioriza bloques estructurados ```json gato-cliente ... ``` escritos por un autor
 * autorizado, manteniendo compatibilidad total con el prefijo clásico `Para el cliente:`.
 */

export const ZONES = {
  pedidosya: "Rappi / PedidosYa (extensión)",
  rappi: "Rappi / PedidosYa (extensión)",
  alexa: "Alexa (timers y stock)",
  indrive: "inDrive (extensión)",
  whatsapp: "Taller (servidor del puente)",
  crm: "CRM / Plataforma web",
  yape: "Pagos móviles (Yape)",
  plin: "Pagos móviles (Plin)",
};

const CLIENT_TEXT_PREFIX = /^\s*\**para el cliente\**\s*:\**\s*/i;
const CLIENT_JSON_BLOCK = /```(?:json\s+)?gato-cliente\s*\r?\n([\s\S]*?)```/i;

function parseJsonClientBlock(body, createdAtMs) {
  const match = String(body || "").match(CLIENT_JSON_BLOCK);
  if (!match) return null;
  try {
    const obj = JSON.parse(match[1].trim());
    if (!obj || typeof obj !== "object" || Array.isArray(obj)) return null;
    const rawText = obj.mensaje ?? obj.body_es ?? obj.text ?? "";
    const text = String(rawText).trim().slice(0, 500);
    const rawTitle = obj.titulo ?? obj.title ?? "";
    const title = String(rawTitle).trim().slice(0, 120) || null;
    const rawSteps = Array.isArray(obj.pasos) ? obj.pasos : Array.isArray(obj.steps) ? obj.steps : [];
    const steps = rawSteps
      .map((s) => String(s ?? "").trim().slice(0, 200))
      .filter(Boolean)
      .slice(0, 6);
    const rawKind = obj.tipo ?? obj.kind ?? null;
    const kind = rawKind === "info" || rawKind === "fish_delivered" ? rawKind : null;
    if (!text && !steps.length) return null;
    return { text, title, steps, kind, atMs: createdAtMs };
  } catch {
    return null;
  }
}

export function extractClientMessage(comments, rec, authors) {
  const cutoff = rec?.cutoffMs || 0;
  for (const c of [...(comments || [])].reverse()) {
    const author = String(c?.author || "").toLowerCase();
    const createdAtMs = Date.parse(c?.created_at);
    if (!authors.includes(author) || !(createdAtMs > cutoff)) continue;

    const structured = parseJsonClientBlock(c.body, createdAtMs);
    if (structured) return structured;

    if (CLIENT_TEXT_PREFIX.test(c.body || "")) {
      const lines = String(c.body)
        .replace(CLIENT_TEXT_PREFIX, "")
        .split(/\r?\n/)
        .map((l) => l.trim())
        .filter(Boolean);
      const steps = lines
        .filter((l) => l.startsWith("- "))
        .map((l) => l.slice(2, 200))
        .slice(0, 6);
      const text = lines
        .filter((l) => !l.startsWith("- "))
        .join(" ")
        .slice(0, 500);
      if (text || steps.length) {
        return { text, title: null, steps, kind: null, atMs: createdAtMs };
      }
    }
  }
  return null;
}
