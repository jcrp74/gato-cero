#!/usr/bin/env node
/**
 * Gato Cero — Worker de demostración en esta PC, sin dependencias. Usa las mismas rutas y reglas
 * que Cloudflare. Sin GITHUB_TOKEN ni App configurada, usa un GitHub de mentira en memoria.
 *
 *   node cloud/worker/local-server.mjs
 *
 * Variables:
 *   PORT, HOST                 por defecto 8787 en 127.0.0.1
 *   GATO_TOKEN                 clave de demostración (solo aquí; el Worker real no la acepta)
 *   GATO_CTL_TOKEN             plano de control (por defecto, la misma)
 *   GITHUB_WEBHOOK_SECRET      por defecto "demo-webhook"
 *   GITHUB_REPO + GITHUB_TOKEN para usar GitHub de verdad (repo de ensayo)
 */

import http from "node:http";
import { pathToFileURL } from "node:url";
import { GitHubClient } from "./src/github.mjs";
import { FakeGitHub } from "./src/github_fake.mjs";
import { SupportHubCore } from "./src/hub.mjs";
import { DEFAULT_NODE_ID, NodeDurableObjectCore } from "./src/logic.mjs";
import { MAX_BODY_BYTES, route } from "./src/router.mjs";
import { defaultRealm, multiRealm, nodeName, realmEnv } from "./src/realms.mjs";

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let total = 0;
    req.on("data", (chunk) => {
      total += chunk.length;
      // Se deja de acumular, pero se lee hasta el final para poder responder 413.
      if (total <= MAX_BODY_BYTES + 1) chunks.push(chunk);
    });
    req.on("end", () => resolve(total > MAX_BODY_BYTES ? Buffer.alloc(MAX_BODY_BYTES + 1, 32) : Buffer.concat(chunks)));
    req.on("error", reject);
  });
}

/**
 * Creates an isolated in-memory Worker + Durable Objects instance wrapped in `node:http`.
 * options: { env, quiet, github, githubFor(realm), startIssueId }
 * Con GATO_REALMS en env, cada realm tiene su registro central y su GitHub (de mentira si no hay credenciales).
 */
export function createLocalWorkerServer(options = {}) {
  const env = { ...process.env, ...(options.env || {}) };
  env.GITHUB_WEBHOOK_SECRET ||= "demo-webhook";
  // Solo en esta demo local: autor de ejemplo que puede escribir «Para el cliente:» (el Worker real no tiene ninguno por defecto).
  env.GATO_AUTHORS ||= "autor-ejemplo";
  let github = options.github;
  if (!github && new GitHubClient(env).configured()) github = new GitHubClient(env);
  if (!github) {
    env.GITHUB_REPO ||= "demo/ensayo";
    github = new FakeGitHub({ startIssueId: options.startIssueId ?? 148 });
  }
  const demoToken = env.GATO_TOKEN || "demo-local-token";
  const demo = { token: demoToken, ctlToken: env.GATO_CTL_TOKEN || demoToken };
  const log = (msg) => {
    if (!options.quiet) console.log(`[gato-worker] ${msg}`);
  };
  const bootMs = Date.now();

  /** @type {Map<string, NodeDurableObjectCore>} */
  const nodes = new Map();
  const timers = new Map();
  const background = new Set();

  function scheduleAlarm(key, deadlineMs, fire) {
    clearTimeout(timers.get(key));
    const delay = Math.min(Math.max(1, deadlineMs - Date.now()), 2 ** 31 - 1);
    const timer = setTimeout(() => {
      timers.delete(key);
      track(fire());
    }, delay);
    timer.unref?.();
    timers.set(key, timer);
  }

  function track(promise) {
    const p = Promise.resolve(promise)
      .catch((err) => log(`error en segundo plano: ${err.message || err}`))
      .finally(() => background.delete(p));
    background.add(p);
  }

  const multi = multiRealm(env);
  const mainRealm = defaultRealm(env);
  /** @type {Map<string, SupportHubCore>} */
  const hubs = new Map();
  const githubs = new Map();

  function githubFor(realm) {
    if (!multi) return github;
    if (!githubs.has(realm)) {
      const renv = realmEnv(env, realm);
      const given = options.githubFor?.(realm);
      githubs.set(realm, given || (new GitHubClient(renv).configured() ? new GitHubClient(renv) : new FakeGitHub({ startIssueId: options.startIssueId ?? 148 })));
    }
    return githubs.get(realm);
  }

  function getHub(realm = mainRealm) {
    const key = multi ? realm : mainRealm;
    let core = hubs.get(key);
    if (!core) {
      core = new SupportHubCore({
        env: realmEnv(env, key),
        github: githubFor(key),
        sendToNode: (nodeId, command) => getNode(key, nodeId).enqueueCommand(command),
        scheduleAlarm: (deadlineMs) => scheduleAlarm(`hub:${key}`, deadlineMs, () => core.tick()),
        log,
      });
      hubs.set(key, core);
    }
    return core;
  }
  const hub = getHub(mainRealm);

  function getNode(realm, nodeId) {
    const id = String(nodeId || DEFAULT_NODE_ID);
    const key = nodeName(env, realm, id);
    let core = nodes.get(key);
    if (!core) {
      core = new NodeDurableObjectCore(id, {
        env,
        hub: getHub(realm),
        scheduleAlarm: (deadlineMs) => scheduleAlarm(`node:${key}`, deadlineMs, () => core.handleAlarm()),
      });
      nodes.set(key, core);
    }
    return core;
  }

  function nodeApi(id, realm = mainRealm) {
    const core = getNode(realm, id);
    return {
      telemetry: async (ev, meta) => {
        await core.setMeta(meta);
        const out = await core.handleTelemetry(ev);
        if (!out.deduplicated && out.issue_id) log(`${id} (${ev.state}) -> issue #${out.issue_id}`);
        return out;
      },
      whatsapp: async (payload, meta) => {
        await core.setMeta(meta);
        return core.handleWhatsappWebhook(payload);
      },
      pullCommands: () => core.pullCommands(),
      commandResult: (payload) => core.handleCommandResult(payload),
      feedback: (payload) => core.handleFeedback(payload),
      status: () => core.getStatus(),
      ctlCommand: (payload) => core.handleCtlCommand(payload),
    };
  }

  const deps = {
    env,
    demo,
    hub,
    node: nodeApi,
    hubFor: (realm) => getHub(realm),
    nodeFor: (realm, id) => nodeApi(id, realm),
    waitUntil: track,
    health: () => ({
      mode: "local-demo",
      uptime_s: Math.floor((Date.now() - bootMs) / 1000),
      github_mode: github.mode(),
    }),
  };

  const server = http.createServer(async (req, res) => {
    try {
      const method = (req.method || "GET").toUpperCase();
      const headers = new Headers();
      for (const [name, value] of Object.entries(req.headers)) {
        headers.set(name, Array.isArray(value) ? value.join(", ") : String(value));
      }
      const body = method === "GET" || method === "HEAD" ? undefined : await readBody(req);
      headers.delete("content-length");
      const request = new Request(new URL(req.url || "/", "http://127.0.0.1"), { method, headers, body });
      const response = await route(request, deps);
      res.writeHead(response.status, Object.fromEntries(response.headers));
      res.end(Buffer.from(await response.arrayBuffer()));
    } catch (err) {
      log(`error: ${err.message || err}`);
      res.writeHead(500);
      res.end('{"ok":false,"error":"internal_error"}');
    }
  });

  return {
    server,
    nodes,
    hub,
    hubs,
    github,
    githubFor,
    env,
    /** Espera a que termine el trabajo en segundo plano (avisos de GitHub). */
    async idle() {
      while (background.size) await Promise.all(background);
      for (const h of hubs.values()) await h.drain();
    },
    async listen(port = Number(env.PORT || env.GATO_CLOUD_PORT || "8787"), host = env.HOST || "127.0.0.1") {
      await new Promise((resolve, reject) => {
        server.once("error", reject);
        server.listen(port, host, () => {
          server.off("error", reject);
          resolve();
        });
      });
      const boundPort = server.address().port;
      const baseUrl = `http://${host}:${boundPort}`;
      log(`Worker local en ${baseUrl} (github=${github.mode()})`);
      return { port: boundPort, host, baseUrl };
    },
    async close() {
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
      server.closeAllConnections?.();
      await new Promise((resolve) => server.close(() => resolve()));
    },
  };
}

// Start automatically when executed directly (`node cloud/worker/local-server.mjs`)
const isMain =
  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isMain) {
  const app = createLocalWorkerServer();
  app.listen().catch((err) => {
    console.error("[gato-worker] Failed to start:", err);
    process.exit(1);
  });

  const shutdown = async () => {
    await app.close();
    process.exit(0);
  };
  process.on("SIGINT", shutdown);
  process.on("SIGTERM", shutdown);
}
