/**
 * Gato Cero — lógica de una estación (ESM, sin dependencias).
 *
 * La usan igual el Durable Object (`node_do.ts`) y el servidor local (`local-server.mjs`).
 * Todo lo que toca GitHub pasa por el registro central (`hub.mjs`).
 */

import { fingerprintOf } from "./hub.mjs";

export const DEFAULT_NODE_ID = "estacion-demo-1";
export const DEFAULT_DEADMAN_MS = 12 * 60 * 1000; // 12 minutes
export const DEFAULT_WHATSAPP_STALE_MS = 90 * 1000; // 90 seconds
export const DEFAULT_WHATSAPP_ALERT_MS = 5 * 60 * 1000; // 5 minutes (300_000 ms)
export const MAX_SEEN_EVENT_IDS = 2000;
export const MAX_COMMAND_RESULTS = 200;
export const MAX_PENDING_COMMANDS = 100;
export const MAX_DISPATCHED_COMMANDS = 500;
export const DEFAULT_COMMAND_WAIT_MS = 5000;
export const MAX_COMMAND_WAIT_MS = 30000;

/** C6: Closed allowlist of Control Plane commands. Arbitrary shell/file commands are rejected. */
export const ALLOWED_CONTROL_COMMANDS = new Set([
  "collect_diag",
  "verify_deploy",
  "sync_policy",
  "push_notice",
  "stage_update",
]);

let idCounter = 0;

export function generateId(prefix = "cmd") {
  idCounter = (idCounter + 1) % 1_000_000;
  const ts = Date.now().toString(36);
  const seq = idCounter.toString(36).padStart(4, "0");
  const rand = Math.floor(Math.random() * 0xffff)
    .toString(36)
    .padStart(4, "0");
  return `${prefix}-${ts}-${seq}-${rand}`;
}

function positive(value) {
  const n = Number(value);
  return value !== undefined && value !== "" && Number.isFinite(n) && n > 0 ? n : null;
}

export function resolveDeadmanMs(env = {}) {
  const ms = positive(env.DEADMAN_MS);
  if (ms) return Math.floor(ms);
  const min = positive(env.DEADMAN_SILENCE_MIN);
  return min ? Math.floor(min * 60_000) : DEFAULT_DEADMAN_MS;
}

export function resolveWhatsappStaleMs(env = {}) {
  return Math.floor(positive(env.WHATSAPP_STALE_MS) || DEFAULT_WHATSAPP_STALE_MS);
}

export function resolveWhatsappAlertMs(env = {}) {
  return Math.floor(positive(env.WHATSAPP_ALERT_MS) || DEFAULT_WHATSAPP_ALERT_MS);
}

/** "10:00-22:30" (hora de Lima) -> minutos [desde, hasta]; null = siempre. */
export function parseHours(text) {
  const m = String(text || "").match(/^(\d{1,2}):(\d{2})-(\d{1,2}):(\d{2})$/);
  if (!m) return null;
  const from = Number(m[1]) * 60 + Number(m[2]);
  const to = Number(m[3]) * 60 + Number(m[4]);
  return from === to ? null : [from, to];
}

const WEEKDAYS = { dom: 0, lun: 1, mar: 2, mie: 3, "mié": 3, jue: 4, vie: 5, sab: 6, "sáb": 6 };

function parseDays(text) {
  const days = new Set();
  for (const part of String(text).toLowerCase().split(",")) {
    const p = part.trim();
    if (p === "todos") [0, 1, 2, 3, 4, 5, 6].forEach((d) => days.add(d));
    else if (p.includes("-")) {
      const [a, b] = p.split("-").map((s) => WEEKDAYS[s.trim()]);
      if (a === undefined || b === undefined) return null;
      for (let d = a; ; d = (d + 1) % 7) {
        days.add(d);
        if (d === b) break;
      }
    } else if (WEEKDAYS[p] !== undefined) days.add(WEEKDAYS[p]);
    else return null;
  }
  return days.size ? days : null;
}

/**
 * Horario semanal (hora de Lima) -> 7 tramos, de domingo (0) a sábado (6); null = siempre abierto.
 * Acepta "10:00-22:30" (todos los días, como antes) o "lun-sab 10:00-22:00; dom 09:00-18:00".
 * Un día que no aparece queda cerrado todo el día.
 */
export function parseSchedule(text) {
  const raw = String(text || "").trim();
  if (!raw) return null;
  if (!raw.includes(" ")) {
    const range = parseHours(raw);
    return range ? Array(7).fill(range) : null;
  }
  const week = Array(7).fill(null);
  for (const segment of raw.split(";")) {
    const m = segment.trim().match(/^(\S+)\s+(\d{1,2}:\d{2}-\d{1,2}:\d{2})$/);
    if (!m) return null;
    const days = parseDays(m[1]);
    const range = parseHours(m[2]);
    if (!days || !range) return null;
    for (const d of days) week[d] = range;
  }
  return week.some(Boolean) ? week : null;
}

/** Milisegundos que faltan para que abra el horario (0 si ya está dentro). */
export function msUntilOpen(hours, nowMs) {
  const week = parseSchedule(hours);
  if (!week) return 0;
  const dayMs = 86_400_000;
  const local = nowMs - 5 * 3600_000; // Lima: UTC-5, sin horario de verano
  const dayStart = Math.floor(local / dayMs) * dayMs;
  const minute = (local - dayStart) / 60_000;
  const dow = new Date(dayStart).getUTCDay();
  const today = week[dow];
  const yesterday = week[(dow + 6) % 7];
  if (today && (today[0] < today[1] ? minute >= today[0] && minute < today[1] : minute >= today[0])) return 0;
  if (yesterday && yesterday[0] > yesterday[1] && minute < yesterday[1]) return 0;
  for (let k = 0; k <= 7; k++) {
    const range = week[(dow + k) % 7];
    if (!range) continue;
    const openMs = dayStart + k * dayMs + range[0] * 60_000;
    if (openMs > local) return openMs - local;
  }
  return dayMs;
}

/**
 * Validates that a ControlCommand strictly conforms to C6 closed allowlist.
 */
export function validateControlCommand(command) {
  if (!command || typeof command !== "object") {
    return { valid: false, error: "command must be a JSON object" };
  }
  const cmd = command.cmd;
  if (typeof cmd !== "string" || !ALLOWED_CONTROL_COMMANDS.has(cmd)) {
    return {
      valid: false,
      error: `C6_FORBIDDEN_COMMAND: '${String(cmd)}' is not in the closed ControlCommand allowlist`,
    };
  }
  if (cmd === "verify_deploy") {
    const p = command.payload;
    if (!p || typeof p.issue_id !== "number" || typeof p.summary_es !== "string") {
      return {
        valid: false,
        error: "verify_deploy requires payload { issue_id: number, summary_es: string }",
      };
    }
  } else if (cmd === "push_notice") {
    const p = command.payload;
    if (!p || typeof p.title !== "string" || typeof p.body_es !== "string") {
      return {
        valid: false,
        error: "push_notice requires payload { notice_id, title, body_es, kind }",
      };
    }
  } else if (cmd === "stage_update") {
    const p = command.payload;
    if (
      !p ||
      typeof p.version !== "string" ||
      typeof p.url !== "string" ||
      typeof p.sha256 !== "string" ||
      typeof p.signature_ed25519 !== "string"
    ) {
      return {
        valid: false,
        error: "stage_update requires payload { version, url, sha256, signature_ed25519 }",
      };
    }
  }
  return { valid: true };
}

const PERSISTED = [
  "meta",
  "lastTelemetry",
  "lastReceivedAt",
  "deadmanDeadlineMs",
  "deadmanTriggeredAt",
  "deadmanSilent",
  "eventsReceived",
  "deduplicatedCount",
  "lastIssueId",
  "whatsappState",
  "whatsappAlertDeadlineMs",
  "whatsappAlertTriggeredAt",
  "whatsappIssueId",
  "whatsappCloud",
  "pendingCommands",
];

/**
 * Pure Durable Object core for a single Gato Cero station (`node_id`).
 * Can run inside Cloudflare DurableObject or in-memory in `local-server.mjs`.
 */
export class NodeDurableObjectCore {
  /**
   * @param {string} nodeId
   * @param {object} deps
   * @param {object} deps.env
   * @param {import("./hub.mjs").SupportHubCore} deps.hub  report / feedback / verification / recovered / listIssues
   * @param {(deadlineMs: number) => Promise<void> | void} deps.scheduleAlarm
   * @param {() => number} [deps.now]
   * @param {() => Promise<object|null>} [deps.loadState]
   * @param {(snapshot: object) => Promise<void>} [deps.saveState]
   */
  constructor(nodeId, deps) {
    this.nodeId = nodeId;
    this.env = deps.env || {};
    this.hub = deps.hub;
    this.scheduleAlarm = deps.scheduleAlarm || (() => {});
    this.now = deps.now || (() => Date.now());
    this.loadState = deps.loadState || null;
    this.saveState = deps.saveState || null;
    this._hydration = null;

    // Persistent bounded state
    this.meta = { client: "default", hours: null };
    this.seenEventOrder = []; // FIFO array of ULIDs capped at MAX_SEEN_EVENT_IDS
    this.seenEventSet = new Set();
    this.eventIssueMap = new Map(); // event_id -> issue_id (bounded with seenEventOrder)
    this.lastTelemetry = null;
    this.lastReceivedAt = null;
    this.deadmanDeadlineMs = null;
    this.deadmanTriggeredAt = null;
    this.deadmanSilent = false;
    this.eventsReceived = 0;
    this.deduplicatedCount = 0;
    this.lastIssueId = null;

    // Centralized WhatsApp bridge state (cloud-only exception)
    this.whatsappState = null;
    this.whatsappAlertDeadlineMs = null;
    this.whatsappAlertTriggeredAt = null;
    this.whatsappIssueId = null;
    this.whatsappCloud = this.getWhatsappCloudSnapshot();

    this.pendingCommands = []; // [{ command_id, command, enqueued_at }]
    this.dispatchedCommands = new Map(); // command_id -> { command_id, command, enqueued_at, dispatched_at }
    this.commandResults = new Map(); // command_id -> result

    // Transient waiters for long-polling `POST /api/v1/ctl/nodes/:node_id/command`
    this.commandWaiters = new Map(); // command_id -> Array<(result) => void>
  }

  hydrate() {
    if (!this._hydration) {
      this._hydration = (async () => {
        const saved = this.loadState ? await this.loadState() : null;
        if (!saved) return;
        for (const key of PERSISTED) {
          if (saved[key] !== undefined) this[key] = saved[key];
        }
        this.seenEventOrder = saved.seenEventOrder || [];
        this.seenEventSet = new Set(this.seenEventOrder);
        this.eventIssueMap = new Map(Object.entries(saved.eventIssueMap || {}));
        this.dispatchedCommands = new Map(Object.entries(saved.dispatchedCommands || {}));
        this.commandResults = new Map(Object.entries(saved.commandResults || {}));
      })();
    }
    return this._hydration;
  }

  async persist() {
    if (!this.saveState) return;
    const snapshot = Object.fromEntries(PERSISTED.map((key) => [key, this[key]]));
    await this.saveState({
      ...snapshot,
      seenEventOrder: this.seenEventOrder,
      eventIssueMap: Object.fromEntries(this.eventIssueMap),
      dispatchedCommands: Object.fromEntries(this.dispatchedCommands),
      commandResults: Object.fromEntries(this.commandResults),
    });
  }

  /** Ficha de la estación (cliente y horario), tomada de su clave. */
  async setMeta(meta) {
    await this.hydrate();
    if (!meta) return;
    this.meta = {
      client: meta.client || this.meta.client,
      hours: meta.hours ?? this.meta.hours,
      ...(meta.realm || this.meta.realm ? { realm: meta.realm || this.meta.realm } : {}),
    };
  }

  _nextAlarmDeadlineMs() {
    const candidates = [];
    if (!this.deadmanSilent && this.deadmanDeadlineMs !== null) {
      candidates.push(this.deadmanDeadlineMs);
    }
    if (
      this.whatsappState &&
      !this.whatsappAlertTriggeredAt &&
      this.whatsappAlertDeadlineMs !== null
    ) {
      candidates.push(this.whatsappAlertDeadlineMs);
    }
    if (candidates.length === 0) return null;
    return Math.min(...candidates);
  }

  async _syncAlarm() {
    const nextMs = this._nextAlarmDeadlineMs();
    if (nextMs !== null) {
      await this.scheduleAlarm(nextMs);
    }
  }

  getWhatsappCloudSnapshot(nowMs = this.now?.() ?? Date.now()) {
    if (!this.whatsappState) {
      const empty = {
        ok: false,
        connected: null,
        instance: "",
        last_heartbeat_at: "",
        pending_queue: 0,
        stale: false,
      };
      this.whatsappCloud = empty;
      return empty;
    }

    const staleMs = resolveWhatsappStaleMs(this.env);
    const alertMs = resolveWhatsappAlertMs(this.env);
    const ageMs = Math.max(0, nowMs - Number(this.whatsappState.lastHeartbeatMs || 0));
    const stale =
      ageMs > staleMs || ageMs > alertMs || Boolean(this.whatsappAlertTriggeredAt);
    const ok = Boolean(this.whatsappState.rawOk) && !stale;

    const snapshot = {
      ok,
      connected:
        this.whatsappState.connected === null || this.whatsappState.connected === undefined
          ? null
          : Boolean(this.whatsappState.connected),
      instance: String(this.whatsappState.instance || "whatsapp-central"),
      last_heartbeat_at: String(this.whatsappState.lastHeartbeatAt || ""),
      pending_queue: Number(this.whatsappState.pendingQueue || 0),
      stale,
    };
    this.whatsappCloud = snapshot;
    return snapshot;
  }

  _report(fields) {
    return this.hub.report({ kind: "incident", nodeId: this.nodeId, client: this.meta.client, ...fields });
  }

  _fingerprint(app, code) {
    return fingerprintOf({ app, code, nodeId: this.nodeId });
  }

  async _reportWhatsappBridgeDown({ nowMs, reason }) {
    const state = this.whatsappState || {};
    const reasonEs = reason === "silence" ? "El puente de WhatsApp dejó de avisar" : "El puente de WhatsApp reportó caída";
    const { issue_id: issueId } = await this._report({
      app: "whatsapp",
      code: "WHATSAPP_BRIDGE_DOWN",
      atMs: nowMs,
      note: `${reasonEs}. Instancia ${state.instance || "whatsapp-central"}, mensajes en cola: ${Number(state.pendingQueue || 0)}.`,
    });
    if (issueId) {
      this.whatsappIssueId = issueId;
      this.lastIssueId = issueId;
    }
    return issueId;
  }

  async _maybeTriggerWhatsappSilenceAlert(nowMs, { skipPersist = false } = {}) {
    if (!this.whatsappState || this.whatsappAlertTriggeredAt) {
      return null;
    }
    const alertMs = resolveWhatsappAlertMs(this.env);
    const ageMs = nowMs - Number(this.whatsappState.lastHeartbeatMs || 0);
    const deadlineReached =
      this.whatsappAlertDeadlineMs !== null && nowMs + 5 >= this.whatsappAlertDeadlineMs;
    if (ageMs < alertMs && !deadlineReached) {
      return null;
    }

    const issueId = await this._reportWhatsappBridgeDown({ nowMs, reason: "silence" });
    this.whatsappAlertTriggeredAt = new Date(nowMs).toISOString();
    this.whatsappAlertDeadlineMs = null;
    this.getWhatsappCloudSnapshot(nowMs);
    if (!skipPersist) {
      await this.persist();
    }
    return issueId;
  }

  /**
   * 5b. POST /api/v1/webhooks/whatsapp and alias POST /taller/evento
   */
  async handleWhatsappWebhook(payload = {}) {
    await this.hydrate();
    const nowMs = this.now();
    const receivedAt = new Date(nowMs).toISOString();

    const puente =
      payload?.puente && typeof payload.puente === "object"
        ? payload.puente
        : payload?.bridge && typeof payload.bridge === "object"
          ? payload.bridge
          : null;
    const cola =
      payload?.cola && typeof payload.cola === "object"
        ? payload.cola
        : payload?.queue && typeof payload.queue === "object"
          ? payload.queue
          : null;

    let rawOk;
    if (puente && typeof puente.ok === "boolean") {
      rawOk = puente.ok;
    } else if (typeof payload?.ok === "boolean") {
      rawOk = payload.ok;
    } else if (puente && puente.conectado === false) {
      rawOk = false;
    } else if (payload?.connected === false) {
      rawOk = false;
    } else {
      rawOk = true;
    }

    let connected = null;
    if (puente && puente.conectado !== undefined) {
      connected = puente.conectado === null ? null : Boolean(puente.conectado);
    } else if (payload?.connected !== undefined) {
      connected = payload.connected === null ? null : Boolean(payload.connected);
    }

    const instance = String(
      payload?.instancia ||
        payload?.instance ||
        this.whatsappState?.instance ||
        "whatsapp-central"
    ).slice(0, 64);

    let pendingQueue = 0;
    for (const value of [cola?.pendientes, payload?.pending_queue, cola?.pending]) {
      if (typeof value === "number" && Number.isFinite(value)) {
        pendingQueue = Math.max(0, Math.floor(value));
        break;
      }
    }

    const wasDown = Boolean(this.whatsappAlertTriggeredAt);
    this.whatsappState = {
      rawOk,
      connected,
      instance,
      lastHeartbeatMs: nowMs,
      lastHeartbeatAt: receivedAt,
      pendingQueue,
    };

    let issueId = null;
    if (rawOk) {
      this.whatsappAlertTriggeredAt = null;
      this.whatsappAlertDeadlineMs = nowMs + resolveWhatsappAlertMs(this.env);
      if (wasDown) {
        await this.hub.recovered({ fingerprint: this._fingerprint("whatsapp", "WHATSAPP_BRIDGE_DOWN"), nodeId: this.nodeId });
      }
    } else {
      this.whatsappAlertTriggeredAt = receivedAt;
      this.whatsappAlertDeadlineMs = null;
      // El registro central no repite escrituras para la misma estación mientras el issue siga abierto.
      issueId = (await this._reportWhatsappBridgeDown({ nowMs, reason: "bridge_down" })) ?? this.whatsappIssueId;
    }

    const whatsappCloud = this.getWhatsappCloudSnapshot(nowMs);
    await this._syncAlarm();
    await this.persist();

    return {
      ok: true,
      node_id: this.nodeId,
      received_at: receivedAt,
      issue_id: issueId,
      whatsapp_cloud: whatsappCloud,
    };
  }

  _recordSeenEvent(eventId, issueId) {
    if (!eventId) return;
    if (!this.seenEventSet.has(eventId)) {
      this.seenEventSet.add(eventId);
      this.seenEventOrder.push(eventId);
      while (this.seenEventOrder.length > MAX_SEEN_EVENT_IDS) {
        const evicted = this.seenEventOrder.shift();
        this.seenEventSet.delete(evicted);
        this.eventIssueMap.delete(evicted);
      }
    }
    if (issueId !== undefined && issueId !== null) {
      this.eventIssueMap.set(eventId, issueId);
    }
  }

  _trimMap(map, maxSize) {
    while (map.size > maxSize) {
      const oldestKey = map.keys().next().value;
      map.delete(oldestKey);
    }
  }

  /**
   * 1. POST /api/v1/telemetry
   */
  async handleTelemetry(ev) {
    await this.hydrate();
    const nowMs = this.now();
    const receivedAt = new Date(nowMs).toISOString();
    const eventId = typeof ev?.event_id === "string" ? ev.event_id : "";

    await this._maybeTriggerWhatsappSilenceAlert(nowMs, { skipPersist: true });

    // Deduplicate by event_id (ULID)
    if (eventId && this.seenEventSet.has(eventId)) {
      this.deduplicatedCount += 1;
      const whatsappCloud = this.getWhatsappCloudSnapshot(nowMs);
      await this.persist();
      return {
        ok: true,
        deduplicated: true,
        received_at: receivedAt,
        issue_id: this.eventIssueMap.get(eventId) ?? null,
        pending_commands: this.pendingCommands.length,
        whatsapp_cloud: whatsappCloud,
      };
    }

    // Record telemetry & reprogram dead-man's switch
    const wasSilent = this.deadmanSilent;
    this.lastTelemetry = { ...ev, node_id: this.nodeId, received_at: receivedAt };
    this.lastReceivedAt = receivedAt;
    this.eventsReceived += 1;
    this.deadmanSilent = false;
    this.deadmanTriggeredAt = null;
    this.deadmanDeadlineMs = nowMs + resolveDeadmanMs(this.env);
    await this._syncAlarm();
    if (wasSilent) {
      await this.hub.recovered({ fingerprint: this._fingerprint("station", "NODE_SILENT"), nodeId: this.nodeId });
    }

    // Issue creation/comment if HUNTING or USER_REPORT
    let issueId = null;
    const incident = ev?.incident || null;
    const userReport = incident?.code === "USER_REPORT";
    if (ev?.state === "HUNTING" || userReport) {
      const atMs = Date.parse(ev?.timestamp);
      const out = await this._report({
        kind: userReport ? "user" : "incident",
        app: incident?.app || "station",
        code: incident?.code || "HUNTING",
        version: incident?.extension_version,
        agentVersion: ev?.agent_version,
        eventId,
        // Un evento guardado sin internet conserva su hora; uno "del futuro" no vale.
        atMs: Number.isFinite(atMs) ? Math.min(atMs, nowMs) : nowMs,
        note: incident?.user_note,
        urlPath: incident?.url_path,
        shape: incident?.capture_shape,
      });
      issueId = out.issue_id;
      if (issueId) this.lastIssueId = issueId;
    }

    if (eventId) {
      this._recordSeenEvent(eventId, issueId);
    }

    const whatsappCloud = this.getWhatsappCloudSnapshot(nowMs);
    await this.persist();

    return {
      ok: true,
      deduplicated: false,
      received_at: receivedAt,
      issue_id: issueId,
      pending_commands: this.pendingCommands.length,
      diagnostic_request: null,
      whatsapp_cloud: whatsappCloud,
    };
  }

  /**
   * Dead-Man's Switch & centralized WhatsApp silence alarm callback.
   */
  async handleAlarm() {
    await this.hydrate();
    const nowMs = this.now();
    const nowIso = new Date(nowMs).toISOString();

    let nodeSilentIssueId = null;
    let silent = false;
    if (
      !this.deadmanSilent &&
      this.deadmanDeadlineMs !== null &&
      nowMs + 5 >= this.deadmanDeadlineMs
    ) {
      const closedFor = msUntilOpen(this.meta.hours, nowMs);
      if (closedFor > 0) {
        // Fuera del horario del local una PC apagada no es un fallo.
        this.deadmanDeadlineMs = nowMs + closedFor + resolveDeadmanMs(this.env);
      } else {
        const out = await this._report({
          app: "station",
          code: "NODE_SILENT",
          atMs: nowMs,
          note: `La estación dejó de avisar. Último aviso recibido: ${this.lastReceivedAt || "nunca"}.`,
        });
        silent = true;
        this.deadmanTriggeredAt = nowIso;
        this.deadmanSilent = true;
        nodeSilentIssueId = out.issue_id;
        if (out.issue_id) this.lastIssueId = out.issue_id;
      }
    }

    const wasWhatsappDown = Boolean(this.whatsappAlertTriggeredAt);
    const whatsappIssueId = await this._maybeTriggerWhatsappSilenceAlert(nowMs, {
      skipPersist: true,
    });
    const whatsapp = !wasWhatsappDown && Boolean(this.whatsappAlertTriggeredAt);

    // Re-arm if the other timer (station deadman or WhatsApp alert) is still pending
    await this._syncAlarm();
    this.getWhatsappCloudSnapshot(nowMs);
    await this.persist();

    if (!silent && !whatsapp) {
      return { triggered: false };
    }
    return {
      triggered: true,
      issue_id: nodeSilentIssueId ?? whatsappIssueId,
      node_silent_issue_id: nodeSilentIssueId,
      whatsapp_issue_id: whatsappIssueId,
      triggered_at: nowIso,
    };
  }

  /**
   * Enqueues a validated ControlCommand for this node.
   */
  async enqueueCommand(command) {
    await this.hydrate();
    const validation = validateControlCommand(command);
    if (!validation.valid) {
      return { ok: false, error: validation.error };
    }

    // Un aviso o una comprobación repetidos no se apilan mientras la PC esté apagada.
    const same = this.pendingCommands.find(
      (p) =>
        p.command.cmd === command.cmd &&
        ((command.cmd === "verify_deploy" && p.command.payload.issue_id === command.payload.issue_id) ||
          (command.cmd === "push_notice" && p.command.payload.notice_id === command.payload.notice_id))
    );
    if (same) {
      same.command = command;
      await this.persist();
      return { ok: true, command_id: same.command_id, entry: same };
    }

    const commandId = generateId("cmd");
    const entry = {
      command_id: commandId,
      command,
      enqueued_at: new Date(this.now()).toISOString(),
    };
    this.pendingCommands.push(entry);
    while (this.pendingCommands.length > MAX_PENDING_COMMANDS) {
      this.pendingCommands.shift();
    }
    await this.persist();
    return { ok: true, command_id: commandId, entry };
  }

  /**
   * 2. GET /api/v1/nodes/:node_id/commands
   */
  async pullCommands() {
    await this.hydrate();
    const nowMs = this.now();
    const dispatchedAt = new Date(nowMs).toISOString();
    const wasSilent = this.deadmanSilent;
    this.lastReceivedAt = dispatchedAt;
    this.deadmanSilent = false;
    this.deadmanTriggeredAt = null;
    this.deadmanDeadlineMs = nowMs + resolveDeadmanMs(this.env);
    await this._syncAlarm();
    if (wasSilent) {
      await this.hub.recovered({ fingerprint: this._fingerprint("station", "NODE_SILENT"), nodeId: this.nodeId });
    }

    const batch = this.pendingCommands.splice(0, this.pendingCommands.length);
    for (const item of batch) {
      this.dispatchedCommands.set(item.command_id, {
        ...item,
        dispatched_at: dispatchedAt,
      });
    }
    this._trimMap(this.dispatchedCommands, MAX_DISPATCHED_COMMANDS);
    await this.persist();
    return {
      commands: batch.map(({ command_id, command }) => ({ command_id, command })),
    };
  }

  /**
   * 3. POST /api/v1/nodes/:node_id/command-result
   */
  async handleCommandResult(payload) {
    await this.hydrate();
    const nowIso = new Date(this.now()).toISOString();
    const commandId = String(payload?.command_id || "");
    if (!commandId) {
      return { ok: false, error: "command_id is required" };
    }

    const original =
      this.dispatchedCommands.get(commandId) ||
      this.pendingCommands.find((c) => c.command_id === commandId) ||
      null;

    // Scene 6 rule: el aviso al cliente solo sale si la estación confirma verified === true.
    if (original?.command?.cmd === "verify_deploy" && !this.commandResults.has(commandId)) {
      await this.hub.verification({
        number: original.command.payload.issue_id,
        nodeId: this.nodeId,
        verified: payload.ok !== false && payload.verified === true,
      });
    }

    const storedResult = {
      command_id: commandId,
      ok: Boolean(payload.ok),
      diag: payload.diag ?? null,
      verified: payload.verified ?? null,
      message: payload.message ?? null,
      received_at: nowIso,
    };

    this.commandResults.set(commandId, storedResult);
    this._trimMap(this.commandResults, MAX_COMMAND_RESULTS);
    await this.persist();

    // Wake any waiting gatoctl invocations
    const waiters = this.commandWaiters.get(commandId);
    if (waiters && waiters.length > 0) {
      this.commandWaiters.delete(commandId);
      for (const resolve of waiters) {
        resolve(storedResult);
      }
    }

    return { ok: true, command_id: commandId };
  }

  /**
   * Wait for a command result up to `waitMs` milliseconds.
   */
  async waitForCommandResult(commandId, waitMs = DEFAULT_COMMAND_WAIT_MS) {
    await this.hydrate();
    if (this.commandResults.has(commandId)) {
      return this.commandResults.get(commandId);
    }
    const clampedWait = Math.max(0, Math.min(Number(waitMs) || 0, MAX_COMMAND_WAIT_MS));
    if (clampedWait <= 0) return null;

    return new Promise((resolve) => {
      let settled = false;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        const arr = this.commandWaiters.get(commandId);
        if (arr) {
          const idx = arr.indexOf(onResult);
          if (idx >= 0) arr.splice(idx, 1);
          if (arr.length === 0) this.commandWaiters.delete(commandId);
        }
        resolve(null);
      }, clampedWait);

      if (typeof timer.unref === "function") {
        timer.unref();
      }

      const onResult = (result) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        resolve(result);
      };

      const list = this.commandWaiters.get(commandId) || [];
      list.push(onResult);
      this.commandWaiters.set(commandId, list);
    });
  }

  /**
   * 4. POST /api/v1/nodes/:node_id/feedback
   */
  async handleFeedback(payload) {
    await this.hydrate();
    const issueId =
      payload?.issue_id !== undefined && payload?.issue_id !== null ? Number(payload.issue_id) : this.lastIssueId;

    const out = await this.hub.feedback({
      number: issueId,
      nodeId: this.nodeId,
      helpful: Boolean(payload?.helpful),
      comment: typeof payload?.comment === "string" ? payload.comment.trim() : "",
      snapshot: payload?.snapshot ?? null,
    });

    // El programa manda además el mismo evento como reporte: ya quedó anotado en este issue.
    if (out.action === "reopened") {
      this._recordSeenEvent(payload?.snapshot?.event_id, out.issue_id);
      this.lastIssueId = out.issue_id;
    }
    await this.persist();

    return { ok: true, notice_id: String(payload?.notice_id || ""), ...out };
  }

  /**
   * 6a. GET /api/v1/ctl/nodes/:node_id/status
   */
  async getStatus() {
    await this.hydrate();
    const nowMs = this.now();
    await this._maybeTriggerWhatsappSilenceAlert(nowMs);
    const whatsappCloud = this.getWhatsappCloudSnapshot(nowMs);
    const issues = await this.hub.listIssues({ nodeId: this.nodeId });
    const state = this.deadmanSilent
      ? "NODE_SILENT"
      : this.lastTelemetry?.state || "UNKNOWN";

    return {
      ok: true,
      node_id: this.nodeId,
      state,
      deadman_silent: this.deadmanSilent,
      deadman_triggered_at: this.deadmanTriggeredAt,
      deadman_deadline: this.deadmanDeadlineMs
        ? new Date(this.deadmanDeadlineMs).toISOString()
        : null,
      deadman_ms: resolveDeadmanMs(this.env),
      last_received_at: this.lastReceivedAt,
      last_telemetry: this.lastTelemetry,
      events_received: this.eventsReceived,
      deduplicated_count: this.deduplicatedCount,
      seen_event_ids_count: this.seenEventSet.size,
      pending_commands: this.pendingCommands.length,
      whatsapp_cloud: whatsappCloud,
      issues,
    };
  }

  /**
   * 6b. POST /api/v1/ctl/nodes/:node_id/command
   */
  async handleCtlCommand({ command, wait_ms = DEFAULT_COMMAND_WAIT_MS }) {
    const enq = await this.enqueueCommand(command);
    if (!enq.ok) {
      return { status: 400, body: { ok: false, error: enq.error } };
    }

    const result = await this.waitForCommandResult(enq.command_id, wait_ms);
    if (result) {
      return {
        status: 200,
        body: {
          ok: true,
          pending: false,
          command_id: enq.command_id,
          result,
        },
      };
    }

    return {
      status: 200,
      body: {
        ok: false,
        pending: true,
        command_id: enq.command_id,
      },
    };
  }
}
