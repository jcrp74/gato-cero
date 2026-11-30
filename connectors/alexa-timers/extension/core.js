/*
 * core.js — Lógica pura del lector de timers de Alexa.
 *
 * Sin dependencias de Chrome ni de red: recibe la lista cruda que devuelve
 * GET /api/notifications y la compara con la foto anterior para producir
 * eventos ("migajas"). Funciona como script clásico (importScripts en el
 * service worker, <script> en las pruebas) y como módulo CommonJS (Node),
 * para que el mismo código sirva si algún día el lector pasa a un servicio Node.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  root.AlexaTimersCore = api;
})(typeof self !== 'undefined' ? self : globalThis, function () {
  'use strict';

  const SCHEMA_VERSION = 1;
  // Margen para decidir si un timer que desapareció "sonó" o "lo cancelaron".
  const FINISH_TOLERANCE_MS = 10000;
  const ACTIVE = new Set(['ON', 'PAUSED']);

  const EVENT_TYPES = Object.freeze({
    CREATED: 'timer.created',
    PAUSED: 'timer.paused',
    RESUMED: 'timer.resumed',
    UPDATED: 'timer.updated',
    FINISHED: 'timer.finished',
    CANCELLED: 'timer.cancelled',
  });

  function num(v) {
    if (v === null || v === undefined || v === '') return null;
    const n = Number(v);
    return Number.isFinite(n) ? n : null;
  }

  function iso(ms) {
    return Number.isFinite(ms) ? new Date(ms).toISOString() : null;
  }

  /** Convierte una notificación cruda de Amazon en un timer normalizado (o null si no es timer). */
  function normalizeTimer(raw, nowMs) {
    if (!raw || String(raw.type || '').toLowerCase() !== 'timer') return null;
    const status = String(raw.status || '').toUpperCase();
    const remainingMs = num(raw.remainingTime);
    let triggerAt = num(raw.triggerTime);
    // En pausa Amazon manda triggerTime = 0 (no hay hora de término).
    if (triggerAt !== null && triggerAt <= 0) triggerAt = null;
    // Hora de término según el reloj de ESTA PC (inmune a desfases con el reloj de Amazon).
    const localEndAt = status === 'ON' && remainingMs !== null ? nowMs + remainingMs : null;
    // Si Amazon no manda triggerTime, lo estimamos con el tiempo restante.
    if (status === 'ON' && triggerAt === null) triggerAt = localEndAt;
    const id = raw.id
      ? String(raw.id)
      : [raw.deviceType, raw.deviceSerialNumber, raw.notificationIndex].filter(Boolean).join('-');
    if (!id) return null;
    return {
      id,
      label: raw.timerLabel ? String(raw.timerLabel) : null,
      status,
      durationMs: num(raw.originalDurationInMillis),
      remainingMs,
      triggerAt,
      localEndAt,
      createdAt: num(raw.createdDate),
      updatedAt: num(raw.lastUpdatedDate),
      deviceSerial: raw.deviceSerialNumber ? String(raw.deviceSerialNumber) : null,
      deviceType: raw.deviceType ? String(raw.deviceType) : null,
    };
  }

  function isActive(t) {
    return !!t && ACTIVE.has(t.status);
  }

  function makeEvent(type, t, opts) {
    const nowMs = opts.nowMs;
    // event_id determinista: si el mismo cambio se detecta dos veces (reinstalación,
    // reintento), la nube lo descarta con INSERT OR IGNORE.
    const discriminator =
      type === EVENT_TYPES.PAUSED || type === EVENT_TYPES.RESUMED || type === EVENT_TYPES.UPDATED
        ? ':' + (t.updatedAt !== null ? t.updatedAt : nowMs)
        : '';
    return {
      schema_version: SCHEMA_VERSION,
      event_id: `${t.id}:${t.createdAt !== null ? t.createdAt : 'na'}:${type}${discriminator}`,
      type,
      occurred_at: iso(opts.occurredAt),
      detected_at: iso(nowMs),
      inference: opts.inference, // exact | estimated | window | first_seen
      window_start: opts.windowStart !== undefined ? iso(opts.windowStart) : null,
      timer: {
        notification_id: t.id,
        label: t.label,
        status: t.status,
        duration_ms: t.durationMs,
        remaining_ms: t.remainingMs,
        trigger_at: iso(t.triggerAt),
        created_at: iso(t.createdAt),
      },
      device: { serial: t.deviceSerial, type: t.deviceType, name: null },
      changes: opts.changes || null,
    };
  }

  function endEvent(prev, cur, prevTakenAt, nowMs) {
    // Sonó solo si ya pasó su hora de término. OJO: Amazon deja los timers CANCELADOS
    // en la lista con status OFF y remainingTime 0, igual que los terminados, así que
    // el estado no sirve para distinguirlos: decide únicamente la hora (confirmado 22 nov 2026).
    const endAt = prev.localEndAt != null ? prev.localEndAt : prev.triggerAt;
    const reachedEnd = prev.status === 'ON' && endAt !== null && nowMs >= endAt - FINISH_TOLERANCE_MS;
    if (reachedEnd) {
      const ringAt = prev.triggerAt !== null ? prev.triggerAt : endAt;
      return makeEvent(EVENT_TYPES.FINISHED, prev, {
        nowMs,
        occurredAt: Math.min(ringAt, nowMs),
        inference: 'estimated',
        windowStart: prevTakenAt,
      });
    }
    // Desapareció antes de tiempo (o estando en pausa): lo cancelaron.
    return makeEvent(EVENT_TYPES.CANCELLED, prev, {
      nowMs,
      occurredAt: nowMs,
      inference: 'window',
      windowStart: prevTakenAt,
    });
  }

  /**
   * Compara la foto anterior con la lista actual.
   * @param {{takenAt:number, timers:Object<string,object>}|null} prevSnapshot  null = primera lectura
   * @param {Array} rawNotifications  lista cruda de /api/notifications
   * @param {number} nowMs
   * @returns {{events:Array, snapshot:{takenAt:number, timers:Object}}}
   */
  function diffTimers(prevSnapshot, rawNotifications, nowMs) {
    const prevTimers = (prevSnapshot && prevSnapshot.timers) || {};
    const prevTakenAt = prevSnapshot ? prevSnapshot.takenAt : null;
    const firstRun = !prevSnapshot;
    const current = {};
    for (const raw of rawNotifications || []) {
      const t = normalizeTimer(raw, nowMs);
      if (t) current[t.id] = t;
    }

    const events = [];
    const nextTimers = {};

    for (const id of Object.keys(current)) {
      const cur = current[id];
      if (!isActive(cur)) continue;
      nextTimers[id] = cur;
      const prev = prevTimers[id];
      const sameTimer = prev && prev.createdAt === cur.createdAt;

      if (!sameTimer) {
        // Mismo id pero otro createdDate: Amazon reutilizó el índice; cerramos el anterior.
        if (prev) events.push(endEvent(prev, null, prevTakenAt, nowMs));
        events.push(
          makeEvent(EVENT_TYPES.CREATED, cur, {
            nowMs,
            occurredAt: cur.createdAt !== null ? cur.createdAt : nowMs,
            inference: firstRun ? 'first_seen' : cur.createdAt !== null ? 'exact' : 'window',
            windowStart: firstRun ? undefined : prevTakenAt,
          })
        );
        continue;
      }

      if (prev.status === 'ON' && cur.status === 'PAUSED') {
        events.push(makeEvent(EVENT_TYPES.PAUSED, cur, { nowMs, occurredAt: cur.updatedAt || nowMs, inference: cur.updatedAt ? 'exact' : 'window', windowStart: prevTakenAt }));
      } else if (prev.status === 'PAUSED' && cur.status === 'ON') {
        events.push(makeEvent(EVENT_TYPES.RESUMED, cur, { nowMs, occurredAt: cur.updatedAt || nowMs, inference: cur.updatedAt ? 'exact' : 'window', windowStart: prevTakenAt }));
      }

      const changes = {};
      if (prev.durationMs !== cur.durationMs) changes.duration_ms = [prev.durationMs, cur.durationMs];
      if (prev.label !== cur.label) changes.label = [prev.label, cur.label];
      // "Alexa, agrega 5 minutos": cambia la hora de término sin pausar.
      if (
        prev.status === 'ON' && cur.status === 'ON' &&
        prev.triggerAt !== null && cur.triggerAt !== null &&
        Math.abs(cur.triggerAt - prev.triggerAt) > 15000
      ) changes.trigger_at = [iso(prev.triggerAt), iso(cur.triggerAt)];
      if (Object.keys(changes).length) {
        events.push(makeEvent(EVENT_TYPES.UPDATED, cur, { nowMs, occurredAt: cur.updatedAt || nowMs, inference: cur.updatedAt ? 'exact' : 'window', windowStart: prevTakenAt, changes }));
      }
    }

    for (const id of Object.keys(prevTimers)) {
      const prev = prevTimers[id];
      if (!isActive(prev)) continue;
      const cur = current[id];
      const stillSame = cur && isActive(cur) && cur.createdAt === prev.createdAt;
      if (stillSame) continue;
      if (cur && isActive(cur)) continue; // ya cerrado arriba (id reutilizado)
      events.push(endEvent(prev, cur || null, prevTakenAt, nowMs));
    }

    return { events, snapshot: { takenAt: nowMs, timers: nextTimers } };
  }

  /** Añade el nombre del dispositivo y los datos del negocio a cada evento. */
  function enrichEvents(events, ctx) {
    const names = (ctx && ctx.deviceNames) || {};
    return events.map((e) => ({
      ...e,
      business_id: ctx.businessId || null,
      agent_id: ctx.agentId || null,
      device: { ...e.device, name: (e.device.serial && names[e.device.serial]) || null },
    }));
  }

  function makeAgentEvent(type, ctx, nowMs, data) {
    return {
      schema_version: SCHEMA_VERSION,
      event_id: `${ctx.agentId || 'agent'}:${type}:${nowMs}`,
      type, // agent.heartbeat | agent.session_expired | agent.session_restored | agent.error
      occurred_at: iso(nowMs),
      detected_at: iso(nowMs),
      inference: 'exact',
      business_id: ctx.businessId || null,
      agent_id: ctx.agentId || null,
      data: data || null,
    };
  }

  // ======================= LISTAS (stock / carta del día) =======================

  const LIST_EVENT_TYPES = Object.freeze({
    ADDED: 'stock.agregado',     // apareció un artículo nuevo en la lista
    SOLD_OUT: 'stock.agotado',   // ACTIVE → COMPLETE ("Alexa, quita X de la lista")
    RESTOCKED: 'stock.repuesto', // COMPLETE → ACTIVE (se desmarcó)
    RENAMED: 'stock.renombrado',
    REMOVED: 'stock.retirado',   // desapareció de la lista
  });

  function parseTime(v) {
    if (v === null || v === undefined || v === '') return null;
    const n = Number(v);
    if (Number.isFinite(n)) return n;
    const d = Date.parse(v);
    return Number.isFinite(d) ? d : null;
  }

  function normalizeListItem(raw) {
    if (!raw) return null;
    const id = raw.itemId || raw.id;
    if (!id) return null;
    return {
      id: String(id),
      name: String(raw.itemName || raw.value || raw.name || '').trim(),
      status: String(raw.itemStatus || (raw.completed ? 'COMPLETE' : 'ACTIVE')).toUpperCase(),
      version: raw.version !== undefined ? Number(raw.version) : null,
      // API v2 (confirmado 22 nov 2026): updateAt / createAt en epoch ms. Los demás son por si cambia.
      updatedAt: parseTime(raw.updateAt || raw.updatedDateTime || raw.updatedTime || raw.lastUpdatedDate || raw.updatedDate),
      createdAt: parseTime(raw.createAt || raw.createdDateTime),
    };
  }

  function makeListEvent(type, item, list, opts) {
    const v = item.version !== null && item.version !== undefined ? item.version : opts.nowMs;
    return {
      schema_version: SCHEMA_VERSION,
      event_id: `${list.id}:${item.id}:${type}:${v}`,
      type,
      occurred_at: iso(item.updatedAt && type !== LIST_EVENT_TYPES.REMOVED ? item.updatedAt : opts.nowMs),
      detected_at: iso(opts.nowMs),
      inference: item.updatedAt && type !== LIST_EVENT_TYPES.REMOVED ? 'exact' : 'window',
      window_start: iso(opts.windowStart),
      list: { id: list.id, name: list.name },
      item: { id: item.id, name: item.name, status: item.status, version: item.version },
      changes: opts.changes || null,
    };
  }

  /**
   * Compara la foto anterior de una lista con la actual.
   * Primera lectura (prev = null): no genera eventos, solo guarda la foto
   * (evita una avalancha de "agregado" al instalar o al reiniciar).
   */
  function diffList(prevSnapshot, rawItems, nowMs, list) {
    const prev = (prevSnapshot && prevSnapshot.listId === list.id && prevSnapshot.items) || null;
    const windowStart = prevSnapshot ? prevSnapshot.takenAt : null;
    const current = {};
    for (const raw of rawItems || []) {
      const it = normalizeListItem(raw);
      if (it) current[it.id] = it;
    }
    const events = [];
    if (prev) {
      for (const id of Object.keys(current)) {
        const cur = current[id];
        const old = prev[id];
        const o = { nowMs, windowStart };
        if (!old) { events.push(makeListEvent(LIST_EVENT_TYPES.ADDED, cur, list, o)); continue; }
        if (old.status !== 'COMPLETE' && cur.status === 'COMPLETE') events.push(makeListEvent(LIST_EVENT_TYPES.SOLD_OUT, cur, list, o));
        else if (old.status === 'COMPLETE' && cur.status !== 'COMPLETE') events.push(makeListEvent(LIST_EVENT_TYPES.RESTOCKED, cur, list, o));
        if (old.name !== cur.name) events.push(makeListEvent(LIST_EVENT_TYPES.RENAMED, cur, list, { ...o, changes: { name: [old.name, cur.name] } }));
      }
      for (const id of Object.keys(prev)) {
        if (!current[id]) events.push(makeListEvent(LIST_EVENT_TYPES.REMOVED, prev[id], list, { nowMs, windowStart }));
      }
    }
    return { events, snapshot: { listId: list.id, listName: list.name, takenAt: nowMs, items: current } };
  }

  /** Busca una lista por nombre (sin distinguir mayúsculas ni tildes). */
  function findList(lists, wanted) {
    const norm = (s) => String(s || '').normalize('NFD').replace(/[̀-ͯ]/g, '').trim().toLowerCase();
    const w = norm(wanted);
    for (const l of lists || []) {
      const name = l.listName || (l.listType ? String(l.listType).charAt(0) + String(l.listType).slice(1).toLowerCase() : '');
      if (norm(name) === w) return { id: String(l.listId || l.id), name, type: l.listType || null };
    }
    return null;
  }

  return {
    SCHEMA_VERSION,
    EVENT_TYPES,
    LIST_EVENT_TYPES,
    FINISH_TOLERANCE_MS,
    normalizeTimer,
    diffTimers,
    enrichEvents,
    makeAgentEvent,
    normalizeListItem,
    diffList,
    findList,
  };
});
