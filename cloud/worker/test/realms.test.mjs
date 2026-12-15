// 29/11/2026: realms (una sola central, un realm por CRM) y horario por día de la semana.
import test from "node:test";
import assert from "node:assert/strict";
import { createLocalWorkerServer } from "../local-server.mjs";
import { computeHmacSha256Hex, sha256Hex } from "../src/auth.mjs";
import { FakeGitHub } from "../src/github_fake.mjs";
import { msUntilOpen, parseSchedule } from "../src/logic.mjs";
import { DEFAULT_STATION_POLICY, realmEnv, realmOverrides, realmPolicy, realmRegistry } from "../src/realms.mjs";
import { route } from "../src/router.mjs";
import { manifestFor } from "../src/setup_github.mjs";

const HOUR = 3600_000;
/** Hora de Lima -> milisegundos UTC (Lima = UTC-5). */
const lima = (y, m, d, h, mi = 0) => Date.UTC(y, m - 1, d, h + 5, mi);
const HORARIO = "lun-sab 10:00-22:00; dom 09:00-18:00";

test("horario semanal: lunes a sábado de 10 a 22, domingo de 9 a 18", () => {
  // 30/11/2026 es lunes; 29/11/2026 es domingo.
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 30, 21, 59)), 0);
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 30, 22, 30)), 11.5 * HOUR); // abre el martes a las 10
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 30, 9, 0)), HOUR);
  assert.equal(msUntilOpen(HORARIO, lima(2026, 12, 5, 23, 0)), 10 * HOUR); // sábado 23:00 -> domingo 09:00
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 29, 17, 59)), 0); // domingo dentro
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 29, 18, 30)), 15.5 * HOUR); // domingo 18:30 -> lunes 10:00
  assert.equal(msUntilOpen(HORARIO, lima(2026, 11, 29, 8, 0)), HOUR);
});

test("horario: el formato de un solo tramo sigue igual y los errores dejan la estación siempre vigilada", () => {
  assert.equal(msUntilOpen("10:00-22:30", Date.parse("2026-11-28T17:00:00Z")), 0);
  assert.equal(msUntilOpen("10:00-22:30", Date.parse("2026-11-28T14:00:00Z")), HOUR);
  assert.equal(msUntilOpen("20:00-02:00", lima(2026, 11, 30, 1, 0)), 0); // tramo que cruza la medianoche
  assert.equal(msUntilOpen("dom 20:00-02:00", lima(2026, 11, 30, 1, 0)), 0); // sigue el tramo del domingo
  assert.equal(msUntilOpen("dom 20:00-02:00", lima(2026, 11, 30, 3, 0)), 6 * 24 * HOUR + 17 * HOUR);
  assert.equal(parseSchedule("lun-sab diez"), null);
  assert.equal(parseSchedule(""), null);
  assert.equal(msUntilOpen("cualquier cosa", lima(2026, 11, 30, 3, 0)), 0);
  const week = parseSchedule(HORARIO);
  assert.deepEqual(week[0], [540, 1080]);
  assert.deepEqual(week[1], [600, 1320]);
  assert.deepEqual(week[6], [600, 1320]);
});

const REALMS = JSON.stringify({
  a: { name: "Cliente A", label: "crm-a", repo: "demo/a", authors: "autor-ejemplo", hours: "" },
  b: { name: "Cliente B", label: "crm-b", repo: "demo/b", authors: "autor-ejemplo" },
});

test("realmEnv: cada realm ve solo sus secretos; nunca los sin sufijo ni los de otro realm", () => {
  const env = {
    GATO_REALMS: REALMS,
    GITHUB_APP_ID: "global",
    GITHUB_WEBHOOK_SECRET: "global",
    GITHUB_APP_ID__A: "app-a",
    GITHUB_WEBHOOK_SECRET__A: "hook-a",
    GITHUB_APP_ID__B: "app-b",
  };
  assert.deepEqual(Object.keys(realmRegistry(env)), ["a", "b"]);
  const a = realmEnv(env, "a");
  const b = realmEnv(env, "b");
  const x = realmEnv(env, "inexistente");
  assert.equal(a.GITHUB_APP_ID, "app-a");
  assert.equal(a.GITHUB_WEBHOOK_SECRET, "hook-a");
  assert.equal(a.GITHUB_REPO, "demo/a");
  assert.equal(b.GITHUB_APP_ID, "app-b");
  assert.equal(b.GITHUB_WEBHOOK_SECRET, undefined);
  assert.equal(b.GITHUB_REPO, "demo/b");
  assert.equal(x.GITHUB_APP_ID, undefined);
  assert.equal(x.GITHUB_REPO, "");
  // Modo único: sin GATO_REALMS todo queda como antes.
  const solo = { GITHUB_REPO: "demo/ensayo", GITHUB_APP_ID: "global" };
  assert.equal(realmEnv(solo, "ejemplo"), solo);
});

async function withRealms(fn) {
  const githubs = { a: new FakeGitHub({ startIssueId: 10 }), b: new FakeGitHub({ startIssueId: 500 }) };
  const nodes = JSON.stringify({
    [await sha256Hex("clave-a")]: { node: "caja-1", realm: "a" },
    [await sha256Hex("clave-b")]: { node: "caja-1", realm: "b" },
    [await sha256Hex("clave-z")]: { node: "caja-9", realm: "no-existe" },
  });
  const app = createLocalWorkerServer({
    quiet: true,
    githubFor: (realm) => githubs[realm],
    env: {
      GATO_REALMS: REALMS,
      GATO_NODES: nodes,
      GATO_CTL_TOKEN: "clave-control",
      GITHUB_WEBHOOK_SECRET: "global",
      GITHUB_WEBHOOK_SECRET__A: "hook-a",
      GITHUB_WEBHOOK_SECRET__B: "hook-b",
    },
  });
  const { baseUrl } = await app.listen(0);
  const call = async (path, { method = "GET", body, headers = {}, token } = {}) => {
    const res = await fetch(`${baseUrl}${path}`, {
      method,
      headers: { ...(token ? { Authorization: `Bearer ${token}` } : {}), "Content-Type": "application/json", ...headers },
      body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
    });
    return { status: res.status, json: await res.json() };
  };
  let n = 0;
  const incident = (node = "caja-1") => ({
    schema_version: "1.1",
    event_id: `01JDXREALM${String(++n).padStart(16, "0")}`,
    seq: n,
    node_id: node,
    agent_version: "0.1.0",
    timestamp: new Date().toISOString(),
    state: "HUNTING",
    source: "proactive_watchdog",
    layers: { os_online: true, chrome_running: true, extension_ping_ms: 12 },
    apps: {},
    incident: { code: "CAPTURE_ROT", app: "pedidosya", extension_version: "1.4.5", url_path: "/orders" },
    telemetry_window_sec: 60,
  });
  const hook = async (realmPath, { repo, secret, number }) => {
    const raw = JSON.stringify({ action: "closed", issue: { number }, repository: { full_name: repo } });
    const out = await call(`/api/v1/webhooks/github${realmPath}`, {
      method: "POST",
      body: raw,
      headers: {
        "x-github-event": "issues",
        "x-github-delivery": `d-${++n}`,
        "x-hub-signature-256": `sha256=${await computeHmacSha256Hex(secret, raw)}`,
      },
    });
    await app.idle();
    return out;
  };
  try {
    await fn({ app, githubs, call, incident, hook });
  } finally {
    await app.close();
  }
}

test("aislamiento: dos realms con una estación del mismo nombre no se tocan", () =>
  withRealms(async ({ app, githubs, call, incident }) => {
    const a = await call("/api/v1/telemetry", { method: "POST", token: "clave-a", body: incident() });
    assert.equal(a.status, 200);
    assert.equal(a.json.issue_id, 10);
    await app.idle();
    assert.equal(githubs.a.issues.size, 1);
    assert.equal(githubs.b.issues.size, 0);
    const issueA = [...githubs.a.issues.values()][0];
    assert.ok(issueA.labels.includes("crm-a"));
    assert.match(issueA.body, /Cliente A/);

    const b = await call("/api/v1/telemetry", { method: "POST", token: "clave-b", body: incident() });
    assert.equal(b.json.issue_id, 500);
    await app.idle();
    assert.equal(githubs.a.issues.size, 1);
    assert.equal(githubs.b.issues.size, 1);
    assert.ok([...githubs.b.issues.values()][0].labels.includes("crm-b"));
    // Cada estación tiene su propia libreta.
    assert.ok(app.nodes.has("a:caja-1"));
    assert.ok(app.nodes.has("b:caja-1"));

    // Una estación de un realm que no existe no entra.
    const z = await call("/api/v1/telemetry", { method: "POST", token: "clave-z", body: incident("caja-9") });
    assert.equal(z.status, 403);

    // El plano de control ve cada realm por separado.
    const realms = await call("/api/v1/ctl/realms", { token: "clave-control" });
    assert.deepEqual(realms.json.realms, [{ id: "a", repo: "demo/a" }, { id: "b", repo: "demo/b" }]);
    const listA = await call("/api/v1/ctl/issues?realm=a", { token: "clave-control" });
    const listB = await call("/api/v1/ctl/issues?realm=b", { token: "clave-control" });
    assert.deepEqual(listA.json.issues.map((i) => i.issue_id ?? i.number), [10]);
    assert.deepEqual(listB.json.issues.map((i) => i.issue_id ?? i.number), [500]);
    assert.equal((await call("/api/v1/ctl/issues?realm=zz", { token: "clave-control" })).status, 404);
    assert.equal((await call("/api/v1/ctl/nodes/b:caja-1/status", { token: "clave-control" })).status, 200);
  }));

test("avisos de GitHub: cada realm solo acepta su firma y su repo", () =>
  withRealms(async ({ githubs, call, incident, hook }) => {
    await call("/api/v1/telemetry", { method: "POST", token: "clave-a", body: incident() });
    githubs.a.humanClose(10, "completed", "Para el cliente: listo");
    // Firma del realm b o la global sin sufijo: rechazadas en el realm a.
    assert.equal((await hook("/a", { repo: "demo/a", secret: "hook-b", number: 10 })).status, 401);
    assert.equal((await hook("/a", { repo: "demo/a", secret: "global", number: 10 })).status, 401);
    // Firma correcta pero repo de otro realm: se ignora.
    const otro = await hook("/a", { repo: "demo/b", secret: "hook-a", number: 10 });
    assert.equal(otro.json.ignored, true);
    // Realm inexistente: no existe la ruta.
    assert.equal((await hook("/zz", { repo: "demo/a", secret: "hook-a", number: 10 })).status, 404);
    const ok = await hook("/a", { repo: "demo/a", secret: "hook-a", number: 10 });
    assert.equal(ok.status, 202);
  }));

test("alta de la App por realm: aviso y regreso con el id del realm", async () => {
  const env = { GATO_REALMS: REALMS, GATO_SETUP_STATE: "estado-de-prueba-0123456789", GATO_CTL_TOKEN: "ctl" };
  const m = manifestFor("https://gato.example", env, "b");
  assert.equal(m.hook_attributes.url, "https://gato.example/api/v1/webhooks/github/b");
  assert.equal(m.redirect_url, "https://gato.example/api/v1/setup/github/callback/b");
  assert.match(m.description, /demo\/b/);
  const saved = {};
  const deps = {
    env,
    node: () => ({}),
    hub: {},
    hubFor: (realm) => ({ setupPut: async (v) => ((saved[realm] = v), true), setupTake: async () => saved[realm] ?? null }),
    waitUntil: () => {},
  };
  const get = (path, headers = {}) => route(new Request(`https://gato.example${path}`, { headers }), deps);
  const page = await get("/api/v1/setup/github?s=estado-de-prueba-0123456789&realm=b");
  assert.equal(page.status, 200);
  assert.match(await page.text(), /webhooks\/github\/b/);
  assert.equal((await get("/api/v1/setup/github?s=estado-de-prueba-0123456789&realm=zz")).status, 404);
  const back = await get("/api/v1/setup/github/callback/b?code=codigo-de-prueba&state=estado-de-prueba-0123456789");
  assert.equal(back.status, 200);
  assert.equal(saved.b.code, "codigo-de-prueba");
  assert.equal(saved.a, undefined);
  const take = await get("/api/v1/ctl/setup/github?realm=b", { Authorization: "Bearer ctl" });
  assert.equal((await take.json()).code, "codigo-de-prueba");
});

test("la política del realm lleva nombre, insignia y conectores, y es completa para PCs anteriores", () => {
  const env = {
    GATO_REALMS: JSON.stringify({
      ejemplo: {
        name: "Restaurante Ejemplo",
        repo: "demo/a",
        badge: { label: "RE", bg: "#0f766e", fg: "#fff" },
        connectors: [{ id: "pedidosya" }, { id: "rappi", display_name: "Rappi Aliados", badge: { label: "RP<script>" } }, { id: "MAL ID" }],
        policy: { offline_threshold_sec: 45, realm: { name: "no" } },
      },
      vacio: { repo: "demo/b" },
    }),
  };
  const p = realmPolicy(env, "ejemplo");
  assert.deepEqual(p.realm, { id: "ejemplo", name: "Restaurante Ejemplo", badge: { label: "RE", bg: "#0f766e", fg: "#fff" } });
  assert.deepEqual(p.connectors, [{ id: "pedidosya" }, { id: "rappi", display_name: "Rappi Aliados" }]);
  assert.equal(p.offline_threshold_sec, 45);
  assert.equal(p.app_thresholds.length, DEFAULT_STATION_POLICY.app_thresholds.length);
  assert.ok(p.version >= 2);
  for (const k of Object.keys(DEFAULT_STATION_POLICY)) assert.ok(k in p, `falta ${k}`);
  const v = realmPolicy(env, "vacio");
  assert.deepEqual(v.realm, { id: "vacio" });
  assert.equal(v.connectors, undefined);
});

test("el plano de control manda la política del realm solo a la estación pedida", () =>
  withRealms(async ({ call }) => {
    const shown = await call("/api/v1/ctl/nodes/a:caja-1/realm-policy", { token: "clave-control" });
    assert.equal(shown.status, 200);
    assert.equal(shown.json.policy.realm.id, "a");
    assert.equal(shown.json.policy.realm.name, "Cliente A");
    const sent = await call("/api/v1/ctl/nodes/a:caja-1/realm-policy", { method: "POST", token: "clave-control" });
    assert.ok([200, 202].includes(sent.status), `estado ${sent.status}`);
    const pullA = await call("/api/v1/nodes/caja-1/commands", { token: "clave-a" });
    const cmds = pullA.json.commands.map((c) => c.command);
    assert.equal(cmds.length, 1);
    assert.equal(cmds[0].cmd, "sync_policy");
    assert.equal(cmds[0].payload.realm.name, "Cliente A");
    assert.equal(cmds[0].payload.offline_threshold_sec, DEFAULT_STATION_POLICY.offline_threshold_sec);
    const pullB = await call("/api/v1/nodes/caja-1/commands", { token: "clave-b" });
    assert.equal(pullB.json.commands.length, 0);
    assert.equal((await call("/api/v1/ctl/nodes/a:caja-1/realm-policy", { method: "POST" })).status, 401);
  }));

test("GATO_REALM_OVERRIDES: solo claves permitidas, solo su realm; ausente o inválido no cambia nada", () => {
  const base = {
    GATO_REALMS: JSON.stringify({
      a: { name: "Cliente A", repo: "demo/a", policy: { offline_threshold_sec: 45, allow_store_control: false } },
      b: { name: "Cliente B", repo: "demo/b" },
    }),
  };
  const sinOverride = { a: realmPolicy(base, "a"), b: realmPolicy(base, "b") };
  assert.equal(sinOverride.a.allow_store_control, false);
  assert.equal("allow_store_control" in sinOverride.b, false);

  const con = {
    ...base,
    GATO_REALM_OVERRIDES: JSON.stringify({
      a: { allow_store_control: true, offline_threshold_sec: 1, realm: { name: "x" }, version: 99 },
      b: { allow_store_control: "true" },
    }),
  };
  const a = realmPolicy(con, "a");
  assert.equal(a.allow_store_control, true);
  assert.deepEqual({ ...a, allow_store_control: false }, sinOverride.a); // nada más cambia
  assert.deepEqual(realmPolicy(con, "b"), sinOverride.b); // tipo incorrecto: se ignora
  assert.deepEqual(realmOverrides(con, "a"), { allow_store_control: true });
  assert.deepEqual(realmOverrides(con, "__proto__"), {});

  for (const malo of ["{no es json", "[]", "null", "5", JSON.stringify({ a: [true] }), JSON.stringify({ a: null })]) {
    const env = { ...base, GATO_REALM_OVERRIDES: malo };
    assert.deepEqual(realmPolicy(env, "a"), sinOverride.a, `override ${malo}`);
    assert.deepEqual(realmPolicy(env, "b"), sinOverride.b, `override ${malo}`);
  }
});
