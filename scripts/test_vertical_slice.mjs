#!/usr/bin/env node
/**
 * Prueba de integración E2E de la tajada vertical real en Windows 11:
 * Chrome MV3 (u32-LE stdio: gato-heartbeat-v1 + CaptureRot con PII)
 *   -> gato-nm-host.exe -> Win32 Named Pipe -> gato-core.exe
 *   -> Cloudflare Worker (local-server.mjs) -> GitHub Issue mock
 *   -> Cierre como completado (webhook firmado) -> VerifyDeploy (2 lecturas sanas) -> PushNotice ("traer el pescado").
 */
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { createLocalWorkerServer } from "../cloud/worker/local-server.mjs";
import { computeHmacSha256Hex } from "../cloud/worker/src/auth.mjs";
import { FakeGitHub } from "../cloud/worker/src/github_fake.mjs";

const HOOK_SECRET = "secreto-de-prueba";
const TOKEN = "demo-local-token";
const NODE_ID = "estacion-demo-vslice";
const EXT_ID = "abcdefghijklmnopabcdefghijklmnop";

function frameU32LE(obj) {
  const raw = Buffer.from(JSON.stringify(obj), "utf8");
  const hdr = Buffer.alloc(4);
  hdr.writeUInt32LE(raw.length, 0);
  return Buffer.concat([hdr, raw]);
}

function unframeAll(buf) {
  const out = [];
  let off = 0;
  while (off + 4 <= buf.length) {
    const len = buf.readUInt32LE(off);
    assert(off + 4 + len <= buf.length, "incomplete u32-LE response frame");
    const slice = buf.subarray(off + 4, off + 4 + len);
    out.push(JSON.parse(slice.toString("utf8")));
    off += 4 + len;
  }
  return out;
}

function sendNmFrames(nmExe, pipeName, payloads) {
  const input = Buffer.concat(payloads.map(frameU32LE));
  const res = spawnSync(
    nmExe,
    ["--pipe", pipeName, "--profile", "Default", `chrome-extension://${EXT_ID}/`],
    { input, timeout: 10000 }
  );
  if (res.status !== 0) {
    throw new Error(`gato-nm-host.exe falló (${res.status}): ${res.stderr?.toString()}`);
  }
  return unframeAll(res.stdout);
}

function queryCoreSnapshot(pipeName) {
  return new Promise((resolve, reject) => {
    const req = JSON.stringify({
      type: "cara",
      payload: { action: "get_snapshot" },
    }) + "\n";
    const sock = net.connect(pipeName, () => {
      sock.write(req);
    });
    let acc = "";
    sock.on("data", (chunk) => {
      acc += chunk.toString("utf8");
      const nl = acc.indexOf("\n");
      if (nl >= 0) {
        sock.end();
        resolve(JSON.parse(acc.slice(0, nl)));
      }
    });
    sock.on("error", reject);
  });
}

async function waitFor(predicate, timeoutMs = 6000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const val = await predicate();
    if (val) return val;
    await new Promise((r) => setTimeout(r, 120));
  }
  throw new Error("timeout esperando condición de tajada vertical");
}

const binDir = fs.mkdtempSync(path.join(os.tmpdir(), "gato-vslice-bin-"));
const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), "gato-vslice-data-"));
// Sin horas de silencio: por defecto (22:00-08:00) el motor calla y la prueba fallaría de noche.
fs.writeFileSync(path.join(dataDir, "prefs.json"), JSON.stringify({ quiet_hours: [] }));
const pipeName = `\\\\.\\pipe\\gato-cero-vslice-${process.pid}-${Date.now()}`;
const coreExe = path.join(binDir, "gato-core.exe");
const nmExe = path.join(binDir, "gato-nm-host.exe");

const envBuild = { ...process.env, CGO_ENABLED: "0", GOOS: "windows", GOARCH: "amd64" };
assert.equal(spawnSync("go", ["build", "-o", coreExe, "./cmd/gato-core"], { env: envBuild, stdio: "inherit" }).status, 0);
assert.equal(spawnSync("go", ["build", "-o", nmExe, "./cmd/gato-nm-host"], { env: envBuild, stdio: "inherit" }).status, 0);

const github = new FakeGitHub();
const worker = createLocalWorkerServer({
  quiet: true,
  github,
  env: {
    GATO_TOKEN: TOKEN,
    GATO_CTL_TOKEN: TOKEN,
    GITHUB_REPO: "demo/ensayo",
    GITHUB_WEBHOOK_SECRET: HOOK_SECRET,
    VERIFY_RETRY_MS: "700",
  },
});
const { baseUrl } = await worker.listen(0, "127.0.0.1");

const coreProc = spawn(
  coreExe,
  [
    "--pipe", pipeName,
    "--data-dir", dataDir,
    "--worker-url", baseUrl,
    "--node-id", NODE_ID,
    "--token", TOKEN,
    "--poll-ms", "150",
    "--ignore-peak-hours",
    "--no-watch-cara",
    "--local-apps", "pedidosya,rappi,indrive,alexa",
  ],
  { stdio: ["ignore", "pipe", "pipe"] }
);

try {
  // 1. Esperar Named Pipe de gato-core.exe listo.
  await waitFor(async () => {
    try {
      const snap = await queryCoreSnapshot(pipeName);
      return snap.type === "snapshot";
    } catch {
      return false;
    }
  });

  // 2. Enviar gato-heartbeat-v1 multi-conector (con indriver stub ignorado) vía gato-nm-host.exe.
  const hbOk = {
    schema: "gato-heartbeat-v1",
    ts: "2026-11-27T23:30:00Z",
    extension_id: EXT_ID,
    extension_version: "0.1.0",
    profile_hint: "Default",
    apps: [
      { app_id: "pedidosya", enabled: true, status: "ok", last_ok_ts: "2026-11-27T23:29:55Z", tab_open: true, needs_login: false, error_code: "", selector_version: "py-2026.11", detail: "" },
      { app_id: "rappi", enabled: true, status: "ok", last_ok_ts: "2026-11-27T23:29:55Z", tab_open: true, needs_login: false, error_code: "", selector_version: "rp-2026.11", detail: "" },
      { app_id: "indriver", enabled: false, status: "stub", last_ok_ts: "", tab_open: false, needs_login: false, error_code: "", selector_version: "", detail: "" },
      { app_id: "alexa", enabled: true, status: "ok", last_ok_ts: "2026-11-27T23:29:55Z", tab_open: true, needs_login: false, error_code: "", selector_version: "ax-2026.11", detail: "" },
    ],
  };
  const hbResps = sendNmFrames(nmExe, pipeName, [hbOk, hbOk]);
  assert.equal(hbResps.length, 2);
  assert.equal(hbResps[0].type, "ack");

  // 3. Inyectar 2 frames de CAPTURE_ROT con PII cruda (María + teléfono + email) por gato-nm-host.exe.
  const rotEvent = {
    event: "capture_rot",
    payload: {
      app_id: "pedidosya",
      url_path: "https://partner.pedidosya.com/v2/orders/987654?token=secreto&phone=999888777",
      capture_shape: { cliente: "María", telefono: "999888777", correo: "maria@ejemplo.pe" },
      extension_version: "0.1.0",
    },
  };
  const rotResps = sendNmFrames(nmExe, pipeName, [rotEvent, rotEvent]);
  assert.equal(rotResps[1].type, "ack");

  // 4. Esperar a que gato-core.exe envíe la telemetría sanitizada al Worker y se abra el issue.
  const issue = await waitFor(async () =>
    [...github.issues.values()].find((i) => i.body.includes("gato:fp=pedidosya/CAPTURE_ROT")) || null
  );
  const issueNum = issue.number;
  const issueJson = JSON.stringify([...github.issues.values()]);
  assert(!issueJson.includes("999888777"), "C4 violado: teléfono filtrado a GitHub");
  assert(!issueJson.includes("maria@ejemplo.pe"), "C4 violado: email filtrado a GitHub");
  assert(!issueJson.includes("secreto"), "C4 violado: query string filtrado a GitHub");
  assert(issue.labels.includes("crm") && issue.labels.includes("nuevo"));
  // 5. Recuperar lecturas sanas (2 lecturas consecutivas en todos los conectores activos, incluido indrive).
  const hbAllHealthy = {
    ...hbOk,
    apps: [
      ...hbOk.apps.slice(0, 2),
      { app_id: "indriver", enabled: true, status: "ok", last_ok_ts: "2026-11-27T23:31:00Z", tab_open: true, needs_login: false, error_code: "", selector_version: "id-2026.11", detail: "" },
      hbOk.apps[3],
    ],
  };
  sendNmFrames(nmExe, pipeName, [hbAllHealthy, hbAllHealthy]);

  // 6. Una persona cierra el issue como completado; llega el aviso firmado -> VerifyDeploy -> "pescado".
  github.humanClose(issueNum, "completed", "Para el cliente: Conector PedidosYa reparado.\n- Tus pedidos vuelven a entrar normal.");
  const raw = JSON.stringify({ action: "closed", issue: { number: issueNum }, repository: { full_name: "demo/ensayo" } });
  const whResp = await fetch(`${baseUrl}/api/v1/webhooks/github`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "x-github-event": "issues",
      "x-github-delivery": "vslice-1",
      "x-hub-signature-256": `sha256=${await computeHmacSha256Hex(HOOK_SECRET, raw)}`,
    },
    body: raw,
  });
  assert.equal(whResp.status, 202);
  // 7. Confirmar en gato-core.exe por Named Pipe que el estado visual pasó a FISH ("traer el pescado").
  const fishSnap = await waitFor(async () => {
    const s = await queryCoreSnapshot(pipeName);
    return s.payload?.visual_state === "FISH" ? s.payload : null;
  });
  assert.equal(fishSnap.active_notice.kind, "fish_delivered");
  assert.equal(fishSnap.portal_navigations_count, 0);
  console.log(
    `VERTICAL SLICE E2E: OK (Issue #${issueNum}, C4 sanitizado, VerifyDeploy=true, VisualState=${fishSnap.visual_state}, Notice=${fishSnap.active_notice.notice_id})`
  );
} finally {
  if (coreProc.exitCode === null) {
    await new Promise((resolve) => {
      coreProc.once("exit", resolve);
      coreProc.kill();
    });
  }
  await worker.close();
  fs.rmSync(binDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
  fs.rmSync(dataDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
