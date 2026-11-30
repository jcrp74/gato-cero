/*
 * sink.js — Bandeja de salida persistente hacia el endpoint del sistema.
 *
 * Los eventos se guardan primero en chrome.storage.local y se envían por lotes.
 * Si la nube no responde, se reintenta con espera creciente; nada se pierde
 * mientras Chrome siga instalado (tope de OUTBOX_MAX eventos).
 */
(function (root) {
  'use strict';

  const OUTBOX_KEY = 'outbox';
  const OUTBOX_MAX = 5000;
  const BATCH_SIZE = 50;

  async function readOutbox() {
    const { [OUTBOX_KEY]: box } = await chrome.storage.local.get(OUTBOX_KEY);
    return Array.isArray(box) ? box : [];
  }

  async function enqueue(events) {
    if (!events || !events.length) return 0;
    const box = await readOutbox();
    const seen = new Set(box.map((e) => e.event_id));
    for (const e of events) if (!seen.has(e.event_id)) box.push(e);
    // Si se llena, se descartan los más viejos (heartbeats primero).
    while (box.length > OUTBOX_MAX) {
      const i = box.findIndex((e) => e.type === 'agent.heartbeat');
      box.splice(i >= 0 ? i : 0, 1);
    }
    await chrome.storage.local.set({ [OUTBOX_KEY]: box });
    return box.length;
  }

  /**
   * Envía la bandeja. Devuelve {sent, pending, error}.
   * Contrato: POST {endpointUrl} con Authorization: Bearer <token>
   * body {source:'alexa-timers', agent_id, events:[...]} → 2xx = aceptado.
   */
  async function flush(config) {
    let box = await readOutbox();
    if (!box.length) return { sent: 0, pending: 0, error: null };
    if (!config.endpointUrl) return { sent: 0, pending: box.length, error: 'Falta configurar endpointUrl' };
    let sent = 0;
    while (box.length) {
      const batch = box.slice(0, BATCH_SIZE);
      let res;
      try {
        res = await fetch(config.endpointUrl, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            ...(config.token ? { Authorization: `Bearer ${config.token}` } : {}),
          },
          body: JSON.stringify({ source: 'alexa-timers', agent_id: config.agentId, events: batch }),
        });
      } catch (e) {
        return { sent, pending: box.length, error: `Red: ${e.message}` };
      }
      if (!res.ok) {
        return { sent, pending: box.length, error: `Endpoint respondió ${res.status}` };
      }
      const ids = new Set(batch.map((e) => e.event_id));
      // Releer por si se encolaron eventos mientras se enviaba.
      box = (await readOutbox()).filter((e) => !ids.has(e.event_id));
      await chrome.storage.local.set({ [OUTBOX_KEY]: box });
      sent += batch.length;
    }
    return { sent, pending: 0, error: null };
  }

  root.AlexaSink = { enqueue, flush, readOutbox };
})(typeof self !== 'undefined' ? self : globalThis);
