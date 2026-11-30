#!/usr/bin/env node
// Prueba el Worker en el motor real de Cloudflare (workerd, local) contra un GitHub falso por HTTP.
// No despliega ni usa credenciales reales. Necesita wrangler (probado con 4.165.0):
//   node scripts/prueba_workerd.mjs <ruta a wrangler/bin/wrangler.js>
// Sin argumento busca cloud/worker/node_modules. Trabaja en una carpeta temporal de ruta corta.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createVerify, generateKeyPairSync } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import os from "node:os";
import { pathToFileURL, fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const workerSrc = path.resolve(here, "..", "cloud", "worker");
const wranglerJs = path.resolve(process.argv[2] || path.join(workerSrc, "node_modules", "wrangler", "bin", "wrangler.js"));
if (!fs.existsSync(wranglerJs)) {
  console.error(`No encuentro wrangler en ${wranglerJs}. Pásalo como primer argumento.`);
  process.exit(2);
}
// Carpeta corta: con rutas largas los archivos SQLite del estado local fallan en Windows.
const run = fs.mkdtempSync(path.join(os.tmpdir(), "gcrt-"));
const stateDir = path.join(run, "estado");
fs.cpSync(workerSrc, path.join(run, "worker"), { recursive: true, filter: (src) => !/node_modules|\.wrangler/.test(path.basename(src)) });
const load = (f) => import(pathToFileURL(path.join(run, "worker", "src", f)).href);
const { FakeGitHub } = await load("github_fake.mjs");
const { computeHmacSha256Hex, sha256Hex } = await load("auth.mjs");

const { privateKey, publicKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048,
  publicKeyEncoding: { type: "spki", format: "pem" },
  privateKeyEncoding: { type: "pkcs1", format: "pem" },
});
const github = new FakeGitHub();
const seen = { jwtOk: false, paths: [] };
const api = http.createServer(async (req, res) => {
  let raw = "";
  for await (const c of req) raw += c;
  const body = raw ? JSON.parse(raw) : {};
  const url = new URL(req.url, "http://x");
  const p = url.pathname;
  seen.paths.push(`${req.method} ${p}`);
  const send = (data, status = 200) => {
    res.writeHead(status, { "Content-Type": "application/json" });
    res.end(JSON.stringify(data));
  };
  try {
    if (p === "/repos/demo/ensayo/installation") {
      const [h, c, s] = req.headers.authorization.slice(7).split(".");
      seen.jwtOk = createVerify("RSA-SHA256").update(`${h}.${c}`).verify(publicKey, Buffer.from(s, "base64url"));
      return send({ id: 1 });
    }
    if (p === "/app/installations/1/access_tokens") return send({ token: "ghs_prueba", expires_at: new Date(Date.now() + 3600_000).toISOString() }, 201);
    const m = p.match(/^\/repos\/demo\/ensayo\/issues(?:\/(\d+))?(?:\/(comments|labels))?(?:\/(.+))?$/);
    if (!m) return send({}, 404);
    const [, n, sub, name] = m;
    const out = (i) => ({ ...i, labels: i.labels.map((l) => ({ name: l })) });
    if (!n && req.method === "GET") return send((await github.listIssues({ since: url.searchParams.get("since") || undefined })).map(out));
    if (!n && req.method === "POST") return send(out(await github.createIssue(body)), 201);
    if (!sub && req.method === "GET") return send(out(await github.getIssue(n)));
    if (!sub && req.method === "PATCH") return await github.setState(n, body.state), send({});
    if (sub === "comments" && req.method === "GET") return send((await github.listComments(n)).map((c) => ({ ...c, user: { login: c.author } })));
    if (sub === "comments") return await github.comment(n, body.body), send({}, 201);
    if (sub === "labels" && req.method === "POST") return await github.addLabels(n, body.labels), send([]);
    if (sub === "labels" && req.method === "DELETE") return await github.removeLabel(n, decodeURIComponent(name)), send([]);
    return send({}, 404);
  } catch (e) {
    return send({ message: String(e) }, e.status || 500);
  }
});
await new Promise((r) => api.listen(0, "127.0.0.1", r));

const nodes = {
  [await sha256Hex("clave-a")]: { node: "estacion-a", realm: "ejemplo" },
  [await sha256Hex("clave-b")]: { node: "estacion-b", realm: "ejemplo" },
  [await sha256Hex("clave-c")]: { node: "estacion-c", realm: "ejemplo" },
};
fs.writeFileSync(
  path.join(run, "worker", ".dev.vars"),
  [
    `GITHUB_REPO="demo/ensayo"`,
    `GITHUB_API_URL="http://127.0.0.1:${api.address().port}"`,
    `GITHUB_APP_ID="Iv23prueba"`,
    `GITHUB_APP_PRIVATE_KEY="${privateKey.replace(/\n/g, "\\n")}"`,
    `GITHUB_WEBHOOK_SECRET="secreto-hook"`,
    `GATO_CTL_TOKEN="clave-control"`,
    `GATO_NODES='${JSON.stringify(nodes)}'`,
    `DEADMAN_MS="2500"`,
    `GATO_REPORT_BUDGET_MS="5000"`,
  ].join("\n")
);

const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(CLOUDFLARE|CF_|GITHUB_|GATO_)/.test(k)));
env.WRANGLER_SEND_METRICS = "false";
const port = 8700 + Math.floor(Math.random() * 200);
let log = "";
const dev = spawn(
  process.execPath,
  [wranglerJs, "dev", "-c", "wrangler.toml", "--local", "--ip", "127.0.0.1", "--port", String(port), "--persist-to", stateDir, "--test-scheduled"],
  { cwd: path.join(run, "worker"), env, stdio: ["ignore", "pipe", "pipe"] }
);
dev.stdout.on("data", (d) => (log += d));
dev.stderr.on("data", (d) => (log += d));
const base = `http://127.0.0.1:${port}`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const call = async (p, token, body, headers = {}) => {
  const res = await fetch(base + p, {
    method: body === undefined ? "GET" : "POST",
    headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), ...headers },
    body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
  });
  const text = await res.text();
  let json = null;
  try {
    json = JSON.parse(text);
  } catch {}
  return { status: res.status, json, text };
};
const until = async (what, fn, ms = 15000) => {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    const v = await fn().catch(() => null);
    if (v) return v;
    await sleep(200);
  }
  throw new Error(`no ocurrió: ${what}`);
};
const ok = (m) => console.log(`OK  ${m}`);

try {
  const health = await until("arranque", async () => (await call("/health")).json, 90000);
  assert.equal(health.github, "configurado");
  ok("arranca en workerd y /health dice configurado");
  let ulid = 0;
  const ev = (node, extra = {}) => ({ event_id: `E${++ulid}`, node_id: node, timestamp: new Date().toISOString(), state: "HEALTHY", ...extra });
  const rot = { state: "HUNTING", incident: { code: "CAPTURE_ROT", app: "rappi", extension_version: "1.0" } };
  assert.equal((await call("/api/v1/telemetry", "demo-local-token", ev("estacion-a"))).status, 401);
  assert.equal((await call("/api/v1/telemetry", "clave-a", ev("estacion-b"))).status, 403);
  ok("clave de demostración rechazada (401) y clave ajena rechazada (403)");
  const a = await call("/api/v1/telemetry", "clave-a", ev("estacion-a", rot));
  assert.equal(a.json.issue_id, 148, a.text);
  assert.ok(seen.jwtOk);
  ok("issue creado con identidad de App: JWT firmado en workerd y verificado");
  const b = await call("/api/v1/telemetry", "clave-b", ev("estacion-b", rot));
  assert.equal(b.json.issue_id, 148);
  assert.equal(github.issues.size, 1);
  assert.equal(github.issues.get(148).comments.length, 1);
  ok("segunda estación: mismo issue, un comentario");

  github.humanClose(148, "completed", "Para el cliente: Reparado.");
  const raw = JSON.stringify({ action: "closed", issue: { number: 148 }, repository: { full_name: "demo/ensayo" } });
  const hook = await call("/api/v1/webhooks/github", null, raw, {
    "x-github-event": "issues",
    "x-github-delivery": "d1",
    "x-hub-signature-256": `sha256=${await computeHmacSha256Hex("secreto-hook", raw)}`,
  });
  assert.equal(hook.status, 202);
  const pull = async (cmd) => {
    const r = await call("/api/v1/nodes/estacion-a/commands", "clave-a");
    return r.json.commands.find((c) => c.command.cmd === cmd);
  };
  const verify = await until("verify_deploy", () => pull("verify_deploy"));
  await call("/api/v1/nodes/estacion-a/command-result", "clave-a", { command_id: verify.command_id, ok: true, verified: true });
  const fish = await until("push_notice", () => pull("push_notice"));
  assert.equal(fish.command.payload.body_es, "Reparado.");
  assert.ok(github.issues.get(148).labels.includes("resuelto"));
  ok("webhook -> comprobación -> aviso al cliente, etiqueta resuelto");

  await call("/api/v1/telemetry", "clave-c", ev("estacion-c"));
  await until("issue NODE_SILENT", async () => [...github.issues.values()].find((i) => i.title.includes("NODE_SILENT") && i.title.includes("estacion-c")));
  ok("alarma real de Durable Object abre NODE_SILENT");

  await github.createIssue({ title: "manual", body: "<!-- gato:fp=alexa/READ_TIMEOUT -->", labels: ["gato-cero"] });
  const manual = github.nextId - 1;
  const cron = await call("/__scheduled?cron=*/5+*+*+*+*");
  assert.equal(cron.status, 200, cron.text);
  await until("repaso", async () => (await call("/api/v1/ctl/issues", "clave-control")).json.issues.some((i) => i.number === manual));
  ok("tarea programada repasa GitHub y aprende un problema conocido");
  const h = (await call("/api/v1/ctl/health", "clave-control")).json;
  console.log("salud:", JSON.stringify(h));
  assert.equal(h.pending_jobs, 0);
  console.log("RUNTIME: OK");
} catch (err) {
  await sleep(1500);
  console.log("RUNTIME: FALLO", err.message);
  console.log("GitHub falso recibió:", seen.paths.join(" | "));
  console.log(log.slice(log.indexOf("Ready on")).split("\n").filter((l) => !l.includes("cdn-cgi")).slice(-60).join("\n"));
  process.exitCode = 1;
} finally {
  // Solo el árbol del proceso que abrió esta prueba, por su PID exacto.
  if (dev.exitCode === null) spawnSync("taskkill", ["/PID", String(dev.pid), "/T", "/F"], { stdio: "ignore" });
  api.close();
  api.closeAllConnections?.();
  fs.rmSync(run, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
}
