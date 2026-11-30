/**
 * Gato Cero — entrada del Cloudflare Worker. Las rutas viven en `router.mjs`; los realms, en `realms.mjs`.
 *
 * Secretos (wrangler secret put):
 *   GATO_NODES, GATO_CTL_TOKEN
 *   Modo único: GITHUB_APP_ID, GITHUB_APP_PRIVATE_KEY, GITHUB_WEBHOOK_SECRET (opcional GITHUB_APP_INSTALLATION_ID)
 *   Multi-realm: GATO_REALMS y, por realm, los mismos con sufijo (GITHUB_APP_ID__EJEMPLO, ...)
 *   Opcionales: WHATSAPP_WEBHOOK_SECRET, GITHUB_TOKEN (ensayo)
 */

import { GitHubClient } from "./github.mjs";
import { route } from "./router.mjs";
import { defaultRealm, hubName, multiRealm, nodeName, realmEnv, realmRegistry } from "./realms.mjs";
import { NodeWatchdogDO } from "./node_do.ts";
import { SupportHubDO } from "./hub_do.ts";

export { NodeWatchdogDO, SupportHubDO };

function hubApi(env: any, realm: string) {
  const stub = env.SUPPORT_HUB.get(env.SUPPORT_HUB.idFromName(hubName(env, realm)));
  return {
    webhook: (input: unknown) => stub.webhook(input, realm),
    listIssues: (filter: unknown) => stub.listIssues(filter, realm),
    health: () => stub.health(realm),
    sync: () => stub.sync(realm),
    setupPut: (v: unknown) => stub.setupPut(v, realm),
    setupTake: () => stub.setupTake(realm),
  };
}

function nodeApi(env: any, realm: string, id: string) {
  const stub = env.NODE_WATCHDOG.get(env.NODE_WATCHDOG.idFromName(nodeName(env, realm, id)));
  return {
    telemetry: (ev: unknown, meta: unknown) => stub.telemetry(id, ev, meta, realm),
    pullCommands: () => stub.pullCommands(id, realm),
    commandResult: (payload: unknown) => stub.commandResult(id, payload, realm),
    feedback: (payload: unknown) => stub.feedback(id, payload, realm),
    whatsapp: (payload: unknown, meta: unknown) => stub.whatsapp(id, payload, meta, realm),
    status: () => stub.status(id, realm),
    ctlCommand: (payload: unknown) => stub.ctlCommand(id, payload, realm),
  };
}

function realmIds(env: any): string[] {
  return multiRealm(env) ? Object.keys(realmRegistry(env)) : [defaultRealm(env)];
}

export default {
  async fetch(request: Request, env: any, ctx: any): Promise<Response> {
    const anyGithub = realmIds(env).some((r) => new GitHubClient(realmEnv(env, r)).configured());
    return route(request, {
      env,
      hub: hubApi(env, defaultRealm(env)),
      node: (id: string) => nodeApi(env, defaultRealm(env), id),
      hubFor: (realm: string) => hubApi(env, realm),
      nodeFor: (realm: string, id: string) => nodeApi(env, realm, id),
      waitUntil: (p: Promise<unknown>) => ctx.waitUntil(p),
      health: () => ({
        mode: "cloudflare",
        github: anyGithub ? "configurado" : "sin-configurar",
        ...(multiRealm(env) ? { realms: realmIds(env).length } : {}),
      }),
    });
  },

  /** Repaso periódico de cada realm: recupera lo que un aviso de GitHub no haya entregado. */
  async scheduled(_event: unknown, env: any, ctx: any): Promise<void> {
    for (const realm of realmIds(env)) ctx.waitUntil(hubApi(env, realm).sync());
  },
};
