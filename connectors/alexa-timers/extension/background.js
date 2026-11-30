/*
 * background.js — Service worker (MV3) del lector de timers de Alexa.
 *
 * Cada N segundos (chrome.alarms, mínimo 30 s):
 *   1. lee /api/notifications con la sesión de Amazon del navegador
 *   2. compara con la foto anterior (core.js) → eventos
 *   3. los encola y los envía a la nube (sink.js)
 * Además: heartbeat cada 10 min, aviso de sesión vencida, y mensajes para
 * la página de diagnóstico (diagnose, speak, pollNow, getStatus).
 */
importScripts('core.js', 'alexa-client.js', 'sink.js', 'gato-bridge.js');

const Core = self.AlexaTimersCore;
const POLL_ALARM = 'alexa-poll';
const HEARTBEAT_MS = 10 * 60 * 1000;
const DEVICES_REFRESH_MS = 60 * 60 * 1000;
const RATE_BACKOFF_MS = 2 * 60 * 1000;
const ORIGIN_RULE_ID = 4101;

const DEFAULT_CONFIG = {
  enabled: true,
  endpointUrl: '',      // p.ej. https://api.tudominio.com/alexa/events
  token: '',            // token por negocio (Bearer)
  businessId: '',       // p.ej. "mi-negocio"
  amazonPage: 'amazon.com',
  locale: 'es-US',
  pollSeconds: 30,
  spoofOrigin: true,    // reescribe Origin/Referer solo en peticiones del propio service worker
  cachedNotifications: true,
  stockListName: 'stock', // lista personalizada de Alexa a vigilar ('' = no vigilar listas)
  calibrationListName: 'calibracion', // lista donde se dictan productos para ver cómo los escribe Alexa (se lee a pedido)
  listPollSeconds: 60,
};
const LIST_RULE_ID = 4102;

// ---------- configuración y estado ----------

async function getConfig() {
  const { config, agentId } = await chrome.storage.local.get(['config', 'agentId']);
  let id = agentId;
  if (!id) {
    id = crypto.randomUUID();
    await chrome.storage.local.set({ agentId: id });
  }
  return { ...DEFAULT_CONFIG, ...(config || {}), agentId: id };
}

async function getState() {
  const { state } = await chrome.storage.local.get('state');
  return state || {
    snapshot: null,
    deviceNames: {},
    devicesFetchedAt: 0,
    lastOkAt: 0,
    lastError: null,
    sessionStatus: 'unknown', // ok | expired | unknown
    backoffUntil: 0,
    lastHeartbeatAt: 0,
    lastFlush: null,
  };
}

async function saveState(state) {
  await chrome.storage.local.set({ state });
}

function makeClient(config) {
  return new self.AlexaClient({
    amazonPage: config.amazonPage,
    locale: config.locale,
    getCookie: async (url, name) => {
      const c = await chrome.cookies.get({ url, name });
      return c ? c.value : null;
    },
  });
}

// ---------- reglas de cabeceras (Origin / Referer) ----------

async function applyHeaderRules(config) {
  const add = config.spoofOrigin
    ? [{
        id: ORIGIN_RULE_ID,
        priority: 1,
        action: {
          type: 'modifyHeaders',
          requestHeaders: [
            { header: 'origin', operation: 'set', value: `https://alexa.${config.amazonPage}` },
            { header: 'referer', operation: 'set', value: `https://alexa.${config.amazonPage}/spa/index.html` },
          ],
        },
        // TAB_ID_NONE = peticiones que no vienen de una pestaña (este service worker).
        // La navegación normal del usuario en amazon.com no se toca.
        // www.<mkt> (listas) queda fuera: usa su propio Origin (regla LIST_RULE_ID).
        condition: {
          requestDomains: [config.amazonPage],
          excludedRequestDomains: [`www.${config.amazonPage}`],
          tabIds: [chrome.tabs.TAB_ID_NONE],
          resourceTypes: ['xmlhttprequest', 'other'],
        },
      }, {
        id: LIST_RULE_ID,
        priority: 1,
        action: {
          type: 'modifyHeaders',
          requestHeaders: [
            { header: 'origin', operation: 'set', value: `https://www.${config.amazonPage}` },
            { header: 'referer', operation: 'set', value: `https://www.${config.amazonPage}/alexaquantum/sp/alexaShoppingList` },
          ],
        },
        condition: {
          requestDomains: [`www.${config.amazonPage}`],
          tabIds: [chrome.tabs.TAB_ID_NONE],
          resourceTypes: ['xmlhttprequest', 'other'],
        },
      }]
    : [];
  await chrome.declarativeNetRequest.updateSessionRules({ removeRuleIds: [ORIGIN_RULE_ID, LIST_RULE_ID], addRules: add });
}

// ---------- métricas de peso (para el diagnóstico y el heartbeat) ----------

function updateMetrics(prev, r) {
  const day = new Date(r.now).toISOString().slice(0, 10);
  const m = prev && prev.day === day ? { ...prev } : { day, pollsToday: 0, errorsToday: 0, bytesToday: 0, requestsToday: 0, avgPollMs: null };
  m.pollsToday += 1;
  if (!r.ok) m.errorsToday += 1;
  m.bytesToday += r.bytes;
  m.requestsToday += r.requests;
  m.lastPollMs = r.ms;
  m.lastBytes = r.bytes;
  // Promedio móvil: pondera más las últimas consultas.
  m.avgPollMs = m.avgPollMs === null ? r.ms : Math.round(m.avgPollMs * 0.9 + r.ms * 0.1);
  m.avgBytes = m.avgBytes == null ? r.bytes : Math.round(m.avgBytes * 0.9 + r.bytes * 0.1);
  return m;
}

// ---------- ciclo principal ----------

let running = null;

function setBadge(kind) {
  const map = { ok: ['', '#2e7d32'], expired: ['!', '#c62828'], error: ['?', '#ef6c00'], off: ['off', '#757575'] };
  const [text, color] = map[kind] || map.error;
  chrome.action.setBadgeText({ text });
  chrome.action.setBadgeBackgroundColor({ color });
}

async function tick(reason) {
  if (running) return running;
  running = (async () => {
    const config = await getConfig();
    const state = await getState();
    const now = Date.now();
    const ctx = { businessId: config.businessId, agentId: config.agentId, deviceNames: state.deviceNames };

    if (!config.enabled) { setBadge('off'); return { skipped: 'disabled' }; }
    if (state.backoffUntil > now && reason !== 'manual') return { skipped: 'backoff' };

    const client = makeClient(config);
    const outgoing = [];
    const t0 = Date.now();
    let pollOk = false;
    let rawNotifications = null;
    try {
      if (now - state.devicesFetchedAt > DEVICES_REFRESH_MS) {
        const devices = await client.getDevices();
        state.deviceNames = Object.fromEntries(devices.map((d) => [d.serialNumber, d.accountName]));
        state.devicesFetchedAt = now;
        ctx.deviceNames = state.deviceNames;
      }
      const raw = await client.getNotifications({ cached: config.cachedNotifications });
      rawNotifications = raw;
      const { events, snapshot } = Core.diffTimers(state.snapshot, raw, Date.now());
      state.snapshot = snapshot;
      outgoing.push(...Core.enrichEvents(events, ctx));

      if (state.sessionStatus === 'expired') {
        outgoing.push(Core.makeAgentEvent('agent.session_restored', ctx, now));
      }
      state.sessionStatus = 'ok';
      state.lastOkAt = now;
      state.lastError = null;
      pollOk = true;
      setBadge('ok');
    } catch (e) {
      const kind = e && e.kind;
      state.lastError = { at: now, kind: kind || 'unknown', message: String(e && e.message) };
      if (kind === 'auth') {
        // Avisar a la nube una sola vez por caída (para alertar por WhatsApp, p.ej.).
        if (state.sessionStatus !== 'expired') {
          outgoing.push(Core.makeAgentEvent('agent.session_expired', ctx, now, { message: state.lastError.message }));
        }
        state.sessionStatus = 'expired';
        setBadge('expired');
      } else if (kind === 'rate') {
        state.backoffUntil = now + RATE_BACKOFF_MS;
        setBadge('error');
      } else {
        setBadge('error');
      }
    }

    // Lista de stock: aparte, para que un fallo aquí no afecte a los timers ni al estado de sesión.
    if (pollOk && config.stockListName && (reason === 'manual' || now - (state.lastListPollAt || 0) >= (Number(config.listPollSeconds) || 60) * 1000 - 2000)) {
      state.lastListPollAt = now;
      try {
        const info = Core.findList(await client.getLists(), config.stockListName);
        if (!info) throw Object.assign(new Error(`No existe una lista llamada "${config.stockListName}" en la cuenta.`), { kind: 'config' });
        const raw = await client.getListItems(info.id);
        const { events, snapshot } = Core.diffList(state.listSnapshot, raw, Date.now(), info);
        state.listSnapshot = snapshot;
        outgoing.push(...events.map((e) => ({ ...e, business_id: config.businessId || null, agent_id: config.agentId })));
        state.listError = null;
        state.listOkAt = now;
      } catch (e) {
        state.listError = { at: now, kind: (e && e.kind) || 'unknown', message: String(e && e.message) };
      }
    }

    state.metrics = updateMetrics(state.metrics, { ok: pollOk, ms: Date.now() - t0, bytes: client.bytesIn, requests: client.requests, now });

    if (now - state.lastHeartbeatAt > HEARTBEAT_MS) {
      const m = state.metrics;
      outgoing.push(Core.makeAgentEvent('agent.heartbeat', ctx, now, {
        session: state.sessionStatus,
        last_ok_at: state.lastOkAt ? new Date(state.lastOkAt).toISOString() : null,
        active_timers: state.snapshot ? Object.keys(state.snapshot.timers).length : 0,
        last_error: state.lastError,
        version: chrome.runtime.getManifest().version,
        metrics: { polls_today: m.pollsToday, errors_today: m.errorsToday, kb_today: Math.round(m.bytesToday / 1024), avg_poll_ms: m.avgPollMs },
      }));
      state.lastHeartbeatAt = now;
    }

    await self.AlexaSink.enqueue(outgoing);
    // Si la nube está caída, no insistir en cada consulta: espera creciente de 30 s a 15 min.
    if (reason === 'manual' || !(state.flushBackoffUntil > Date.now())) {
      state.lastFlush = { at: Date.now(), ...(await self.AlexaSink.flush(config)) };
      if (state.lastFlush.error && state.lastFlush.pending) {
        state.flushFailures = (state.flushFailures || 0) + 1;
        state.flushBackoffUntil = Date.now() + Math.min(15 * 60000, 30000 * 2 ** (state.flushFailures - 1));
      } else {
        state.flushFailures = 0;
        state.flushBackoffUntil = 0;
      }
    }
    if (self.AlexaGatoBridge) {
      await self.AlexaGatoBridge.reportPoll({
        pollOk,
        error: state.lastError,
        rawNotifications,
        lastOkAtMs: state.lastOkAt,
        nowMs: now,
        extensionId: (chrome.runtime && chrome.runtime.id) || 'njnilegieoakpmdaeedcplhnniamphbo',
        extensionVersion: chrome.runtime.getManifest().version,
      });
    }
    await saveState(state);
    return { events: outgoing.length, flush: state.lastFlush, session: state.sessionStatus };
  })();
  try {
    return await running;
  } finally {
    running = null;
  }
}

async function schedule() {
  const config = await getConfig();
  await applyHeaderRules(config);
  const periodInMinutes = Math.max(30, Number(config.pollSeconds) || 30) / 60;
  await chrome.alarms.clear(POLL_ALARM);
  if (config.enabled) await chrome.alarms.create(POLL_ALARM, { periodInMinutes, delayInMinutes: 0.1 });
  else setBadge('off');
}

chrome.runtime.onInstalled.addListener(() => schedule());
chrome.runtime.onStartup.addListener(() => schedule());
chrome.alarms.onAlarm.addListener((a) => { if (a.name === POLL_ALARM) tick('alarm'); });
chrome.storage.onChanged.addListener((changes, area) => { if (area === 'local' && changes.config) schedule(); });

// ---------- diagnóstico (sin mostrar nunca valores de cookies ni csrf) ----------

async function diagnose() {
  const config = await getConfig();
  const steps = [];
  const step = async (name, fn) => {
    const t0 = Date.now();
    try {
      const detail = await fn();
      steps.push({ name, ok: true, ms: Date.now() - t0, detail });
      return detail;
    } catch (e) {
      steps.push({ name, ok: false, ms: Date.now() - t0, detail: `${e.kind || 'error'}: ${e.message}` });
      return null;
    }
  };

  await step('Cookies de Amazon en este perfil', async () => {
    const all = await chrome.cookies.getAll({ domain: config.amazonPage });
    const names = [...new Set(all.map((c) => c.name))].sort();
    if (!names.some((n) => /^(at-|sess-at-|session-token|x-)/.test(n))) {
      throw Object.assign(new Error(`No hay sesión iniciada (cookies: ${names.join(', ') || 'ninguna'})`), { kind: 'auth' });
    }
    return `Nombres presentes: ${names.join(', ')}`;
  });

  const client = makeClient(config);
  await step('Host de la API (websiteApiUrl)', async () => client.ensureBase());
  await step('Token CSRF', async () => { await client.ensureCsrf(); return 'obtenido (valor oculto)'; });
  const devices = await step('Dispositivos', async () => {
    const list = await client.getDevices();
    return list
      .filter((d) => d.deviceFamily !== 'UNKNOWN')
      .map((d) => ({
        name: d.accountName,
        family: d.deviceFamily,
        type: d.deviceType,
        serial: d.serialNumber,
        online: d.online,
        timers_capable: Array.isArray(d.capabilities) ? d.capabilities.includes('TIMERS_AND_ALARMS') : null,
      }));
  });
  await step('Notificaciones (/api/notifications)', async () => {
    const list = await client.getNotifications({ cached: config.cachedNotifications });
    const timers = list.filter((n) => String(n.type).toLowerCase() === 'timer');
    const sample = timers[0] || list[0] || null;
    return {
      total: list.length,
      por_tipo: list.reduce((m, n) => ((m[n.type] = (m[n.type] || 0) + 1), m), {}),
      timers_activos: timers.filter((t) => ['ON', 'PAUSED'].includes(String(t.status).toUpperCase())).length,
      campos_de_ejemplo: sample ? Object.keys(sample).sort() : [],
      ejemplo: sample
        ? {
            type: sample.type, status: sample.status, timerLabel: sample.timerLabel,
            originalDurationInMillis: sample.originalDurationInMillis, remainingTime: sample.remainingTime,
            triggerTime: sample.triggerTime, createdDate: sample.createdDate, deviceSerialNumber: sample.deviceSerialNumber,
          }
        : null,
    };
  });
  const lists = await step('Listas de la cuenta (alexashoppinglists)', async () => {
    const all = await client.getLists();
    return {
      acceso: client.listsAuthMode,
      listas: all.map((l) => ({ nombre: l.listName || l.listType, tipo: l.listType })),
      _raw: all,
    };
  });
  if (lists) {
    const raw = lists._raw;
    delete lists._raw;
    await step(`Lista "${config.stockListName || '(sin configurar)'}"`, async () => {
      if (!config.stockListName) throw Object.assign(new Error('No hay lista configurada en Opciones'), { kind: 'config' });
      const info = Core.findList(raw, config.stockListName);
      if (!info) throw Object.assign(new Error(`No existe una lista llamada "${config.stockListName}"`), { kind: 'config' });
      const items = await client.getListItems(info.id);
      return {
        articulos: items.length,
        disponibles: items.filter((i) => String(i.itemStatus).toUpperCase() !== 'COMPLETE').length,
        agotados: items.filter((i) => String(i.itemStatus).toUpperCase() === 'COMPLETE').length,
        campos_de_ejemplo: items[0] ? Object.keys(items[0]).sort() : [],
        ejemplo: items[0] || null,
        todos: items.map((i) => `${String(i.itemStatus).toUpperCase() === 'COMPLETE' ? '✗' : '✓'} ${i.itemName}`),
      };
    });
  }
  await step('Endpoint de la nube', async () => {
    if (!config.endpointUrl) throw new Error('Falta configurar endpointUrl en Opciones');
    return `${config.endpointUrl} (agente ${config.agentId})`;
  });
  return { at: new Date().toISOString(), config: { ...config, token: config.token ? '••••' : '' }, steps, devices };
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  (async () => {
    switch (msg && msg.cmd) {
      case 'diagnose':
        return diagnose();
      case 'pollNow':
        return tick('manual');
      case 'getStatus': {
        const [state, box, config, store] = await Promise.all([
          getState(), self.AlexaSink.readOutbox(), getConfig(),
          chrome.storage.local.getBytesInUse(null),
        ]);
        return {
          state, pending: box.length, lastEvents: box.slice(-10),
          version: chrome.runtime.getManifest().version,
          pollSeconds: Math.max(30, Number(config.pollSeconds) || 30),
          enabled: config.enabled, endpointConfigured: !!config.endpointUrl,
          storageBytes: store,
        };
      }
      case 'getDevices': {
        const list = await makeClient(await getConfig()).getDevices();
        return list.map((d) => ({
          name: d.accountName, family: d.deviceFamily, serial: d.serialNumber, online: d.online,
          timers_capable: Array.isArray(d.capabilities) ? d.capabilities.includes('TIMERS_AND_ALARMS') : null,
        }));
      }
      case 'addListItem': {
        const config = await getConfig();
        const client = makeClient(config);
        const info = Core.findList(await client.getLists(), config.stockListName);
        if (!info) throw new Error(`No existe una lista llamada "${config.stockListName}"`);
        await client.addListItem(info.id, msg.name);
        return { list: info.name, added: String(msg.name).trim(), auth: client.listsAuthMode };
      }
      case 'listItemAction': {
        // Siempre con la versión fresca del artículo (Amazon rechaza versiones viejas).
        const config = await getConfig();
        const client = makeClient(config);
        const info = Core.findList(await client.getLists(), config.stockListName);
        if (!info) throw new Error(`No existe una lista llamada "${config.stockListName}"`);
        const items = await client.getListItems(info.id);
        const targets = msg.action === 'clearAll' ? items : items.filter((i) => i.itemId === msg.itemId);
        if (!targets.length) throw new Error('El artículo ya no está en la lista');
        for (const it of targets) {
          if (msg.action === 'delete' || msg.action === 'clearAll') await client.deleteListItem(info.id, it.itemId, it.version);
          else await client.setListItemStatus(info.id, it.itemId, it.version, msg.action === 'complete' ? 'COMPLETE' : 'ACTIVE');
        }
        await tick('manual'); // refresca la Carta del día y registra las migajas del cambio
        return { done: targets.length, action: msg.action };
      }
      case 'getCalibration':
      case 'clearCalibration': {
        // Calibración: se dicta cada producto a la lista "calibracion" y aquí se ve cómo lo escribió Alexa.
        // Esos textos son los "nombres para voz" del catálogo. No genera migajas.
        const config = await getConfig();
        const client = makeClient(config);
        const wanted = config.calibrationListName || 'calibracion';
        const info = Core.findList(await client.getLists(), wanted);
        if (!info) throw new Error(`No existe la lista "${wanted}". Créala diciendo: "Alexa, crea una lista llamada ${wanted}".`);
        const items = await client.getListItems(info.id);
        if (msg.cmd === 'clearCalibration') {
          for (const it of items) await client.deleteListItem(info.id, it.itemId, it.version);
          return { list: info.name, removed: items.length };
        }
        return {
          list: info.name,
          items: items
            .map((i) => ({ name: i.itemName, at: Number(i.createAt) || null }))
            .sort((a, b) => (a.at || 0) - (b.at || 0)),
        };
      }
      case 'getOutbox':
        return self.AlexaSink.readOutbox();
      case 'clearOutbox': {
        const box = await self.AlexaSink.readOutbox();
        await chrome.storage.local.set({ outbox: [] });
        return { removed: box.length };
      }
      case 'speak': {
        const config = await getConfig();
        const client = makeClient(config);
        const devices = await client.getDevices();
        const device = devices.find((d) => d.serialNumber === msg.serial);
        if (!device) throw new Error('Dispositivo no encontrado');
        return msg.mode === 'announce' ? client.announce(device, msg.text) : client.speak(device, msg.text);
      }
      case 'resetSnapshot': {
        const state = await getState();
        state.snapshot = null;
        state.listSnapshot = null;
        await saveState(state);
        return { ok: true };
      }
      default:
        throw new Error('Comando desconocido');
    }
  })()
    .then((r) => sendResponse({ ok: true, result: r }))
    .catch((e) => sendResponse({ ok: false, error: `${(e && e.kind) || 'error'}: ${e && e.message}` }));
  return true;
});
