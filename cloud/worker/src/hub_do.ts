/**
 * Gato Cero — Durable Object del registro central de un realm (`SupportHubDO`).
 * Modo único: una sola instancia ("hub"). Multi-realm: una por realm ("realm:<id>"), con el repo y la App de ese realm.
 * Las reglas viven en `SupportHubCore` (`hub.mjs`).
 */

import { DurableObject } from "cloudflare:workers";
import { GitHubClient } from "./github.mjs";
import { SupportHubCore } from "./hub.mjs";
import { defaultRealm, nodeName, realmEnv } from "./realms.mjs";
import { loadPartitionedHubState, savePartitionedHubState } from "./storage.mjs";

export class SupportHubDO extends DurableObject<any> {
  private core: any = null;

  /** El realm llega en cada llamada; se guarda para la alarma, que llega sin datos. */
  private async coreFor(realm?: string) {
    if (this.core) return this.core;
    const saved = await this.ctx.storage.get<string>("realm");
    const r = realm || saved || defaultRealm(this.env);
    if (realm && realm !== saved) await this.ctx.storage.put("realm", realm);
    const env = realmEnv(this.env, r);
    this.core = new SupportHubCore({
      env,
      github: new GitHubClient(env),
      sendToNode: (nodeId: string, command: unknown) =>
        this.env.NODE_WATCHDOG.get(this.env.NODE_WATCHDOG.idFromName(nodeName(this.env, r, nodeId))).enqueue(nodeId, command, r),
      loadState: () => loadPartitionedHubState(this.ctx.storage),
      saveState: (state: object) => savePartitionedHubState(this.ctx.storage, state),
      scheduleAlarm: (deadlineMs: number) => this.ctx.storage.setAlarm(deadlineMs),
      log: (message: string) => console.log(`[gato-hub ${r}] ${message}`),
    });
    return this.core;
  }

  async report(input: any, realm?: string) {
    return (await this.coreFor(realm)).report(input);
  }

  async feedback(input: any, realm?: string) {
    return (await this.coreFor(realm)).feedback(input);
  }

  async verification(input: any, realm?: string) {
    return (await this.coreFor(realm)).verification(input);
  }

  async recovered(input: any, realm?: string) {
    return (await this.coreFor(realm)).recovered(input);
  }

  async webhook(input: any, realm?: string) {
    return (await this.coreFor(realm)).webhook(input);
  }

  async listIssues(filter: any, realm?: string) {
    return (await this.coreFor(realm)).listIssues(filter);
  }

  async health(realm?: string) {
    return (await this.coreFor(realm)).health();
  }

  /** 28/11: código de un solo uso del alta de la GitHub App (setup_github.mjs). Se entrega una vez y se borra. */
  async setupPut(v: unknown, realm?: string) {
    await this.coreFor(realm);
    await this.ctx.storage.put("setup_github", v);
    return true;
  }

  async setupTake(realm?: string) {
    await this.coreFor(realm);
    const v = await this.ctx.storage.get("setup_github");
    if (v !== undefined) await this.ctx.storage.delete("setup_github");
    return v ?? null;
  }

  async sync(realm?: string) {
    return (await this.coreFor(realm)).sync();
  }

  async alarm() {
    return (await this.coreFor()).tick();
  }
}
