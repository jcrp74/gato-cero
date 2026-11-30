/**
 * Gato Cero — rutas HTTP, iguales para el Worker (`index.ts`) y el servidor local.
 *
 * deps:
 *   env        variables y secretos
 *   node(id)   API de una estación (modo único)
 *   hub        registro central de problemas (modo único)
 *   nodeFor(realm, id), hubFor(realm)   lo mismo, por realm (si no están, se usan node y hub)
 *   waitUntil  trabajo que sigue después de responder
 *   demo       { token, ctlToken } — SOLO el servidor local
 *   health     campos extra de /health
 */

import { authCtl, authNode, nodeMetaById, timingSafeEqualStr, validSignature } from "./auth.mjs";
import { DEFAULT_NODE_ID } from "./logic.mjs";
import { setupGithub } from "./setup_github.mjs";
import { defaultRealm, multiRealm, nodeMeta, realmEnv, realmExists, realmOfEntry, realmPolicy, realmRegistry } from "./realms.mjs";

const hubOf = (deps, realm) => (deps.hubFor ? deps.hubFor(realm) : deps.hub);
const nodeOf = (deps, realm, id) => (deps.nodeFor ? deps.nodeFor(realm, id) : deps.node(id));

/** Realm de una estación por su nombre ("realm:estacion" o solo "estacion"). */
function resolveNode(env, raw, realmHint) {
  const text = String(raw || "");
  const i = text.indexOf(":");
  if (multiRealm(env) && i > 0) return { realm: text.slice(0, i), id: text.slice(i + 1) };
  const entry = nodeMetaById(env, text);
  return { realm: realmHint || (entry ? realmOfEntry(env, entry) : null) || defaultRealm(env), id: text };
}

export const MAX_BODY_BYTES = 262_144;
const WHATSAPP_SIGNATURE_HEADERS = ["x-taller-firma", "x-taller-signature", "x-gato-signature", "x-webhook-signature", "x-hub-signature-256"];

class HttpError extends Error {
  constructor(status, code) {
    super(code);
    this.status = status;
  }
}

const json = (data, status = 200) => Response.json(data, { status, headers: { "Cache-Control": "no-store" } });

async function rawBody(request) {
  if (Number(request.headers.get("content-length") || 0) > MAX_BODY_BYTES) throw new HttpError(413, "payload_too_large");
  const text = await request.text();
  if (new TextEncoder().encode(text).length > MAX_BODY_BYTES) throw new HttpError(413, "payload_too_large");
  return text;
}

function parse(text) {
  try {
    const value = JSON.parse(text.trim() || "{}");
    if (value && typeof value === "object" && !Array.isArray(value)) return value;
  } catch {
    // cae al error común
  }
  throw new HttpError(400, "invalid_json");
}

/** La clave de una estación solo sirve para esa estación. */
async function requireNode(request, deps, nodeId) {
  const entry = await authNode(request.headers, deps.env, deps.demo);
  if (!entry) throw new HttpError(401, "unauthorized");
  const id = nodeId || entry.node || DEFAULT_NODE_ID;
  if (!entry.anyNode && entry.node !== id) throw new HttpError(403, "forbidden_node");
  const fiche = entry.anyNode ? nodeMetaById(deps.env, id) || { client: entry.client } : entry;
  const realm = entry.anyNode ? realmOfEntry(deps.env, fiche) || defaultRealm(deps.env) : realmOfEntry(deps.env, entry);
  if (!realm) throw new HttpError(403, "unknown_realm");
  return { id, realm, meta: nodeMeta(deps.env, realm, fiche) };
}

async function githubWebhook(request, deps, realmParam) {
  const realm = realmParam || defaultRealm(deps.env);
  if (!realmExists(deps.env, realm)) throw new HttpError(404, "not_found");
  const renv = realmEnv(deps.env, realm);
  const body = await rawBody(request);
  if (!(await validSignature(request.headers, body, renv.GITHUB_WEBHOOK_SECRET, ["x-hub-signature-256"]))) {
    throw new HttpError(401, "unauthorized");
  }
  const payload = parse(body);
  const event = request.headers.get("x-github-event") || "";
  const repo = String(payload.repository?.full_name || "").toLowerCase();
  const number = Number(payload.issue?.number);
  if (!["issues", "issue_comment"].includes(event) || !repo || repo !== String(renv.GITHUB_REPO || "").toLowerCase() || !number) {
    return json({ ok: true, ignored: true });
  }
  // GitHub exige respuesta en 10 s: se contesta ya y se trabaja después.
  deps.waitUntil(
    hubOf(deps, realm)
      .webhook({ event, action: String(payload.action || ""), number, deliveryId: request.headers.get("x-github-delivery") || "" })
      .catch((err) => console.error(`webhook de issue #${number}: ${err.message || err}`))
  );
  return json({ ok: true, accepted: true }, 202);
}

async function whatsappWebhook(request, url, deps) {
  const body = await rawBody(request);
  const secret = deps.env.WHATSAPP_WEBHOOK_SECRET;
  const plain = request.headers.get("x-webhook-secret") || "";
  const bySecret =
    Boolean(secret) && (timingSafeEqualStr(plain, secret) || (await validSignature(request.headers, body, secret, WHATSAPP_SIGNATURE_HEADERS)));
  const entry = bySecret ? null : await authNode(request.headers, deps.env, deps.demo);
  if (!bySecret && !entry) throw new HttpError(401, "unauthorized");
  const payload = parse(body);
  const nodeId = String(payload.node_id || url.searchParams.get("node_id") || entry?.node || deps.env.GATO_DEFAULT_NODE || DEFAULT_NODE_ID);
  if (entry && !entry.anyNode && entry.node !== nodeId) throw new HttpError(403, "forbidden_node");
  const fiche = entry && !entry.anyNode ? entry : nodeMetaById(deps.env, nodeId);
  const realm = (fiche && realmOfEntry(deps.env, fiche)) || (entry && !entry.anyNode ? null : defaultRealm(deps.env));
  if (!realm) throw new HttpError(403, "unknown_realm");
  return json(await nodeOf(deps, realm, nodeId).whatsapp(payload, nodeMeta(deps.env, realm, fiche)));
}

async function dispatch(request, deps) {
  const url = new URL(request.url);
  const path = url.pathname;
  const method = request.method;

  if (method === "GET" && path === "/health") {
    return json({ ok: true, ...(deps.health?.() || {}) });
  }

  if (method === "POST" && path === "/api/v1/telemetry") {
    // Primero la clave, después el cuerpo.
    if (!(await authNode(request.headers, deps.env, deps.demo))) throw new HttpError(401, "unauthorized");
    const ev = parse(await rawBody(request));
    const { id, realm, meta } = await requireNode(request, deps, typeof ev.node_id === "string" ? ev.node_id : "");
    return json(await nodeOf(deps, realm, id).telemetry(ev, meta));
  }

  let m = path.match(/^\/api\/v1\/nodes\/([^/]+)\/(commands|command-result|feedback)$/);
  if (m) {
    const { id, realm } = await requireNode(request, deps, decodeURIComponent(m[1]));
    const node = nodeOf(deps, realm, id);
    if (method === "GET" && m[2] === "commands") return json(await node.pullCommands());
    if (method === "POST" && m[2] === "command-result") {
      const out = await node.commandResult(parse(await rawBody(request)));
      return json(out, out.ok ? 200 : 400);
    }
    if (method === "POST" && m[2] === "feedback") return json(await node.feedback(parse(await rawBody(request))));
  }

  if (method === "POST" && path === "/api/v1/webhooks/github") return githubWebhook(request, deps, null);
  m = path.match(/^\/api\/v1\/webhooks\/github\/([a-z][a-z0-9-]{0,31})$/);
  if (method === "POST" && m) return githubWebhook(request, deps, m[1]);

  if (method === "POST" && (path === "/api/v1/webhooks/whatsapp" || path === "/taller/evento")) {
    return whatsappWebhook(request, url, deps);
  }

  // 28/11: alta de la GitHub App con un botón (setup_github.mjs)
  const alta = await setupGithub(request, url, { ...deps, hubOf: (realm) => hubOf(deps, realm) });
  if (alta) return alta;

  if (path.startsWith("/api/v1/ctl/")) {
    if (!authCtl(request.headers, deps.env, deps.demo)) throw new HttpError(401, "unauthorized");
    const realmQ = url.searchParams.get("realm") || "";
    if (realmQ && !realmExists(deps.env, realmQ)) throw new HttpError(404, "unknown_realm");
    const realmHub = () => hubOf(deps, realmQ || defaultRealm(deps.env));
    if (method === "GET" && path === "/api/v1/ctl/realms") {
      const ids = multiRealm(deps.env) ? Object.keys(realmRegistry(deps.env)) : [defaultRealm(deps.env)];
      return json({ ok: true, multi: multiRealm(deps.env), realms: ids.map((id) => ({ id, repo: realmEnv(deps.env, id).GITHUB_REPO || "" })) });
    }
    if (method === "GET" && path === "/api/v1/ctl/setup/github") {
      const hub = realmHub();
      return json(hub.setupTake ? await hub.setupTake() : null);
    }
    m = path.match(/^\/api\/v1\/ctl\/nodes\/([^/]+)\/(status|command|realm-policy)$/);
    if (m) {
      const target = resolveNode(deps.env, decodeURIComponent(m[1]), realmQ);
      if (!realmExists(deps.env, target.realm)) throw new HttpError(404, "unknown_realm");
      const node = nodeOf(deps, target.realm, target.id);
      if (method === "GET" && m[2] === "status") return json(await node.status());
      if (m[2] === "realm-policy") {
        // GET: muestra la política del realm; POST: la encola como sync_policy para esa estación.
        const policy = realmPolicy(deps.env, target.realm);
        if (method === "GET") return json({ ok: true, realm: target.realm, policy });
        if (method === "POST") {
          const out = await node.ctlCommand({ command: { cmd: "sync_policy", payload: policy }, wait_ms: 0 });
          return json(out.body, out.status);
        }
      }
      if (method === "POST" && m[2] === "command") {
        const out = await node.ctlCommand(parse(await rawBody(request)));
        return json(out.body, out.status);
      }
    }
    if (method === "GET" && path === "/api/v1/ctl/issues") {
      const issues = await realmHub().listIssues({
        nodeId: url.searchParams.get("node_id") || undefined,
        state: url.searchParams.get("state") || undefined,
      });
      return json({ ok: true, count: issues.length, issues });
    }
    if (method === "GET" && path === "/api/v1/ctl/health") {
      if (realmQ || !multiRealm(deps.env)) return json(await realmHub().health());
      const out = {};
      for (const id of Object.keys(realmRegistry(deps.env))) out[id] = await hubOf(deps, id).health();
      return json({ ok: true, realms: out });
    }
    if (method === "POST" && path === "/api/v1/ctl/sync") {
      if (realmQ || !multiRealm(deps.env)) return json(await realmHub().sync());
      const out = {};
      for (const id of Object.keys(realmRegistry(deps.env))) out[id] = await hubOf(deps, id).sync();
      return json({ ok: true, realms: out });
    }
  }

  return json({ ok: false, error: "not_found" }, 404);
}

export async function route(request, deps) {
  try {
    return await dispatch(request, deps);
  } catch (err) {
    if (err instanceof HttpError) return json({ ok: false, error: err.message }, err.status);
    // El detalle queda en el registro del Worker; quien llama no lo ve.
    console.error(`error en ${new URL(request.url).pathname}: ${err.message || err}`);
    return json({ ok: false, error: "internal_error" }, 500);
  }
}
