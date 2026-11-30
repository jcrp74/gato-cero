// 28/11: alta de la GitHub App con un botón (src/setup_github.mjs) a través del router.
import test from "node:test";
import assert from "node:assert/strict";
import { route } from "../src/router.mjs";
import { manifestFor } from "../src/setup_github.mjs";

const STATE = "estado-de-prueba-0123456789";
const CTL = "clave-ctl-de-prueba";
const BASE = "https://gato.example.workers.dev";

function deps(extraEnv = {}) {
  let guardado = null;
  return {
    env: { GATO_SETUP_STATE: STATE, GATO_CTL_TOKEN: CTL, GITHUB_REPO: "dueno/crm-ejemplo", ...extraEnv },
    node: () => ({}),
    hub: {
      setupPut: async (v) => { guardado = v; return true; },
      setupTake: async () => { const v = guardado; guardado = null; return v; },
      health: async () => ({ ok: true }),
    },
    waitUntil: () => {},
  };
}
const get = (d, path, headers = {}) => route(new Request(BASE + path, { headers }), d);

test("sin GATO_SETUP_STATE el alta no existe", async () => {
  const r = await get(deps({ GATO_SETUP_STATE: "" }), "/api/v1/setup/github?s=x");
  assert.equal(r.status, 404);
});

test("la página exige el estado y lleva el manifiesto mínimo", async () => {
  const d = deps();
  assert.equal((await get(d, "/api/v1/setup/github?s=otro")).status, 403);
  const r = await get(d, "/api/v1/setup/github?s=" + STATE);
  assert.equal(r.status, 200);
  const t = await r.text();
  assert.match(t, /action="https:\/\/github\.com\/settings\/apps\/new\?state=estado-de-prueba-0123456789"/);
  assert.match(t, /name="manifest"/);
  const m = manifestFor(BASE, d.env);
  assert.deepEqual(m.default_permissions, { issues: "write", metadata: "read" });
  assert.deepEqual(m.default_events, ["issues", "issue_comment"]);
  assert.equal(m.hook_attributes.url, BASE + "/api/v1/webhooks/github");
  assert.equal(m.redirect_url, BASE + "/api/v1/setup/github/callback");
  assert.equal(m.public, false);
});

test("el regreso de GitHub guarda solo el código, y el plano de control lo entrega una vez", async () => {
  const d = deps();
  assert.equal((await get(d, "/api/v1/setup/github/callback?code=abc12345&state=malo")).status, 400);
  assert.equal((await get(d, "/api/v1/setup/github/callback?code=<x>&state=" + STATE)).status, 400);
  const r = await get(d, "/api/v1/setup/github/callback?code=abc12345XYZ&state=" + STATE);
  assert.equal(r.status, 200);
  assert.match(await r.text(), /dueno\/crm-ejemplo/);
  assert.equal((await get(d, "/api/v1/ctl/setup/github")).status, 401);
  const a = await (await get(d, "/api/v1/ctl/setup/github", { authorization: "Bearer " + CTL })).json();
  assert.equal(a.code, "abc12345XYZ");
  const b = await (await get(d, "/api/v1/ctl/setup/github", { authorization: "Bearer " + CTL })).json();
  assert.equal(b, null);
});
