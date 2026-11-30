/**
 * Gato Cero — Durable Object de una estación (`NodeWatchdogDO`).
 * Multi-realm: su nombre es "<realm>:<estación>" y habla solo con el registro central de su realm.
 * Las reglas viven en `NodeDurableObjectCore` (`logic.mjs`).
 */

import { DurableObject } from "cloudflare:workers";
import { NodeDurableObjectCore } from "./logic.mjs";
import { defaultRealm, hubName } from "./realms.mjs";

const STATE_KEY = "node_do_state_v1";

export class NodeWatchdogDO extends DurableObject<any> {
  private core: any = null;

  private async load(nodeId?: string, realm?: string): Promise<any> {
    if (!this.core) {
      const id = nodeId || (await this.ctx.storage.get<string>("node_id")) || "estacion-desconocida";
      if (nodeId) await this.ctx.storage.put("node_id", nodeId);
      const savedRealm = await this.ctx.storage.get<string>("realm");
      const r = realm || savedRealm || defaultRealm(this.env);
      if (realm && realm !== savedRealm) await this.ctx.storage.put("realm", realm);
      const hub = () => this.env.SUPPORT_HUB.get(this.env.SUPPORT_HUB.idFromName(hubName(this.env, r)));
      this.core ??= new NodeDurableObjectCore(id, {
        env: this.env,
        hub: {
          report: (input: unknown) => hub().report(input, r),
          feedback: (input: unknown) => hub().feedback(input, r),
          verification: (input: unknown) => hub().verification(input, r),
          recovered: (input: unknown) => hub().recovered(input, r),
          listIssues: (filter: unknown) => hub().listIssues(filter, r),
        } as any,
        scheduleAlarm: (deadlineMs: number) => this.ctx.storage.setAlarm(deadlineMs),
        loadState: async () => (await this.ctx.storage.get<object>(STATE_KEY)) ?? null,
        saveState: (snapshot: object) => this.ctx.storage.put(STATE_KEY, snapshot),
      });
    }
    await this.core.hydrate();
    return this.core;
  }

  async telemetry(nodeId: string, ev: any, meta: any, realm?: string) {
    const core = await this.load(nodeId, realm);
    await core.setMeta(meta);
    return core.handleTelemetry(ev);
  }

  async whatsapp(nodeId: string, payload: any, meta: any, realm?: string) {
    const core = await this.load(nodeId, realm);
    await core.setMeta(meta);
    return core.handleWhatsappWebhook(payload);
  }

  async pullCommands(nodeId: string, realm?: string) {
    return (await this.load(nodeId, realm)).pullCommands();
  }

  async commandResult(nodeId: string, payload: any, realm?: string) {
    return (await this.load(nodeId, realm)).handleCommandResult(payload);
  }

  async feedback(nodeId: string, payload: any, realm?: string) {
    return (await this.load(nodeId, realm)).handleFeedback(payload);
  }

  async status(nodeId: string, realm?: string) {
    return (await this.load(nodeId, realm)).getStatus();
  }

  async ctlCommand(nodeId: string, payload: any, realm?: string) {
    return (await this.load(nodeId, realm)).handleCtlCommand(payload);
  }

  /** Lo llama el registro central de su realm. */
  async enqueue(nodeId: string, command: any, realm?: string) {
    return (await this.load(nodeId, realm)).enqueueCommand(command);
  }

  async alarm() {
    await (await this.load()).handleAlarm();
  }
}
