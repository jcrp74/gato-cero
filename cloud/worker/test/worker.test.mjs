import test from "node:test";
import assert from "node:assert/strict";
import { createLocalWorkerServer } from "../local-server.mjs";
import { computeHmacSha256Hex, sha256Hex } from "../src/auth.mjs";
import { FakeGitHub } from "../src/github_fake.mjs";
import { SupportHubCore } from "../src/hub.mjs";
import { msUntilOpen } from "../src/logic.mjs";
import { route } from "../src/router.mjs";

const TOKEN = "demo-local-token";
const NODE_A = "estacion-demo-1";
const NODE_B = "estacion-demo-2";
const HOOK_SECRET = "secreto-de-prueba";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let ulid = 0;
const nextId = () => `01JDXTEST${String(++ulid).padStart(17, "0")}`;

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

function userReport(note, event = {}) {
  return telemetry({
    source: "user_report",
    incident: { code: "USER_REPORT", app: "rappi", extension_version: "1.4.5", user_note: note },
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
  const hook = async (number, { event = "issues", action = "closed", delivery = nextId(), repo = "demo/ensayo", secret = HOOK_SECRET } = {}) => {
    const raw = JSON.stringify({ action, issue: { number }, repository: { full_name: repo } });
    const out = await call("/api/v1/webhooks/github", {
      method: "POST",
      body: raw,
      headers: {
        "x-github-event": event,
        "x-github-delivery": delivery,
        "x-hub-signature-256": `sha256=${await computeHmacSha256Hex(secret, raw)}`,
      },
    });
    await app.idle();
    return out;
  };
  const issues = () => [...github.issues.values()];
  try {
    await fn({ app, github, call, send, pull, answer, hook, issues, baseUrl });
  } finally {
    await app.close();
  }
}

test("el Worker real no tiene clave por defecto y cada clave sirve solo para su estación", async () => {
  const env = { GATO_NODES: JSON.stringify({ [await sha256Hex("clave-a")]: { node: NODE_A, client: "ejemplo" } }) };
  const seen = [];
  const deps = {
    env,
    waitUntil: () => {},
    hub: { listIssues: async () => [] },
    node: (id) => ({ telemetry: async () => (seen.push(id), { ok: true }), pullCommands: async () => ({ commands: [] }) }),
  };
  const ask = (path, token, body) =>
    route(
      new Request(`http://w${path}`, {
        method: body ? "POST" : "GET",
        headers: token ? { Authorization: `Bearer ${token}` } : {},
        body: body ? JSON.stringify(body) : undefined,
      }),
      deps
    ).then((r) => r.status);

  assert.equal(await ask("/api/v1/telemetry", null, { node_id: NODE_A }), 401);
  assert.equal(await ask("/api/v1/telemetry", TOKEN, { node_id: NODE_A }), 401);
  assert.equal(await ask("/api/v1/telemetry", "clave-a", { node_id: NODE_A }), 200);
  assert.equal(await ask("/api/v1/telemetry", "clave-a", { node_id: NODE_B }), 403);
  assert.equal(await ask(`/api/v1/nodes/${NODE_A}/commands`, "clave-a"), 200);
  assert.equal(await ask(`/api/v1/nodes/${NODE_B}/commands`, "clave-a"), 403);
  // Sin GATO_CTL_TOKEN nadie entra al plano de control, tampoco con una clave de estación.
  assert.equal(await ask("/api/v1/ctl/issues", "clave-a"), 401);
  env.GATO_CTL_TOKEN = "clave-control";
  assert.equal(await ask("/api/v1/ctl/issues", "clave-control"), 200);
  assert.equal(await ask("/api/v1/telemetry", "clave-control", { node_id: NODE_A }), 401);
  assert.deepEqual(seen, [NODE_A]);
});

test("un mismo fallo en dos estaciones es un solo issue, sin ruido por cada latido", () =>
  withApp({}, async ({ send, issues }) => {
    const first = incident();
    const a = await send(first);
    assert.equal(a.json.issue_id, 148);
    const retry = await send(first);
    assert.equal(retry.json.deduplicated, true);
    assert.equal(retry.json.issue_id, 148);
    for (let i = 0; i < 4; i++) await send(incident());
    assert.equal(issues().length, 1);
    assert.equal(issues()[0].comments.length, 0);
    assert.deepEqual(issues()[0].labels, ["gato-cero", "nuevo", "error", "crm"]);
    assert.match(issues()[0].body, /<!-- gato:fp=pedidosya\/CAPTURE_ROT\/1\.4\.5 -->/);

    for (let i = 0; i < 3; i++) await send(incident({}, { node_id: NODE_B }));
    assert.equal(issues().length, 1);
    assert.equal(issues()[0].comments.length, 1);
    assert.match(issues()[0].comments[0].body, new RegExp(NODE_B));
  }));

test("cerrar como completado: comprueba y avisa solo con 'Para el cliente:', sin borrar etiquetas ajenas", () =>
  withApp({}, async ({ github, send, pull, answer, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    await github.addLabels(n, ["puesta-a-mano"]);
    github.humanClose(n, "completed", "Para el cliente: Ya entran sus pedidos.\n- Revise PedidosYa");
    assert.equal((await hook(n)).status, 202);

    assert.deepEqual([...issues()[0].labels].sort(), ["crm", "error", "gato-cero", "puesta-a-mano", "resuelto"]);
    const [verify, ...rest] = await pull();
    assert.equal(rest.length, 0);
    assert.equal(verify.command.cmd, "verify_deploy");
    assert.equal(verify.command.payload.issue_id, n);

    await answer(verify.command_id, true);
    const [fish] = await pull();
    assert.equal(fish.command.cmd, "push_notice");
    assert.equal(fish.command.payload.kind, "fish_delivered");
    assert.equal(fish.command.payload.body_es, "Ya entran sus pedidos.");
    assert.deepEqual(fish.command.payload.guide_steps, ["Revise PedidosYa"]);
    // Repetir el resultado o el webhook no repite el aviso.
    await answer(verify.command_id, true);
    await hook(n);
    assert.equal((await pull()).length, 0);
    assert.equal(issues()[0].state, "closed");
  }));

test("sin mensaje autorizado no llega nada al cliente; al escribirlo después, llega", () =>
  withApp({}, async ({ github, send, pull, answer, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed", "Para el cliente: texto de un extraño", "otra-persona");
    await hook(n);
    const [verify] = await pull();
    await answer(verify.command_id, true);
    assert.equal((await pull()).length, 0);
    assert.match(issues()[0].comments.at(-1).body, /No avisé al cliente/);

    github.humanComment(n, "Para el cliente: Listo, ya quedó.");
    await hook(n, { event: "issue_comment", action: "created" });
    const [fish] = await pull();
    assert.equal(fish.command.payload.body_es, "Listo, ya quedó.");
  }));

test("un aviso de un cierre anterior no se reenvía en el siguiente", () =>
  withApp({}, async ({ github, send, pull, answer, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    const closeAndVerify = async (comment) => {
      github.humanClose(n, "completed", comment);
      await hook(n);
      const [verify] = await pull();
      await answer(verify.command_id, true);
      return pull();
    };
    const first = await closeAndVerify("Para el cliente: Primer arreglo.");
    assert.equal(first[0].command.payload.body_es, "Primer arreglo.");
    await sleep(5);
    github.humanComment(n, "Para el cliente: Dato extra del primer arreglo.");
    await hook(n, { event: "issue_comment", action: "created" });
    await sleep(5);
    await github.setState(n, "open");
    await hook(n, { action: "reopened" });
    await sleep(5);

    assert.equal((await closeAndVerify(null)).length, 0);
    assert.match(issues()[0].comments.at(-1).body, /No avisé al cliente/);

    await sleep(5);
    github.humanComment(n, "Para el cliente: Segundo arreglo.");
    await hook(n, { event: "issue_comment", action: "created" });
    const [fish] = await pull();
    assert.equal(fish.command.payload.body_es, "Segundo arreglo.");
  }));

test("si la comprobación falla tres veces, reabre y no avisa", () =>
  withApp({ VERIFY_RETRY_MS: "30" }, async ({ github, send, pull, answer, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed", "Para el cliente: arreglado");
    await hook(n);
    for (let attempt = 1; attempt <= 3; attempt++) {
      let commands = [];
      for (let i = 0; i < 40 && !commands.length; i++) {
        commands = await pull();
        if (!commands.length) await sleep(25);
      }
      assert.equal(commands[0]?.command.cmd, "verify_deploy", `intento ${attempt}`);
      await answer(commands[0].command_id, false);
    }
    assert.equal(issues()[0].state, "open");
    assert.ok(issues()[0].labels.includes("nuevo"));
    assert.ok(!issues()[0].labels.includes("resuelto"));
    assert.equal((await pull()).length, 0);
  }));

test("descartado: etiqueta no-se-hace, sin comprobación y sin reabrir si vuelve a pasar", () =>
  withApp({}, async ({ github, send, pull, hook, issues }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "not_planned");
    await hook(n);
    assert.ok(issues()[0].labels.includes("no-se-hace"));
    assert.equal((await pull()).length, 0);
    await sleep(5);
    assert.equal((await send(incident())).json.issue_id, n);
    assert.equal(issues()[0].state, "closed");
    assert.equal(issues().length, 1);
  }));

test("reabre si el fallo vuelve después de comprobado, pero no por un evento viejo", () =>
  withApp({}, async ({ github, send, pull, answer, hook, issues }) => {
    const old = new Date(Date.now() - 60_000).toISOString();
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed");
    await hook(n);
    const [verify] = await pull();
    await send(incident()); // mientras se comprueba no se reabre
    assert.equal(issues()[0].state, "closed");
    await answer(verify.command_id, true);
    await send(incident({}, { timestamp: old }));
    assert.equal(issues()[0].state, "closed");
    await sleep(10);
    await send(incident());
    assert.equal(issues()[0].state, "open");
    assert.ok(issues()[0].labels.includes("nuevo"));
    assert.equal(issues().length, 1);
  }));

test("cada reporte de usuario es un issue ordenado y limpio en el servidor", () =>
  withApp({}, async ({ send, issues }) => {
    const note = "No entran pedidos @renato llamar al 999 888 777 o a persona@correo.pe ver http://x.pe/a ``` fin";
    const ev = userReport(note);
    await send(ev);
    await send(ev);
    await send(userReport("Va lento"));
    assert.equal(issues().length, 2);
    const [first, second] = issues();
    for (const heading of ["### CRM", "### Parte del CRM", "### ¿Cuánto frena el trabajo?", "### Qué pasó", "### Fecha y hora (Lima)"]) {
      assert.ok(first.body.includes(heading), heading);
    }
    assert.ok(!/999 888 777|persona@correo|http:\/\/x\.pe/.test(first.body));
    assert.match(first.body, /```text\n[^`]*@renato[^`]*\n```/);
    assert.ok(first.labels.includes("critico"));
    assert.ok(!second.labels.includes("critico"));
  }));

test("la opinión negativa reabre solo issues propios y no duplica el reporte; la positiva no cierra", () =>
  withApp({}, async ({ github, call, send, issues }) => {
    const n = (await send(incident())).json.issue_id;
    const feedback = (node, body) => call(`/api/v1/nodes/${node}/feedback`, { method: "POST", body });

    const yes = await feedback(NODE_A, { notice_id: "x", issue_id: n, helpful: true });
    assert.equal(yes.json.action, "confirmed");
    assert.equal(issues()[0].state, "open");

    github.humanClose(n, "completed");
    await call("/api/v1/ctl/sync", { method: "POST" });
    const foreign = await feedback(NODE_B, { notice_id: "x", issue_id: n, helpful: false, comment: "ajeno" });
    assert.equal(foreign.json.action, "ignored");
    assert.equal(issues()[0].state, "closed");

    const follow = userReport("Sigue fallando");
    const no = await feedback(NODE_A, { notice_id: "x", issue_id: n, helpful: false, comment: "Sigue fallando", snapshot: follow });
    assert.equal(no.json.action, "reopened");
    assert.equal(issues()[0].state, "open");
    assert.ok(issues()[0].comments.some((c) => c.body.includes("Sigue fallando")));
    await send(follow);
    assert.equal(issues().length, 1);
  }));

test("webhook: firma obligatoria, otro repo ignorado y entrega repetida sin efecto", () =>
  withApp({}, async ({ github, call, send, pull, hook }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed");
    assert.equal((await hook(n, { secret: "otro" })).status, 401);
    assert.equal((await call("/api/v1/webhooks/github", { method: "POST", body: { action: "closed" } })).status, 401);
    assert.equal((await hook(n, { repo: "otro/repo" })).json.ignored, true);
    assert.equal((await pull()).length, 0);
    await hook(n, { delivery: "entrega-1" });
    assert.equal((await pull()).length, 1);
    const writes = github.writes.length;
    await hook(n, { delivery: "entrega-1" });
    assert.equal(github.writes.length, writes);
  }));

test("el repaso recupera un cierre cuyo aviso no llegó", () =>
  withApp({}, async ({ github, call, send, pull }) => {
    const n = (await send(incident())).json.issue_id;
    github.humanClose(n, "completed");
    assert.equal((await call("/api/v1/ctl/sync", { method: "POST" })).json.ok, true);
    assert.equal((await pull())[0].command.cmd, "verify_deploy");
  }));

test("con GitHub caído el programa recibe respuesta y el issue se crea una sola vez después", () =>
  withApp({}, async ({ app, github, call, send, issues }) => {
    github.failures = 2;
    const out = await send(incident());
    assert.equal(out.status, 200);
    assert.equal(out.json.issue_id, null);
    assert.equal(issues().length, 0);
    assert.equal((await call("/api/v1/ctl/health")).json.pending_jobs, 1);
    github.failures = 0;
    app.hub.state.jobs.forEach((j) => (j.nextAt = 0));
    await app.hub.drain();
    await send(incident());
    assert.equal(issues().length, 1);
  }));

test("tope de issues nuevos por hora", () =>
  withApp({ GATO_MAX_NEW_ISSUES_PER_HOUR: "2" }, async ({ app, send, issues }) => {
    for (let i = 0; i < 4; i++) await send(userReport(`reporte ${i}`));
    assert.equal(issues().length, 2);
    assert.equal(app.hub.state.jobs.length, 2);
  }));

test("un problema conocido escrito a mano se reconoce por su huella", () =>
  withApp({}, async ({ github, send, issues }) => {
    await github.createIssue({ title: "Rappi cambió la pantalla", body: "<!-- gato:fp=rappi/CAPTURE_ROT -->", labels: ["gato-cero"] });
    const out = await send(incident({ app: "rappi", extension_version: "9.9.9" }));
    assert.equal(out.json.issue_id, 148);
    assert.equal(issues().length, 1);
    assert.equal(issues()[0].comments.length, 1);
  }));

test("el registro central sobrevive a un reinicio", async () => {
  const github = new FakeGitHub();
  let saved = null;
  const make = () =>
    new SupportHubCore({
      env: {},
      github,
      sendToNode: async () => {},
      loadState: async () => saved && structuredClone(saved),
      saveState: async (s) => (saved = structuredClone(s)),
    });
  const input = { nodeId: NODE_A, client: "ejemplo", app: "rappi", code: "READ_TIMEOUT" };
  const first = await make().report(input);
  const second = await make().report(input);
  assert.equal(second.issue_id, first.issue_id);
  assert.equal(github.issues.size, 1);
});

test("estación en silencio: un issue crítico y un solo aviso cuando vuelve", () =>
  withApp({ DEADMAN_MS: "150" }, async ({ app, call, send, issues }) => {
    await send(telemetry());
    await sleep(320);
    await app.idle();
    const status = (await call(`/api/v1/ctl/nodes/${NODE_A}/status`)).json;
    assert.equal(status.state, "NODE_SILENT");
    assert.equal(issues().length, 1);
    assert.ok(issues()[0].labels.includes("critico"));
    await send(telemetry());
    await send(telemetry());
    assert.equal(issues()[0].comments.length, 1);
    assert.equal(issues()[0].state, "open");
  }));

test("fuera del horario del local el silencio no abre issue", async () => {
  const hhmm = (ms) => new Date(ms - 5 * 3600_000).toISOString().slice(11, 16);
  const hours = `${hhmm(Date.now() + 2 * 3600_000)}-${hhmm(Date.now() + 3 * 3600_000)}`;
  assert.ok(msUntilOpen(hours, Date.now()) > 0);
  assert.equal(msUntilOpen("10:00-22:30", Date.parse("2026-11-28T17:00:00Z")), 0); // 12:00 Lima
  assert.equal(msUntilOpen("10:00-22:30", Date.parse("2026-11-28T14:00:00Z")), 3600_000); // 09:00 Lima
  const nodes = JSON.stringify({ [await sha256Hex("clave-a")]: { node: NODE_A, client: "ejemplo", hours } });
  await withApp({ DEADMAN_MS: "100", GATO_NODES: nodes }, async ({ app, send, issues }) => {
    await send(telemetry());
    await sleep(250);
    await app.idle();
    assert.equal(issues().length, 0);
  });
});

test("WhatsApp caído: un issue sin comentarios repetidos y acepta la firma del taller", () =>
  withApp({ WHATSAPP_WEBHOOK_SECRET: "secreto-taller" }, async ({ call, issues }) => {
    const beat = async (ok, signed = true) => {
      const raw = JSON.stringify({ instancia: "vultr-wa-1", puente: { ok, conectado: ok }, cola: { pendientes: 4 } });
      return call("/taller/evento", {
        method: "POST",
        body: raw,
        headers: signed ? { "x-taller-firma": await computeHmacSha256Hex("secreto-taller", raw) } : {},
      });
    };
    assert.equal((await beat(true, false)).status, 401);
    assert.equal((await beat(true)).json.whatsapp_cloud.ok, true);
    const down = await beat(false);
    for (let i = 0; i < 3; i++) await beat(false);
    assert.equal(down.json.issue_id, 148);
    assert.equal(issues().length, 1);
    assert.equal(issues()[0].comments.length, 0);
    assert.ok(issues()[0].labels.includes("taller"));
    await beat(true);
    assert.equal(issues()[0].comments.length, 1);
  }));

test("silencio del puente de WhatsApp abre su issue", () =>
  withApp({ WHATSAPP_STALE_MS: "60", WHATSAPP_ALERT_MS: "150" }, async ({ app, call, issues }) => {
    await call("/taller/evento", { method: "POST", body: { puente: { ok: true, conectado: true } } });
    await sleep(300);
    await app.idle();
    assert.equal(issues().length, 1);
    assert.match(issues()[0].title, /WHATSAPP_BRIDGE_DOWN/);
  }));

test("plano de control: lista cerrada C6, espera de resultado y límite de tamaño", () =>
  withApp({}, async ({ call, pull, answer }) => {
    const path = `/api/v1/ctl/nodes/${NODE_A}/command`;
    const bad = await call(path, { method: "POST", body: { command: { cmd: "exec_shell" }, wait_ms: 100 } });
    assert.equal(bad.status, 400);
    assert.match(bad.json.error, /C6_FORBIDDEN_COMMAND/);
    const waiting = call(path, { method: "POST", body: { command: { cmd: "collect_diag" }, wait_ms: 2000 } });
    await sleep(40);
    const [command] = await pull();
    await answer(command.command_id, null);
    assert.equal((await waiting).json.pending, false);
    const huge = await call("/api/v1/telemetry", { method: "POST", body: "x".repeat(300_000) });
    assert.equal(huge.status, 413);
    const health = await call("/health", { headers: {} });
    assert.equal(health.json.mode, "local-demo");
  }));
