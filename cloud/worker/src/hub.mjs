/**
 * Gato Cero — registro central de problemas conocidos (una sola instancia para todas las estaciones).
 *
 * GitHub Issues es la verdad; aquí solo vive el índice "huella -> issue -> estaciones afectadas".
 * - Un problema compartido = un issue, aunque lo sufran muchas estaciones.
 * - Gato nunca cierra un issue. Cerrarlo es decisión de una persona.
 * - Al cliente solo le llega texto que un autor autorizado escribió tras "Para el cliente:".
 * - Todo lo que escribe en GitHub pasa por una cola persistente con reintentos y tope por hora.
 */

import { extractClientMessage, ZONES } from "./client_notice.mjs";
import { cleanId, cleanPath, cleanText, codeBlock, skeleton } from "./privacy.mjs";

export const MARKER_RE = /<!--\s*gato:fp=([A-Za-z0-9._/:*-]+?)\s*-->/;
const OPEN_LABELS = ["nuevo", "en-proceso", "en-despliegue"];
/**
 * Nombre y etiqueta del CRM. Multi-realm: de GATO_REALMS (realmEnv). Modo único: de las variables
 * GATO_REALM_NAME y GATO_REALM_LABEL. El código no nombra clientes.
 */
function clientInfo(env, client) {
  return { label: env.GATO_REALM_LABEL || "", name: env.GATO_REALM_NAME || env.GATO_REALM || client };
}
/** Fallos propios de una estación: no se agrupan con los de otras. */
const PER_STATION = new Set(["NODE_SILENT", "WHATSAPP_BRIDGE_DOWN", "AUTH_WALL", "TAB_ORPHANED", "NETWORK_FLAP"]);
const CRITICAL = new Set(["NODE_SILENT", "WHATSAPP_BRIDGE_DOWN"]);
const MAX_JOBS = 500;
const MAX_RECORDS = 1000;
const MAX_DELIVERIES = 500;

export function fingerprintOf({ app, code, version, nodeId }) {
  return PER_STATION.has(code) ? `${app}/${code}/${nodeId}` : `${app}/${code}/${version || "-"}`;
}

/** Hora de Lima (UTC-5, sin horario de verano). */
export function limaTime(ms) {
  const d = new Date(ms - 5 * 3600_000).toISOString();
  return `${d.slice(8, 10)}/${d.slice(5, 7)}/${d.slice(0, 4)} ${d.slice(11, 16)} (Lima)`;
}

function num(value, fallback) {
  const n = Number(value);
  return value !== undefined && value !== "" && Number.isFinite(n) && n >= 0 ? n : fallback;
}

function newNode(client) {
  return { client, status: "affected", attempts: 0, nextAttemptAt: null, verifiedAtMs: null, notified: false, reported: false };
}

function resetNode(node) {
  Object.assign(node, newNode(node.client));
}

/** Al terminar un cierre, los avisos escritos o enviados hasta `untilMs` ya no valen para el siguiente. */
function retireMessages(rec, untilMs) {
  rec.cutoffMs = Math.max(rec.cutoffMs || 0, rec.closedAtMs || 0, rec.sentMs || 0, untilMs || 0);
}

class RateCapped extends Error {
  constructor(retryAt) {
    super("tope_de_issues_nuevos_por_hora");
    this.retryAt = retryAt;
  }
}

export class SupportHubCore {
  constructor({ env = {}, github, sendToNode, loadState, saveState, scheduleAlarm, now, log }) {
    this.env = env;
    this.github = github;
    this.sendToNode = sendToNode;
    this.loadState = loadState || null;
    this.saveState = saveState || null;
    this.scheduleAlarm = scheduleAlarm || (() => {});
    this.now = now || (() => Date.now());
    this.log = log || (() => {});
    this.state = { records: {}, jobs: [], created: [], deliveries: [], lastSyncAt: null, lastError: null, seq: 0 };
    this._hydration = null;
    this._chain = Promise.resolve();
    this._runningJobId = null;
  }

  get retryMs() {
    return num(this.env.VERIFY_RETRY_MS, 5 * 60_000);
  }

  get maxAttempts() {
    return num(this.env.VERIFY_MAX_ATTEMPTS, 3);
  }

  get authors() {
    return String(this.env.GATO_AUTHORS || "")
      .split(",")
      .map((a) => a.trim().toLowerCase())
      .filter(Boolean);
  }

  hydrate() {
    if (!this._hydration) {
      this._hydration = (async () => {
        const saved = this.loadState ? await this.loadState() : null;
        if (saved) Object.assign(this.state, saved);
      })();
    }
    return this._hydration;
  }

  async persist() {
    if (this.saveState) await this.saveState(this.state);
  }

  /** Una sola operación contra GitHub a la vez: así no nacen issues duplicados. */
  _exclusive(fn) {
    const run = this._chain.then(fn);
    this._chain = run.catch(() => {});
    return run;
  }

  _enqueue(job) {
    const pending = job.key && this.state.jobs.find((j) => j.key === job.key && j.id !== this._runningJobId);
    if (pending) {
      Object.assign(pending, job);
      return;
    }
    this.state.jobs.push({ attempts: 0, nextAt: this.now(), id: ++this.state.seq, ...job });
    if (this.state.jobs.length > MAX_JOBS) {
      this.state.jobs.shift();
      this.log("cola llena: se descartó el trabajo más antiguo");
    }
  }

  /** Intenta vaciar la cola sin hacer esperar al programa de la PC más que el presupuesto. */
  async _drainWithBudget() {
    await this.persist();
    let timer;
    const budget = new Promise((resolve) => {
      timer = setTimeout(resolve, num(this.env.GATO_REPORT_BUDGET_MS, 1200));
    });
    await Promise.race([this.drain(), budget]);
    clearTimeout(timer);
  }

  drain() {
    return this._exclusive(async () => {
      for (;;) {
        const job = this.state.jobs.find((j) => j.nextAt <= this.now());
        if (!job) break;
        this._runningJobId = job.id;
        try {
          await this._process(job);
          this.state.jobs = this.state.jobs.filter((j) => j.id !== job.id);
        } catch (err) {
          const capped = err instanceof RateCapped;
          if (!capped) job.attempts += 1;
          job.nextAt = capped ? err.retryAt : this.now() + Math.min(15_000 * 2 ** Math.min(job.attempts - 1, 10), 15 * 60_000);
          this.state.lastError = { at: new Date(this.now()).toISOString(), job: job.type, message: String(err.message || err) };
          this.log(`trabajo ${job.type} pendiente: ${err.message || err}`);
          // 404/410/422 no se arreglan solos: tras varios intentos se descarta para no atascar la cola.
          if (job.attempts >= 10 && [404, 410, 422].includes(err.status)) {
            this.state.jobs = this.state.jobs.filter((j) => j.id !== job.id);
          }
        } finally {
          this._runningJobId = null;
        }
        await this.persist();
      }
      await this._arm();
    });
  }

  async _arm() {
    const times = this.state.jobs.map((j) => j.nextAt);
    for (const rec of Object.values(this.state.records)) {
      for (const node of Object.values(rec.nodes)) {
        if (node.status === "verifying" && node.nextAttemptAt) times.push(node.nextAttemptAt);
      }
    }
    if (times.length) await this.scheduleAlarm(Math.max(this.now() + 20, Math.min(...times)));
  }

  _process(job) {
    if (!this.github.configured()) throw new Error("github_sin_configurar");
    const handlers = {
      report: () => this._processReport(job),
      closed: () => this._processClosed(job),
      reopened: () => this._processReopened(job),
      reopen: () => this._processReopen(job),
      notify: () => this._processNotify(job),
      feedback: () => this._processFeedback(job),
      recovered: () => this._processRecovered(job),
    };
    return handlers[job.type]?.();
  }

  /** Busca el issue de una huella: exacta, o la comodín "app/código/*" escrita a mano. */
  _resolve(fp) {
    const all = Object.values(this.state.records);
    const parts = fp.split("/");
    const wildcard = parts.length === 3 ? `${parts[0]}/${parts[1]}/*` : null;
    const pick = (wanted) =>
      all.filter((r) => r.fp === wanted).sort((a, b) => (a.state === b.state ? b.number - a.number : a.state === "open" ? -1 : 1))[0];
    let rec = pick(fp) || (wildcard ? pick(wildcard) : undefined);
    for (let i = 0; rec && rec.duplicateOf && i < 5; i++) rec = this.state.records[rec.duplicateOf] || rec;
    return rec || null;
  }

  // ---------------------------------------------------------------- reportes

  /** input: { kind: "incident"|"user", nodeId, client, app, code, version, eventId, atMs, note, urlPath, shape, agentVersion } */
  async report(input) {
    await this.hydrate();
    const r = {
      kind: input.kind === "user" ? "user" : "incident",
      nodeId: cleanId(input.nodeId, 64, "estacion-desconocida"),
      client: cleanId(input.client, 20, "default"),
      app: cleanId(input.app, 32, "station").toLowerCase(),
      code: cleanId(input.code, 40, "HUNTING").toUpperCase(),
      version: cleanId(input.version, 20),
      agentVersion: cleanId(input.agentVersion, 20),
      eventId: cleanId(input.eventId, 40),
      atMs: Number.isFinite(input.atMs) ? input.atMs : this.now(),
      note: input.note ? cleanText(input.note) : "",
      urlPath: input.urlPath ? cleanPath(input.urlPath) : "",
      shape: input.shape === undefined || input.shape === null ? null : skeleton(input.shape),
    };
    const fp = r.kind === "user" ? `report:${r.eventId || `${r.nodeId}-${r.atMs}`}` : fingerprintOf(r);
    this._enqueue({ type: "report", key: `report:${fp}:${r.nodeId}`, fp, report: r });
    await this._drainWithBudget();
    return { issue_id: this._resolve(fp)?.number ?? null };
  }

  async _processReport(job) {
    // Antes del primer issue, o tras un fallo, se relee GitHub para no duplicar un problema ya conocido.
    if (!this.state.lastSyncAt || job.attempts > 0) await this._sync();
    const r = job.report;
    const rec = this._resolve(job.fp);
    if (!rec) return this._create(job.fp, r);
    const node = rec.nodes[r.nodeId];
    const client = clientInfo(this.env, r.client);
    if (rec.state === "open") {
      if (node) return;
      if (client?.label) await this.github.addLabels(rec.number, [client.label]);
      await this.github.comment(rec.number, `Otra estación afectada: \`${r.nodeId}\` (${client?.name || r.client}), ${limaTime(r.atMs)}.`);
      rec.nodes[r.nodeId] = newNode(r.client);
      return;
    }
    if (rec.stateReason !== "completed") {
      // Descartado o duplicado: se anota quién lo sufre, sin hacer ruido.
      if (!node) rec.nodes[r.nodeId] = newNode(r.client);
      return;
    }
    if (node?.status === "verifying") return;
    if (r.atMs <= Math.max(rec.closedAtMs || 0, node?.verifiedAtMs || 0)) return;
    await this._reopen(rec, `Volvió a aparecer en \`${r.nodeId}\`, ${limaTime(r.atMs)}. Lo reabro.`);
    rec.nodes[r.nodeId] = newNode(r.client);
  }

  async _create(fp, r) {
    const hour = 3600_000;
    this.state.created = this.state.created.filter((t) => this.now() - t < hour);
    const cap = num(this.env.GATO_MAX_NEW_ISSUES_PER_HOUR, 20);
    if (this.state.created.length >= cap) throw new RateCapped((this.state.created[0] || this.now()) + hour);
    const issue = await this.github.createIssue(this._render(fp, r));
    this.state.created.push(this.now());
    this.state.records[issue.number] = {
      number: issue.number,
      fp,
      title: issue.title,
      labels: Array.isArray(issue.labels) ? [...issue.labels] : [],
      state: "open",
      stateReason: null,
      closedAtMs: null,
      duplicateOf: null,
      nodes: { [r.nodeId]: newNode(r.client) },
    };
  }

  /** Mismo orden que el formulario "Error" del repo (.github/ISSUE_TEMPLATE/error.yml). */
  _render(fp, r) {
    const client = clientInfo(this.env, r.client);
    const user = r.kind === "user";
    const critical = CRITICAL.has(r.code) || (user && /no entran pedidos/i.test(r.note));
    const labels = ["gato-cero", "nuevo", "error", client?.label, critical && "critico", r.app === "whatsapp" && "taller"].filter(Boolean);
    const title = user
      ? `[error] Reporte desde ${r.nodeId}: ${r.app}`
      : `[gato-cero] ${r.code} en ${r.app}${PER_STATION.has(r.code) ? ` (${r.nodeId})` : ""}`;
    const technical = [`código ${r.code}`, `app ${r.app}`, r.urlPath && `ruta ${r.urlPath}`].filter(Boolean).join("\n");
    const body = [
      `<!-- gato:fp=${fp} -->`,
      "Abierto por Gato Cero.",
      "",
      "### CRM",
      client?.name || r.client,
      "",
      "### Parte del CRM",
      ZONES[r.app] || "Otro",
      "",
      "### ¿Cuánto frena el trabajo?",
      critical ? "Para el local (no se puede atender)" : "Sin indicar",
      "",
      "### Qué pasó",
      r.note ? codeBlock(r.note) : `Detectado automáticamente: ${r.code} en ${r.app}.`,
      "",
      "### Fecha y hora (Lima)",
      limaTime(r.atMs),
      "",
      "### Estación",
      `\`${r.nodeId}\`${r.agentVersion ? ` · agente ${r.agentVersion}` : ""}${r.version ? ` · extensión ${r.version}` : ""}`,
      "",
      "### Detalle técnico",
      codeBlock(technical),
      ...(r.shape === null ? [] : [codeBlock(JSON.stringify(r.shape, null, 2).slice(0, 4000), "json")]),
      "",
      "---",
      "Al cerrarlo como completado, Gato lo comprueba en las estaciones afectadas.",
      "Para avisar al cliente, escribe un comentario que empiece con `Para el cliente:`.",
    ].join("\n");
    return { title, body, labels };
  }

  // ---------------------------------------------------------------- cambios hechos en GitHub

  _applyIssue(issue) {
    if (issue.is_pull_request) return;
    const marker = issue.body.match(MARKER_RE)?.[1];
    const fp = marker && !marker.startsWith("report:") && marker.split("/").length === 2 ? `${marker}/*` : marker;
    let rec = this.state.records[issue.number];
    const closedAtMs = issue.state === "closed" ? Date.parse(issue.closed_at) || this.now() : null;
    if (!rec) {
      // Problema conocido escrito a mano (o índice perdido): se aprende sin actuar.
      if (fp) {
        this.state.records[issue.number] = {
          number: issue.number,
          fp,
          title: issue.title,
          labels: Array.isArray(issue.labels) ? [...issue.labels] : [],
          state: issue.state,
          stateReason: issue.state === "closed" ? issue.state_reason || "completed" : null,
          closedAtMs,
          duplicateOf: null,
          // Si ya fue reabierto antes, sus avisos anteriores no se reutilizan.
          cutoffMs: issue.state_reason === "reopened" ? this.now() : 0,
          nodes: {},
        };
      }
      return;
    }
    rec.title = issue.title;
    if (Array.isArray(issue.labels)) rec.labels = [...issue.labels];
    if (fp) rec.fp = fp;
    const closedAgain = rec.state === "closed" && issue.state === "closed" && closedAtMs > (rec.closedAtMs || 0) + 1000;
    if ((rec.state === "open" && issue.state === "closed") || closedAgain) {
      // Reabierto y vuelto a cerrar sin que Gato lo viera: solo vale lo escrito junto al cierre nuevo.
      if (closedAgain) retireMessages(rec, closedAtMs - 60_000);
      rec.state = "closed";
      rec.stateReason = issue.state_reason || "completed";
      rec.closedAtMs = closedAtMs;
      rec.duplicateOf = null;
      Object.values(rec.nodes).forEach(resetNode);
      this._enqueue({ type: "closed", key: `closed:${rec.number}`, number: rec.number });
    } else if (rec.state === "closed" && issue.state === "open") {
      retireMessages(rec, this.now());
      rec.state = "open";
      rec.stateReason = null;
      rec.closedAtMs = null;
      rec.duplicateOf = null;
      Object.values(rec.nodes).forEach(resetNode);
      this._enqueue({ type: "reopened", key: `reopened:${rec.number}`, number: rec.number, labels: issue.labels });
    }
  }

  _clientMessage(comments, rec) {
    return extractClientMessage(comments, rec, this.authors);
  }

  async _removeLabelSmart(rec, label) {
    if (Array.isArray(rec.labels) && !rec.labels.includes(label)) return;
    await this.github.removeLabel(rec.number, label);
    if (Array.isArray(rec.labels)) rec.labels = rec.labels.filter((l) => l !== label);
  }

  async _addLabelsSmart(rec, labels) {
    const missing = Array.isArray(rec.labels) ? labels.filter((l) => !rec.labels.includes(l)) : labels;
    if (!missing.length) return;
    await this.github.addLabels(rec.number, missing);
    if (Array.isArray(rec.labels)) rec.labels = [...new Set([...rec.labels, ...missing])];
  }

  _verifyCommand(number, message) {
    return {
      cmd: "verify_deploy",
      payload: {
        issue_id: number,
        summary_es: message?.text || "Comprobando una mejora en tu estación.",
        guide_steps: message?.steps || [],
      },
    };
  }

  async _processClosed({ number }) {
    const rec = this.state.records[number];
    if (!rec || rec.state !== "closed") return;
    for (const label of OPEN_LABELS) await this._removeLabelSmart(rec, label);
    const comments = await this.github.listComments(number);
    if (rec.stateReason === "completed") {
      await this._removeLabelSmart(rec, "no-se-hace");
      await this._addLabelsSmart(rec, ["resuelto"]);
      const message = this._clientMessage(comments, rec);
      for (const [nodeId, node] of Object.entries(rec.nodes)) {
        if (node.status !== "affected") continue;
        await this.sendToNode(nodeId, this._verifyCommand(number, message));
        Object.assign(node, { status: "verifying", attempts: 1, nextAttemptAt: this.now() + this.retryMs });
      }
      return;
    }
    await this._removeLabelSmart(rec, "resuelto");
    await this._addLabelsSmart(rec, ["no-se-hace"]);
    if (rec.stateReason === "duplicate") {
      const target = comments.map((c) => c.body.match(/(?:duplicado de|duplicate of)\s*#(\d+)/i)?.[1]).filter(Boolean).pop();
      const canonical = this.state.records[Number(target)];
      if (canonical && canonical.number !== number) {
        rec.duplicateOf = canonical.number;
        for (const [nodeId, node] of Object.entries(rec.nodes)) {
          if (!canonical.nodes[nodeId]) canonical.nodes[nodeId] = newNode(node.client);
        }
      }
    }
    this._enqueue({ type: "notify", key: `notify:${number}`, number });
  }

  async _processReopened({ number, labels = [] }) {
    const rec = this.state.records[number];
    if (rec?.state !== "open") return;
    await this._removeLabelSmart(rec, "resuelto");
    await this._removeLabelSmart(rec, "no-se-hace");
    if (!labels.some((l) => OPEN_LABELS.includes(l))) await this._addLabelsSmart(rec, ["nuevo"]);
  }

  async _reopen(rec, why) {
    await this.github.setState(rec.number, "open");
    retireMessages(rec, this.now());
    Object.assign(rec, { state: "open", stateReason: null, closedAtMs: null, duplicateOf: null });
    Object.values(rec.nodes).forEach(resetNode);
    await this._removeLabelSmart(rec, "resuelto");
    await this._removeLabelSmart(rec, "no-se-hace");
    await this._addLabelsSmart(rec, ["nuevo"]);
    await this.github.comment(rec.number, why);
  }

  async _processReopen({ number, why }) {
    const rec = this.state.records[number];
    if (rec?.state === "closed") await this._reopen(rec, why);
  }

  async _processNotify({ number }) {
    const rec = this.state.records[number];
    if (!rec || rec.state !== "closed") return;
    const completed = rec.stateReason === "completed";
    const waiting = Object.entries(rec.nodes).filter(([, n]) => !n.notified && (!completed || n.status === "verified"));
    if (!waiting.length) return;
    const message = this._clientMessage(await this.github.listComments(number), rec);
    const names = (list) => list.map(([id]) => `\`${id}\``).join(", ");
    if (message) {
      for (const [nodeId, node] of waiting) {
        await this.sendToNode(nodeId, {
          cmd: "push_notice",
          payload: {
            notice_id: `gato-${number}-${rec.closedAtMs}`,
            issue_id: number,
            title: message.title || (completed ? "Mejora verificada en tu estación" : "Sobre tu reporte"),
            body_es: message.text,
            kind: message.kind || (completed ? "fish_delivered" : "info"),
            guide_steps: message.steps,
          },
        });
        node.notified = true;
      }
      rec.sentMs = Math.max(rec.sentMs || 0, message.atMs);
      await this.persist();
      await this.github.comment(number, `Aviso enviado a: ${names(waiting)}.`);
    } else if (completed) {
      const fresh = waiting.filter(([, n]) => !n.reported);
      if (!fresh.length) return;
      await this.github.comment(
        number,
        `Comprobado en: ${names(fresh)}. No avisé al cliente: para avisarle, escribe un comentario que empiece con \`Para el cliente:\`.`
      );
      fresh.forEach(([, n]) => (n.reported = true));
    }
  }

  async verification({ number, nodeId, verified }) {
    await this.hydrate();
    await this._exclusive(() => {
      const rec = this.state.records[number];
      const node = rec?.nodes[nodeId];
      if (!rec || rec.state !== "closed" || rec.stateReason !== "completed" || node?.status !== "verifying") return;
      if (verified) {
        Object.assign(node, { status: "verified", verifiedAtMs: this.now(), nextAttemptAt: null });
        this._enqueue({ type: "notify", key: `notify:${number}`, number });
      } else if (node.attempts >= this.maxAttempts) {
        Object.assign(node, { status: "failed", nextAttemptAt: null });
        const why = `La comprobación falló ${node.attempts} veces en \`${nodeId}\`. Lo reabro y no aviso al cliente.`;
        this._enqueue({ type: "reopen", key: `reopen:${number}`, number, why });
      } else {
        node.nextAttemptAt = this.now() + this.retryMs;
      }
    });
    await this._drainWithBudget();
    return { ok: true };
  }

  // ---------------------------------------------------------------- opinión y recuperación

  async feedback({ number, nodeId, helpful, comment, snapshot }) {
    await this.hydrate();
    const rec = this.state.records[Number(number)];
    // Una estación solo puede opinar sobre issues que la afectan.
    if (!rec || !rec.nodes[nodeId]) return { action: "ignored", issue_id: null, issue_state: null };
    const incident = snapshot?.incident;
    const detail = incident
      ? [`código ${cleanId(incident.code, 40)}`, `app ${cleanId(incident.app, 32)}`, incident.url_path && `ruta ${cleanPath(incident.url_path)}`]
          .filter(Boolean)
          .join("\n")
      : "";
    this._enqueue({
      type: "feedback",
      number: rec.number,
      nodeId,
      helpful: Boolean(helpful),
      comment: comment ? cleanText(comment) : "",
      detail,
    });
    await this._drainWithBudget();
    return { action: helpful ? "confirmed" : "reopened", issue_id: rec.number, issue_state: rec.state };
  }

  async _processFeedback({ number, nodeId, helpful, comment, detail }) {
    const rec = this.state.records[number];
    if (!rec) return;
    if (!helpful && rec.state === "closed") {
      await this._reopen(rec, `\`${nodeId}\` dice que el problema sigue. Lo reabro.`);
    }
    const lines = [helpful ? `\`${nodeId}\` confirmó que funciona.` : `\`${nodeId}\` respondió que **no** quedó resuelto.`];
    if (comment) lines.push(codeBlock(comment));
    if (!helpful && detail) lines.push(codeBlock(detail));
    await this.github.comment(number, lines.join("\n"));
  }

  async recovered({ fingerprint, nodeId }) {
    await this.hydrate();
    if (!this._resolve(fingerprint)) return;
    this._enqueue({ type: "recovered", key: `recovered:${fingerprint}`, fp: fingerprint, nodeId });
    await this._drainWithBudget();
  }

  async _processRecovered({ fp, nodeId }) {
    const rec = this._resolve(fp);
    if (!rec || rec.state !== "open" || !rec.nodes[nodeId]) return;
    await this.github.comment(rec.number, `\`${nodeId}\` volvió a responder, ${limaTime(this.now())}. El issue sigue abierto hasta que lo cierres.`);
  }

  // ---------------------------------------------------------------- webhook, repaso y alarma

  async webhook({ event, action, number, deliveryId }) {
    await this.hydrate();
    if (deliveryId && this.state.deliveries.includes(deliveryId)) return { ok: true, duplicate: true };
    await this._exclusive(async () => {
      if (event === "issues") {
        // Se relee el issue: los avisos pueden llegar desordenados.
        this._applyIssue(await this.github.getIssue(number));
      } else if (event === "issue_comment" && action === "created" && this.state.records[number]?.state === "closed") {
        this._enqueue({ type: "notify", key: `notify:${number}`, number });
      }
    });
    if (deliveryId) this.state.deliveries = [...this.state.deliveries, deliveryId].slice(-MAX_DELIVERIES);
    await this.persist();
    await this.drain();
    return { ok: true };
  }

  /** Repaso: GitHub no reenvía solo los avisos fallidos. */
  async _sync() {
    const started = this.now();
    const since = this.state.lastSyncAt
      ? new Date(this.state.lastSyncAt - 10 * 60_000).toISOString().replace(/\.\d{3}Z$/, "Z")
      : undefined;
    const issues = await this.github.listIssues({ since });
    for (const issue of issues) {
      this._applyIssue(issue);
      const rec = this.state.records[issue.number];
      if (rec?.state === "closed" && Object.values(rec.nodes).some((n) => !n.notified && n.status === "verified")) {
        this._enqueue({ type: "notify", key: `notify:${rec.number}`, number: rec.number });
      }
    }
    this.state.lastSyncAt = started;
    const closed = Object.values(this.state.records).filter((r) => r.state === "closed").sort((a, b) => a.closedAtMs - b.closedAtMs);
    const excess = Object.keys(this.state.records).length - MAX_RECORDS;
    closed.slice(0, Math.max(0, excess)).forEach((r) => delete this.state.records[r.number]);
    await this.persist();
    return issues.length;
  }

  async sync() {
    await this.hydrate();
    if (!this.github.configured()) return { ok: false, error: "github_sin_configurar" };
    const seen = await this._exclusive(() => this._sync());
    await this.drain();
    return { ok: true, seen };
  }

  async tick() {
    await this.hydrate();
    await this._exclusive(async () => {
      for (const rec of Object.values(this.state.records)) {
        if (rec.state !== "closed") continue;
        for (const [nodeId, node] of Object.entries(rec.nodes)) {
          if (node.status !== "verifying" || !node.nextAttemptAt || node.nextAttemptAt > this.now()) continue;
          if (node.attempts >= this.maxAttempts) {
            Object.assign(node, { status: "failed", nextAttemptAt: null });
            const why = `La comprobación expiró tras ${node.attempts} intentos en \`${nodeId}\`. Lo reabro y no aviso al cliente.`;
            this._enqueue({ type: "reopen", key: `reopen:${rec.number}`, number: rec.number, why });
          } else {
            await this.sendToNode(nodeId, this._verifyCommand(rec.number, null));
            node.attempts += 1;
            node.nextAttemptAt = this.now() + this.retryMs;
          }
        }
      }
      await this.persist();
      await this._arm();
    });
    await this.drain();
  }

  async listIssues({ nodeId, state } = {}) {
    await this.hydrate();
    return Object.values(this.state.records)
      .filter((r) => (!nodeId || r.nodes[nodeId]) && (!state || r.state === state))
      .sort((a, b) => b.number - a.number)
      .map((r) => ({
        id: r.number,
        number: r.number,
        fingerprint: r.fp,
        title: r.title,
        state: r.state,
        state_reason: r.stateReason,
        nodes: Object.fromEntries(Object.entries(r.nodes).map(([id, n]) => [id, { status: n.status, notified: n.notified }])),
      }));
  }

  async health() {
    await this.hydrate();
    return {
      ok: true,
      github: this.github.configured() ? this.github.mode() : "sin-configurar",
      pending_jobs: this.state.jobs.length,
      last_sync_at: this.state.lastSyncAt ? new Date(this.state.lastSyncAt).toISOString() : null,
      last_error: this.state.lastError,
    };
  }
}
