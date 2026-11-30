/**
 * Gato Cero — alta de la GitHub App con un solo botón (flujo «registering a GitHub App from a manifest» de GitHub).
 * Pensado para darla de alta desde el celular: nadie baja ni copia el .pem.
 *
 * 1. GET /api/v1/setup/github?s=<GATO_SETUP_STATE>  → página con un botón que manda el manifiesto a GitHub
 *    (POST https://github.com/settings/apps/new?state=…, campo «manifest»).
 * 2. GitHub crea la App y vuelve a /api/v1/setup/github/callback?code=…&state=…  → aquí solo se guarda el código
 *    (vale una hora). Las credenciales NO pasan por el Worker.
 * 3. Plano de control: GET /api/v1/ctl/setup/github entrega el código una sola vez; soporte hace el canje
 *    (POST /app-manifests/{code}/conversions) y carga GITHUB_APP_ID, GITHUB_APP_PRIVATE_KEY y GITHUB_WEBHOOK_SECRET.
 * Sin GATO_SETUP_STATE todo esto responde 404.
 * 29/11 (realms): con GATO_REALMS el enlace lleva ?realm=<id>; cada realm crea su propia App, con su aviso en
 * /api/v1/webhooks/github/<id> y su regreso en /api/v1/setup/github/callback/<id>. Sus 3 credenciales se cargan
 * con el sufijo del realm (GITHUB_APP_ID__<ID>, GITHUB_APP_PRIVATE_KEY__<ID>, GITHUB_WEBHOOK_SECRET__<ID>).
 */

import { timingSafeEqualStr } from "./auth.mjs";
import { defaultRealm, multiRealm, realmEnv, realmExists, REALM_ID_RE } from "./realms.mjs";

const html = (body, status = 200) =>
  new Response(
    `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
      `<title>Gato Cero · GitHub</title><body style="font:18px/1.5 system-ui,sans-serif;max-width:560px;margin:32px auto;padding:0 16px">${body}</body>`,
    { status, headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store", "x-frame-options": "DENY" } },
  );

const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

export function manifestFor(origin, env = {}, realm = null) {
  const multi = multiRealm(env) && realm;
  const repo = String((multi ? realmEnv(env, realm) : env).GITHUB_REPO || "");
  const cliente = repo.split("/")[1] || "cliente";
  return {
    name: `Gato Cero ${cliente}`.slice(0, 34),
    url: origin,
    description: `Soporte de Gato Cero: abre y sigue issues en ${repo} y avisa al cliente cuando se despliega la solución.`,
    hook_attributes: { url: `${origin}/api/v1/webhooks/github${multi ? `/${realm}` : ""}`, active: true },
    redirect_url: `${origin}/api/v1/setup/github/callback${multi ? `/${realm}` : ""}`,
    public: false,
    default_permissions: { issues: "write", metadata: "read" },
    default_events: ["issues", "issue_comment"],
  };
}

function stateOk(env, given) {
  const s = String(env.GATO_SETUP_STATE || "");
  return s.length >= 16 && timingSafeEqualStr(String(given || ""), s);
}

/** Devuelve una Response si la ruta es del alta; null si no le toca. */
export async function setupGithub(request, url, deps) {
  const { env } = deps;
  const path = url.pathname;
  const cb = path.match(/^\/api\/v1\/setup\/github\/callback(?:\/([a-z][a-z0-9-]{0,31}))?$/);
  if (request.method !== "GET" || (path !== "/api/v1/setup/github" && !cb)) return null;
  const realm = (cb ? cb[1] : url.searchParams.get("realm")) || defaultRealm(env);
  if (!REALM_ID_RE.test(realm) || !realmExists(env, realm)) return html("<p>No disponible.</p>", 404);
  const hub = deps.hubOf ? deps.hubOf(realm) : deps.hub;
  const renv = multiRealm(env) ? realmEnv(env, realm) : env;
  if (!env.GATO_SETUP_STATE || !hub?.setupPut) return html("<p>No disponible.</p>", 404);

  if (path === "/api/v1/setup/github") {
    if (!stateOk(env, url.searchParams.get("s"))) return html("<p>Enlace vencido o equivocado.</p>", 403);
    const m = JSON.stringify(manifestFor(url.origin, env, realm));
    return html(
      `<h2>Conectar Gato Cero con GitHub</h2>` +
        `<p>Vas a crear la App «${esc(manifestFor(url.origin, env, realm).name)}» en tu cuenta de GitHub. Solo podrá leer y escribir issues, y solo en el repositorio donde la instales.</p>` +
        `<form method="post" action="https://github.com/settings/apps/new?state=${encodeURIComponent(env.GATO_SETUP_STATE)}">` +
        `<input type="hidden" name="manifest" value="${esc(m)}">` +
        `<button style="font-size:20px;padding:14px 22px;border-radius:10px;border:0;background:#1f6feb;color:#fff">Crear la App en GitHub</button></form>` +
        `<p style="color:#555">En GitHub toca el botón verde de crear. Al volver aquí te diremos el último paso.</p>`,
    );
  }

  const code = url.searchParams.get("code") || "";
  if (!stateOk(env, url.searchParams.get("state")) || !/^[A-Za-z0-9_-]{8,100}$/.test(code)) return html("<p>Respuesta de GitHub no válida.</p>", 400);
  await hub.setupPut({ code, t: Date.now() });
  return html(
    `<h2>✅ App creada</h2><p>Último paso: instálala solo en el repositorio <b>${esc(renv.GITHUB_REPO || "")}</b>.</p>` +
      `<p>En GitHub: tu foto → Settings → Developer settings → GitHub Apps → «Edit» junto a la App → «Install App» → «Install» → «Only select repositories» → elige el repositorio → «Install».</p>` +
      `<p style="color:#555">Soporte termina la conexión por su lado; no tienes que copiar nada.</p>`,
  );
}
