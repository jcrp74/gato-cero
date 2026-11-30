/* Pruebas de core.js. Se corren abriendo tests/test.html en Chrome (o con Node: node tests/node-run.js). */
(function (root) {
  const C = root.AlexaTimersCore;
  const T0 = Date.UTC(2026, 10, 22, 15, 0, 0); // 22 nov 2026 10:00 Lima
  const MIN = 60000;

  function timer(over) {
    return {
      id: 'A1RABVCI4QCIKC-G0911W0000000001-uuid-1',
      type: 'Timer',
      status: 'ON',
      timerLabel: null,
      originalDurationInMillis: 10 * MIN,
      remainingTime: 10 * MIN,
      triggerTime: T0 + 10 * MIN,
      createdDate: T0,
      lastUpdatedDate: T0,
      deviceSerialNumber: 'G0911W0000000001',
      deviceType: 'A1RABVCI4QCIKC',
      ...over,
    };
  }
  const types = (r) => r.events.map((e) => e.type);

  const tests = [];
  const test = (name, fn) => tests.push({ name, fn });
  const eq = (a, b, msg) => {
    const ja = JSON.stringify(a), jb = JSON.stringify(b);
    if (ja !== jb) throw new Error(`${msg || 'distinto'}: esperado ${jb}, obtenido ${ja}`);
  };

  test('primera lectura: timer activo → created first_seen', () => {
    const r = C.diffTimers(null, [timer()], T0 + 5000);
    eq(types(r), ['timer.created']);
    eq(r.events[0].inference, 'first_seen');
    eq(r.events[0].occurred_at, new Date(T0).toISOString());
  });

  test('ignora alarmas y recordatorios', () => {
    const r = C.diffTimers(null, [{ type: 'Alarm', status: 'ON', id: 'x' }, { type: 'Reminder', status: 'ON', id: 'y' }], T0);
    eq(r.events.length, 0);
    eq(Object.keys(r.snapshot.timers).length, 0);
  });

  test('timer nuevo entre lecturas → created exact con hora de Amazon', () => {
    const s0 = C.diffTimers(null, [], T0).snapshot;
    const r = C.diffTimers(s0, [timer({ createdDate: T0 + 10000 })], T0 + 30000);
    eq(types(r), ['timer.created']);
    eq(r.events[0].inference, 'exact');
    eq(r.events[0].occurred_at, new Date(T0 + 10000).toISOString());
  });

  test('misma lista dos veces → sin eventos (idempotente)', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const r = C.diffTimers(s1, [timer({ remainingTime: 9 * MIN })], T0 + MIN);
    eq(r.events.length, 0);
  });

  test('desaparece después de su hora → finished en triggerTime', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const r = C.diffTimers(s1, [], T0 + 10 * MIN + 20000);
    eq(types(r), ['timer.finished']);
    eq(r.events[0].occurred_at, new Date(T0 + 10 * MIN).toISOString());
  });

  test('desaparece antes de su hora → cancelled con ventana', () => {
    const s1 = C.diffTimers(null, [timer()], T0 + MIN).snapshot;
    const r = C.diffTimers(s1, [], T0 + 3 * MIN);
    eq(types(r), ['timer.cancelled']);
    eq(r.events[0].inference, 'window');
    eq(r.events[0].window_start, new Date(T0 + MIN).toISOString());
  });

  test('caso real 22-nov: cancelado queda OFF con 0 restante → cancelled (no finished)', () => {
    const s1 = C.diffTimers(null, [timer({ remainingTime: 272176, triggerTime: T0 + 272176 })], T0).snapshot;
    const r = C.diffTimers(s1, [timer({ status: 'OFF', remainingTime: 0, triggerTime: 0 })], T0 + 30000);
    eq(types(r), ['timer.cancelled']);
  });

  test('terminado queda OFF con 0 restante después de su hora → finished', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const r = C.diffTimers(s1, [timer({ status: 'OFF', remainingTime: 0 })], T0 + 10 * MIN + 30000);
    eq(types(r), ['timer.finished']);
    eq(r.events[0].occurred_at, new Date(T0 + 10 * MIN).toISOString());
  });

  test('reloj de Amazon adelantado 2 min: decide con el reloj local', () => {
    // triggerTime de Amazon dice T0+12min, pero según esta PC faltan 10 min.
    const s1 = C.diffTimers(null, [timer({ triggerTime: T0 + 12 * MIN })], T0).snapshot;
    const r = C.diffTimers(s1, [], T0 + 10 * MIN + 20000);
    eq(types(r), ['timer.finished']);
  });

  test('en pausa Amazon manda triggerTime 0 → trigger_at null (no 1970)', () => {
    const r = C.diffTimers(null, [timer({ status: 'PAUSED', triggerTime: 0, remainingTime: 276908 })], T0);
    eq(r.events[0].timer.trigger_at, null);
  });

  test('pausa y reanudación', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const p = C.diffTimers(s1, [timer({ status: 'PAUSED', remainingTime: 7 * MIN, lastUpdatedDate: T0 + 3 * MIN })], T0 + 3 * MIN + 5000);
    eq(types(p), ['timer.paused']);
    const r = C.diffTimers(p.snapshot, [timer({ status: 'ON', remainingTime: 7 * MIN, triggerTime: T0 + 12 * MIN, lastUpdatedDate: T0 + 5 * MIN })], T0 + 5 * MIN + 5000);
    eq(types(r), ['timer.resumed']);
    if (p.events[0].event_id === r.events[0].event_id) throw new Error('event_id repetido');
  });

  test('pausado y desaparece → cancelled (aunque haya pasado la hora original)', () => {
    const s1 = C.diffTimers(null, [timer({ status: 'PAUSED' })], T0).snapshot;
    const r = C.diffTimers(s1, [], T0 + 20 * MIN);
    eq(types(r), ['timer.cancelled']);
  });

  test('"agrega 5 minutos" → updated con trigger_at', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const r = C.diffTimers(s1, [timer({ triggerTime: T0 + 15 * MIN, originalDurationInMillis: 15 * MIN, lastUpdatedDate: T0 + MIN })], T0 + MIN + 5000);
    eq(types(r), ['timer.updated']);
    eq(Object.keys(r.events[0].changes).sort(), ['duration_ms', 'trigger_at']);
  });

  test('id reutilizado con otro createdDate → cierra el viejo y crea el nuevo', () => {
    const s1 = C.diffTimers(null, [timer()], T0).snapshot;
    const r = C.diffTimers(s1, [timer({ createdDate: T0 + 12 * MIN, triggerTime: T0 + 22 * MIN })], T0 + 12 * MIN + 5000);
    eq(types(r), ['timer.finished', 'timer.created']);
  });

  test('event_id estable para el mismo timer y tipo', () => {
    const a = C.diffTimers(null, [timer()], T0 + 1000).events[0].event_id;
    const b = C.diffTimers(null, [timer()], T0 + 99000).events[0].event_id;
    eq(a, b);
  });

  test('sin triggerTime: se estima con remainingTime', () => {
    const t = C.normalizeTimer(timer({ triggerTime: null, remainingTime: 4 * MIN }), T0);
    eq(t.triggerAt, T0 + 4 * MIN);
  });

  test('etiqueta y nombre de dispositivo en el evento enriquecido', () => {
    const r = C.diffTimers(null, [timer({ timerLabel: 'pan' })], T0);
    const [e] = C.enrichEvents(r.events, { businessId: 'mi-negocio', agentId: 'ag1', deviceNames: { G0911W0000000001: 'Echo cocina' } });
    eq([e.timer.label, e.device.name, e.business_id, e.agent_id], ['pan', 'Echo cocina', 'mi-negocio', 'ag1']);
  });

  test('varios timers simultáneos en dos dispositivos', () => {
    const a = timer({ id: 'T-A-1', deviceSerialNumber: 'A' });
    const b = timer({ id: 'T-B-1', deviceSerialNumber: 'B', createdDate: T0 + 1000, triggerTime: T0 + 5 * MIN, remainingTime: 5 * MIN - 2000 });
    const s1 = C.diffTimers(null, [a, b], T0 + 2000).snapshot;
    const r = C.diffTimers(s1, [a], T0 + 6 * MIN);
    eq(types(r), ['timer.finished']);
    eq(r.events[0].timer.notification_id, 'T-B-1');
    eq(Object.keys(r.snapshot.timers), ['T-A-1']);
  });

  // ---------- listas (carta del día) ----------
  const LIST = { id: 'L1', name: 'stock' };
  const item = (id, name, status, version, extra) => ({ itemId: id, itemName: name, itemStatus: status, version, ...extra });

  test('lista: primera lectura no genera eventos (sin avalancha)', () => {
    const r = C.diffList(null, [item('a', 'Cuchareable Oreo', 'ACTIVE', 1)], T0, LIST);
    eq(r.events.length, 0);
    eq(Object.keys(r.snapshot.items), ['a']);
  });

  test('lista: marcar como completado → stock.agotado', () => {
    const s = C.diffList(null, [item('a', 'Cuchareable Oreo', 'ACTIVE', 1)], T0, LIST).snapshot;
    const r = C.diffList(s, [item('a', 'Cuchareable Oreo', 'COMPLETE', 2)], T0 + MIN, LIST);
    eq(types(r), ['stock.agotado']);
    eq([r.events[0].item.name, r.events[0].inference], ['Cuchareable Oreo', 'window']);
    eq(r.events[0].event_id, 'L1:a:stock.agotado:2');
  });

  test('lista: desmarcar → stock.repuesto; con hora de Amazon → exact', () => {
    const s = C.diffList(null, [item('a', 'Galletón Red Velvet', 'COMPLETE', 2)], T0, LIST).snapshot;
    const r = C.diffList(s, [item('a', 'Galletón Red Velvet', 'ACTIVE', 3, { updatedDateTime: new Date(T0 + 30000).toISOString() })], T0 + MIN, LIST);
    eq(types(r), ['stock.repuesto']);
    eq([r.events[0].inference, r.events[0].occurred_at], ['exact', new Date(T0 + 30000).toISOString()]);
  });

  test('lista: campos reales de la API v2 (updateAt en ms) → exact', () => {
    const s = C.diffList(null, [item('a', 'uchariable de oreo', 'ACTIVE', 1, { createAt: T0, updateAt: T0 })], T0, LIST).snapshot;
    const r = C.diffList(s, [item('a', 'uchariable de oreo', 'COMPLETE', 2, { createAt: T0, updateAt: T0 + 42000 })], T0 + MIN, LIST);
    eq([r.events[0].type, r.events[0].inference, r.events[0].occurred_at], ['stock.agotado', 'exact', new Date(T0 + 42000).toISOString()]);
  });

  test('lista: agregado, renombrado y retirado', () => {
    const s = C.diffList(null, [item('a', 'Profiterol', 'ACTIVE', 1), item('b', 'Galletón Choco Chips', 'ACTIVE', 1)], T0, LIST).snapshot;
    const r = C.diffList(s, [item('a', 'Profiteroles', 'ACTIVE', 2), item('c', 'Cuchareable Alfajor', 'ACTIVE', 1)], T0 + MIN, LIST);
    eq(types(r).sort(), ['stock.agregado', 'stock.renombrado', 'stock.retirado']);
  });

  test('lista: la misma foto dos veces → sin eventos', () => {
    const s = C.diffList(null, [item('a', 'Profiteroles', 'COMPLETE', 4)], T0, LIST).snapshot;
    eq(C.diffList(s, [item('a', 'Profiteroles', 'COMPLETE', 4)], T0 + MIN, LIST).events.length, 0);
  });

  test('lista: findList ignora mayúsculas y tildes', () => {
    const lists = [{ listId: 'S', listType: 'SHOP' }, { listId: 'X', listType: 'CUSTOM', listName: 'Stock' }];
    eq(C.findList(lists, 'stock'), { id: 'X', name: 'Stock', type: 'CUSTOM' });
    eq(C.findList([{ listId: 'Y', listType: 'CUSTOM', listName: 'Carta del Día' }], 'carta del dia').id, 'Y');
    eq(C.findList(lists, 'otra'), null);
  });

  function run() {
    const results = tests.map((t) => {
      try { t.fn(); return { name: t.name, ok: true }; }
      catch (e) { return { name: t.name, ok: false, error: e.message }; }
    });
    const passed = results.filter((r) => r.ok).length;
    return { passed, total: results.length, results };
  }

  root.AlexaTimersTests = { run };
  if (typeof module === 'object' && module.exports) module.exports = { run };
})(typeof self !== 'undefined' ? self : globalThis);
