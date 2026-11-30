import test from "node:test";
import assert from "node:assert/strict";
import { createLocalWorkerServer } from "../local-server.mjs";
import { computeHmacSha256Hex } from "../src/auth.mjs";
import { FakeGitHub } from "../src/github_fake.mjs";
import { SupportHubCore } from "../src/hub.mjs";
import { loadPartitionedHubState, savePartitionedHubState } from "../src/storage.mjs";

const TOKEN = "demo-local-token";
const NODE_A = "estacion-demo-1";
const HOOK_SECRET = "secreto-de-prueba";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let ulid = 0;
const nextId = () => `01JDXHARD${String(++ulid).padStart(17, "0")}`;

function telemetry(overrides = {}) {
  return {
    schema_version: "1.1",
    event_id: nextId(),
    seq: ulid,
    node_id: NODE_A,
    agent_version: "0.1.0",
    timestamp: new Date().toISOString(),
    state: "HEALTHY",
    source: "proactive_watchdog",
    layers: { os_online: true, chrome_running: true, extension_ping_ms: 12 },
    apps: {},
    incident: null,
    telemetry_window_sec: 60,
    ...overrides,
  };
}

function incident(overrides = {}, event = {}) {
  return telemetry({
    state: "HUNTING",
    incident: { code: "CAPTURE_ROT", app: "pedidosya", extension_version: "1.4.5", url_path: "/orders", ...overrides },
    ...event,
  });
}

async function withApp(env, fn) {
  const github = new FakeGitHub();
  const app = createLocalWorkerServer({
    quiet: true,
    github,
    env: { GATO_TOKEN: TOKEN, GITHUB_WEBHOOK_SECRET: HOOK_SECRET, GITHUB_REPO: "demo/ensayo", GATO_REALM_NAME: "Restaurante Ejemplo", GATO_REALM_LABEL: "crm", ...env },
  });
  const { baseUrl } = await app.listen(0);
  const call = async (path, { method = "GET", body, headers, token = TOKEN } = {}) => {
    const res = await fetch(`${baseUrl}${path}`, {
      method,
      headers: headers || { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
    });
    return { status: res.status, json: await res.json() };
  };
  const send = (ev) => call("/api/v1/telemetry", { method: "POST", body: ev });
  const pull = async (node = NODE_A) => (await call(`/api/v1/nodes/${node}/commands`)).json.commands;
  const answer = (command_id, verified, node = NODE_A) =>
    call(`/api/v1/nodes/${node}/command-result`, { method: "POST", body: { command_id, ok: true, verified } });
  const hook = async (number, { event = "issues", action = "closed", delivery = nextId() } = {}) => {
    const raw = JSON.stringify({ action, issue: { number }, repository: { full_name: "demo/ensayo" } });
    const out = await call("/api/v1/webhooks/github", {
      method: "POST",
      body: raw,
      headers: {
        "x-github-event": event,
        "x-github-delivery": delivery,
        "x-hub-signature-256": `sha256=${await computeHmacSha256Hex(HOOK_SECRET, raw)}`,
      },
    });
    await app.idle();
    return out;
  };
  const issues = () => [...github.issues.values()];
  try {
    await fn({ app, github, send, pull, answer, hook, issues });
  } finally {
    await app.close();
  }
}

test("pullCommands renueva el reloj deadman y evita falsos NODE_SILENT en estaciones sanas", () =>
  withApp({ DEADMAN_MS: "160" }, async ({ app, send, pull, issues }) => {
    await send(telemetry());
    for (let i = 0; i < 4; i++) {
      await sleep(75);
      await pull();
    }
    await app.idle();
    assert.equal(issues().length, 0);
  }));

test("storage particionado supera 200 KiB totales sin violar el tope de 128 KiB por clave", async () => {
  const map = new Map();
  const fakeStorage = {
    async get(k) {
      const v = map.get(k);
      return v === undefined ? undefined : structuredClone(v);
    },
    async put(k, v) {
      const size = JSON.stringify(v).length;
      if (size > 131_072) throw new Error(`value_too_large:${k}:${size}`);
      map.set(k, structuredClone(v));
    },
    async delete(k) {
      map.delete(k);
    },
  };

  const records = {};
  for (let i = 1; i <= 180; i++) {
    records[i] = { number: i, fp: `rappi/CAPTURE_ROT/1.${i}`, title: "x".repeat(700), state: "open", nodes: { n1: { status: "affected" } } };
  }
  const jobs = [];
  for (let j = 1; j <= 60; j++) {
    jobs.push({ id: j, type: "report", nextAt: 0, attempts: 0, payload: "y".repeat(1600) });
  }
  const bigState = { records, jobs, created: [1, 2], deliveries: ["d1"], lastSyncAt: 123, lastError: null, seq: 60 };
  assert.ok(JSON.stringify(bigState).length > 220_000);

  await savePartitionedHubState(fakeStorage, bigState);
  const loaded = await loadPartitionedHubState(fakeStorage);
  assert.equal(Object.keys(loaded.records).length, 180);
  assert.equal(loaded.jobs.length, 60);

  delete bigState.records[1];
  bigState.jobs.shift();
  await savePartitionedHubState(fakeStorage, bigState);
  assert.equal(map.has("hub:rec:1"), false);
  assert.equal(map.has("hub:job:1"), false);
});

test("bloque json gato-cliente entrega titulo, mensaje y pasos exactos", () =>
  withApp({}, async ({ github, send, pull, answer, hook }) => {
    const n = (await send(incident())).json.issue_id;
    const jsonComment = [
      "```json gato-cliente",
      JSON.stringify({
        titulo: "Rappi reparado",
        mensaje: "Tus pedidos ya entran sin demora.",
        pasos: ["Verifica la pestaña de Rappi"],
      }),
      "```",
    ].join("\n");
    github.humanClose(n, "completed", jsonComment);
    await hook(n);
    const [verify] = await pull();
    await answer(verify.command_id, true);
    const [fish] = await pull();
    assert.equal(fish.command.payload.title, "Rappi reparado");
    assert.equal(fish.command.payload.body_es, "Tus pedidos ya entran sin demora.");
    assert.deepEqual(fish.command.payload.guide_steps, ["Verifica la pestaña de Rappi"]);
  }));

test("verify_deploy perdido sin command-result se reenvia y reabre al agotar intentos", () =>
  withApp({ VERIFY_RETRY_MS: "45", VERIFY_MAX_ATTEMPTS: "2" }, async ({ app, github, send, pull, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed", "Para el cliente: listo");
    await hook(n);

    const first = await pull();
    assert.equal(first[0]?.command.cmd, "verify_deploy");
    // Se pierde la red: nunca se envía command-result del intento 1.
    let second = [];
    for (let i = 0; i < 15 && !second.length; i++) {
      await sleep(60);
      await app.idle();
      second = await pull();
    }
    assert.equal(second[0]?.command.cmd, "verify_deploy");

    // También se pierde el intento 2 -> al vencer debe reabrir automáticamente.
    for (let i = 0; i < 15 && issues()[0].state !== "open"; i++) {
      await sleep(60);
      await app.idle();
    }
    assert.equal(issues()[0].state, "open");
  }));

test("_enqueue no descarta un trabajo nuevo con la misma key mientras otro igual se ejecuta", async () => {
  const github = new FakeGitHub();
  const created = await github.createIssue({ title: "t", body: "<!-- gato:fp=alexa/CAPTURE_ROT/0.4.0 -->", labels: ["gato-cero"] });
  github.humanClose(created.number, "completed");

  let listCalls = 0;
  const origList = github.listComments.bind(github);
  let hub;
  github.listComments = async (num) => {
    listCalls += 1;
    const snapshot = await origList(num);
    if (listCalls === 1) {
      // Mientras el primer notify está en vuelo tras leer la foto inicial, entra el comentario autorizado y otro notify.
      github.humanComment(num, "Para el cliente: Arreglado al vuelo.");
      hub._enqueue({ type: "notify", key: `notify:${num}`, number: num });
      await sleep(15);
    }
    return snapshot;
  };

  const sent = [];
  hub = new SupportHubCore({
    env: { GATO_AUTHORS: "autor-ejemplo" },
    github,
    sendToNode: async (nodeId, cmd) => sent.push({ nodeId, cmd }),
  });
  hub.state.records[created.number] = {
    number: created.number,
    fp: "alexa/CAPTURE_ROT/0.4.0",
    title: "t",
    labels: ["gato-cero", "resuelto"],
    state: "closed",
    stateReason: "completed",
    closedAtMs: Date.now(),
    duplicateOf: null,
    cutoffMs: 0,
    nodes: { [NODE_A]: { client: "ejemplo", status: "verified", attempts: 1, nextAttemptAt: null, verifiedAtMs: Date.now(), notified: false, reported: false } },
  };
  hub._enqueue({ type: "notify", key: `notify:${created.number}`, number: created.number });
  await hub.drain();
  assert.equal(listCalls, 2);
  assert.ok(sent.some((s) => s.cmd.cmd === "push_notice"));
});

test("ZONES clasifica indrive y yape sin caer en Otro", () =>
  withApp({}, async ({ send, issues }) => {
    await send(incident({ app: "indrive" }));
    await send(incident({ app: "yape" }));
    assert.equal(issues().length, 2);
    for (const iss of issues()) {
      assert.ok(!iss.body.includes("### Parte del CRM\nOtro"), iss.body);
    }
  }));
