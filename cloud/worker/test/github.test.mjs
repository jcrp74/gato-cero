import test from "node:test";
import assert from "node:assert/strict";
import { generateKeyPairSync, createVerify } from "node:crypto";
import { GitHubClient, createAppJwt } from "../src/github.mjs";

const { privateKey, publicKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048,
  publicKeyEncoding: { type: "spki", format: "pem" },
  privateKeyEncoding: { type: "pkcs1", format: "pem" },
});

const reply = (data, status = 200) => ({ ok: status < 300, status, json: async () => data });
const decode = (part) => JSON.parse(Buffer.from(part, "base64url").toString("utf8"));

test("el JWT de la App se firma con la llave PKCS#1 que entrega GitHub", async () => {
  assert.match(privateKey, /BEGIN RSA PRIVATE KEY/);
  const now = Date.parse("2026-11-28T12:00:00Z");
  for (const pem of [privateKey, privateKey.replace(/\n/g, "\\n")]) {
    const [head, claims, sig] = (await createAppJwt("Iv23cliente", pem, now)).split(".");
    assert.deepEqual(decode(head), { alg: "RS256", typ: "JWT" });
    assert.deepEqual(decode(claims), { iat: now / 1000 - 60, exp: now / 1000 + 540, iss: "Iv23cliente" });
    assert.ok(createVerify("RSA-SHA256").update(`${head}.${claims}`).verify(publicKey, Buffer.from(sig, "base64url")));
  }
});

test("pide un token limitado a un repo y a issues, lo reutiliza y no envía etiquetas al cambiar estado", async () => {
  const calls = [];
  const fetchImpl = async (url, init) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body ? JSON.parse(init.body) : null });
    if (url.endsWith("/installation")) return reply({ id: 77 });
    if (url.endsWith("/access_tokens")) return reply({ token: "ghs_prueba", expires_at: new Date(Date.now() + 3600_000).toISOString() }, 201);
    if (init.method === "DELETE") return reply({}, 404);
    if (url.includes("/issues?")) {
      return reply([{ number: 1, state: "open", labels: [{ name: "gato-cero" }] }, { number: 2, state: "open", labels: [], pull_request: {} }]);
    }
    return reply({ number: 9, state: "open", labels: [] }, 201);
  };
  const gh = new GitHubClient({ GITHUB_REPO: "dueno/repo", GITHUB_APP_ID: "Iv23", GITHUB_APP_PRIVATE_KEY: privateKey }, { fetchImpl });
  assert.equal(gh.mode(), "app");
  await gh.createIssue({ title: "t", body: "b", labels: ["gato-cero"] });
  await gh.addLabels(9, ["resuelto"]);
  await gh.removeLabel(9, "nuevo");
  await gh.setState(9, "open");
  const listed = await gh.listIssues({});
  assert.deepEqual(listed.map((i) => i.number), [1]);

  assert.deepEqual(
    calls.map((c) => `${c.method} ${c.url.replace("https://api.github.com", "").split("?")[0]}`),
    [
      "GET /repos/dueno/repo/installation",
      "POST /app/installations/77/access_tokens",
      "POST /repos/dueno/repo/issues",
      "POST /repos/dueno/repo/issues/9/labels",
      "DELETE /repos/dueno/repo/issues/9/labels/nuevo",
      "PATCH /repos/dueno/repo/issues/9",
      "GET /repos/dueno/repo/issues",
    ]
  );
  assert.deepEqual(calls[1].body, { repositories: ["repo"], permissions: { issues: "write" } });
  assert.deepEqual(calls[5].body, { state: "open" });
  assert.equal(calls[2].headers.Authorization, "Bearer ghs_prueba");
  assert.equal(calls[2].headers["X-GitHub-Api-Version"], "2022-11-28");
});

test("sin repo o sin credenciales queda sin configurar y los errores no arrastran el cuerpo", async () => {
  assert.equal(new GitHubClient({}).configured(), false);
  assert.equal(new GitHubClient({ GITHUB_REPO: "a/b" }).configured(), false);
  const gh = new GitHubClient(
    { GITHUB_REPO: "a/b", GITHUB_TOKEN: "t" },
    { fetchImpl: async () => reply({ message: "detalle interno" }, 422) }
  );
  await assert.rejects(gh.getIssue(1), (err) => err.status === 422 && !err.message.includes("detalle interno"));
});
