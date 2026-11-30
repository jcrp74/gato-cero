/* Popup del Puente Alexa: "Funciones" (uso diario) y "Diagnósticos" (colapsables). */
const $ = (id) => document.getElementById(id);
const send = (msg) => chrome.runtime.sendMessage(msg);
// Los mensajes pueden traer texto de respuestas de Amazon: siempre escapar o usar textContent.
const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const fmt = (v) => (typeof v === 'string' ? v : JSON.stringify(v, null, 2));

// Lo que copia cada botón "Copiar".
const copyData = { chequeo: null, bandeja: null, estado: null };
let lastStatus = null;

// ---------- utilidades ----------

function toast(text) {
  const t = $('toast');
  t.textContent = text;
  t.hidden = false;
  clearTimeout(toast._t);
  toast._t = setTimeout(() => { t.hidden = true; }, 1800);
}

function ago(ms) {
  if (!ms) return 'nunca';
  const s = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return `hace ${s} s`;
  if (s < 3600) return `hace ${Math.round(s / 60)} min`;
  return `hace ${Math.round(s / 3600)} h`;
}

function clock(ms) {
  const s = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

function kb(bytes) {
  return bytes < 1024 ? `${bytes} B` : bytes < 1048576 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1048576).toFixed(2)} MB`;
}

async function call(msg) {
  const r = await send(msg);
  if (r && !r.ok && /Comando desconocido/.test(r.error || '')) {
    // El popup se actualizó pero el service worker sigue corriendo la versión anterior.
    throw new Error('El puente necesita recargarse: abre chrome://extensions y pulsa la flecha circular de "Puente Alexa – Timers".');
  }
  if (!r || !r.ok) throw new Error((r && r.error) || 'Sin respuesta del service worker');
  return r.result;
}

// ---------- secciones plegables: recordar cuáles quedaron abiertas ----------

for (const d of document.querySelectorAll('details[data-key]')) {
  try { d.open = localStorage.getItem('open:' + d.dataset.key) === '1'; } catch (_) {}
  d.addEventListener('toggle', () => {
    try { localStorage.setItem('open:' + d.dataset.key, d.open ? '1' : '0'); } catch (_) {}
    if (d.open && d.dataset.key === 'bandeja') refreshOutbox();
  });
}

// ---------- FUNCIONES ----------

async function refreshStatus() {
  let s;
  try { s = await call({ cmd: 'getStatus' }); } catch (e) { $('summary').textContent = e.message; return; }
  lastStatus = s;
  const st = s.state;
  $('version').textContent = 'v' + s.version;

  const pill = $('pill');
  const kind = !s.enabled ? ['Apagado', 'off'] : st.sessionStatus === 'ok' ? ['Conectado', 'ok'] : st.sessionStatus === 'expired' ? ['Sesión vencida', 'bad'] : ['Sin datos', 'off'];
  pill.textContent = kind[0];
  pill.className = 'pill ' + kind[1];

  const nube = !s.endpointConfigured
    ? 'nube sin configurar'
    : st.lastFlush && st.lastFlush.error ? 'nube con error' : 'nube OK';
  $('summary').textContent = `Última lectura ${ago(st.lastOkAt)} · cada ${s.pollSeconds} s · ${s.pending} por enviar (${nube})`;

  const alert = $('alert');
  const problems = [];
  if (st.sessionStatus === 'expired') problems.push('La sesión de Amazon venció: vuelve a iniciar sesión en amazon.com en este perfil de Chrome.');
  else if (st.lastError) problems.push(`Último error: ${st.lastError.message}`);
  if (st.lastFlush && st.lastFlush.error && s.endpointConfigured) problems.push(`Envío a la nube: ${st.lastFlush.error}`);
  alert.textContent = problems.join(' ');
  alert.hidden = !problems.length;

  $('bandejaBadge').textContent = `(${s.pending})`;
  renderActive();
  renderStock();
  renderListPanel();
  renderEstado();
}

function renderActive() {
  const ul = $('active');
  const st = lastStatus && lastStatus.state;
  const timers = st && st.snapshot ? Object.values(st.snapshot.timers) : [];
  $('activeCount').textContent = timers.length ? `${timers.length}` : '';
  ul.innerHTML = '';
  if (!timers.length) { ul.innerHTML = '<li class="muted">Ningún timer corriendo.</li>'; return; }
  timers.sort((a, b) => (a.localEndAt || Infinity) - (b.localEndAt || Infinity));
  for (const t of timers) {
    const li = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'tname';
    name.textContent = t.label || 'Sin nombre';
    const meta = document.createElement('span');
    meta.className = 'muted small';
    meta.textContent = (st.deviceNames && st.deviceNames[t.deviceSerial]) || t.deviceSerial || '';
    const left = document.createElement('span');
    left.className = 'tleft';
    if (t.status === 'PAUSED') left.textContent = `⏸ ${clock(t.remainingMs || 0)}`;
    else if (t.localEndAt) left.dataset.end = t.localEndAt;
    li.append(name, meta, left);
    ul.appendChild(li);
  }
  tickCountdown();
}

function renderStock() {
  const ul = $('stock');
  const st = lastStatus && lastStatus.state;
  const snap = st && st.listSnapshot;
  ul.innerHTML = '';
  if (st && st.listError) {
    const li = document.createElement('li');
    li.className = 'bad small';
    li.textContent = st.listError.message;
    ul.appendChild(li);
    $('stockCount').textContent = '';
    return;
  }
  if (!snap) { ul.innerHTML = '<li class="muted">Aún sin leer (se lee cada minuto).</li>'; return; }
  $('stockName').textContent = `· lista "${snap.listName}"`;
  const items = Object.values(snap.items);
  const soldOut = items.filter((i) => i.status === 'COMPLETE');
  $('stockCount').textContent = `${items.length - soldOut.length} disponibles · ${soldOut.length} agotados`;
  if (!items.length) { ul.innerHTML = '<li class="muted">La lista está vacía.</li>'; return; }
  // Primero los agotados (lo que importa saber), luego los disponibles.
  for (const it of [...soldOut, ...items.filter((i) => i.status !== 'COMPLETE')]) {
    const li = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'tname';
    name.textContent = it.name;
    const mark = document.createElement('span');
    mark.className = it.status === 'COMPLETE' ? 'bad small' : 'ok small';
    mark.textContent = it.status === 'COMPLETE' ? 'agotado' : 'disponible';
    li.append(name, document.createElement('span'), mark);
    ul.appendChild(li);
  }
}

function tickCountdown() {
  for (const el of document.querySelectorAll('.tleft[data-end]')) {
    const left = Number(el.dataset.end) - Date.now();
    el.textContent = left > 0 ? clock(left) : '¡sonando!';
  }
}

$('poll').addEventListener('click', async () => {
  $('poll').disabled = true;
  try {
    const r = await call({ cmd: 'pollNow' });
    toast(r.skipped ? `Omitido: ${r.skipped}` : r.events ? `${r.events} evento(s) nuevo(s)` : 'Sin cambios');
  } catch (e) { toast(e.message); }
  $('poll').disabled = false;
  refreshStatus();
  if (document.querySelector('details[data-key="bandeja"]').open) refreshOutbox();
});

$('opts').addEventListener('click', () => chrome.runtime.openOptionsPage());

// ---------- DIAGNÓSTICO: chequeo de conexión ----------

$('diag').addEventListener('click', async () => {
  $('diag').disabled = true;
  $('steps').innerHTML = '<p class="muted small">Ejecutando…</p>';
  let r;
  try { r = await call({ cmd: 'diagnose' }); } catch (e) {
    $('steps').innerHTML = `<p class="bad">${esc(e.message)}</p>`;
    $('diag').disabled = false;
    return;
  }
  $('diag').disabled = false;
  copyData.chequeo = r;
  const okCount = r.steps.filter((s) => s.ok).length;
  $('chequeoBadge').textContent = `(${okCount}/${r.steps.length} OK)`;
  const box = $('steps');
  box.innerHTML = '';
  for (const s of r.steps) {
    // Cada paso es su propia mini sección plegable, con su botón de copiar.
    const d = document.createElement('details');
    d.className = 'step';
    d.open = !s.ok;
    const sum = document.createElement('summary');
    sum.innerHTML = `<b class="${s.ok ? 'ok' : 'bad'}">${s.ok ? '✔' : '✘'}</b> ${esc(s.name)} <span class="muted small">${s.ms} ms</span>`;
    const body = document.createElement('div');
    body.className = 'body';
    const btn = document.createElement('button');
    btn.className = 'small-btn secondary';
    btn.textContent = 'Copiar';
    btn.addEventListener('click', () => copy(`${s.name}\n${fmt(s.detail)}`));
    const pre = document.createElement('pre');
    pre.textContent = fmt(s.detail);
    body.append(btn, pre);
    d.append(sum, body);
    box.appendChild(d);
  }
  fillDevices(r.devices || []);
});

// ---------- DIAGNÓSTICO: bandeja ----------

async function refreshOutbox() {
  try {
    const box = await call({ cmd: 'getOutbox' });
    copyData.bandeja = box;
    $('bandejaBadge').textContent = `(${box.length})`;
    $('outbox').textContent = box.length ? fmt(box.slice(-20).reverse()) : 'Vacía.';
  } catch (e) { $('outbox').textContent = e.message; }
}

// "Vaciar" pide un segundo clic para confirmar (evita borrar por accidente).
let clearArmed = null;
$('clear').addEventListener('click', async () => {
  const b = $('clear');
  if (!clearArmed) {
    b.textContent = '¿Seguro? Clic otra vez';
    clearArmed = setTimeout(() => { clearArmed = null; b.textContent = 'Vaciar'; }, 4000);
    return;
  }
  clearTimeout(clearArmed);
  clearArmed = null;
  b.textContent = 'Vaciar';
  try {
    const r = await call({ cmd: 'clearOutbox' });
    toast(`Bandeja vaciada (${r.removed} eventos)`);
  } catch (e) { toast(e.message); }
  refreshOutbox();
  refreshStatus();
});

// ---------- DIAGNÓSTICO: estado interno y consumo ----------

function renderEstado() {
  if (!lastStatus) return;
  const st = lastStatus.state;
  const m = st.metrics || {};
  copyData.estado = { version: lastStatus.version, storageBytes: lastStatus.storageBytes, ...st };
  const perDay = (m.avgBytes || 0) * (86400 / lastStatus.pollSeconds);
  const rows = [
    ['Consultas hoy', m.pollsToday != null ? `${m.pollsToday} (${m.errorsToday || 0} con error)` : '—'],
    ['Tiempo por consulta', m.avgPollMs != null ? `${m.avgPollMs} ms promedio · última ${m.lastPollMs} ms` : '—'],
    ['Descarga por consulta', m.avgBytes != null ? kb(m.avgBytes) : '—'],
    ['Descargado hoy', m.bytesToday != null ? kb(m.bytesToday) : '—'],
    ['Proyección 24 h', m.avgBytes != null ? kb(perDay) : '—'],
    ['Almacenamiento local', kb(lastStatus.storageBytes || 0)],
  ];
  $('metrics').innerHTML = rows.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('');
  $('state').textContent = fmt(copyData.estado);
}

// ---------- DIAGNÓSTICO: escritura en la lista ----------

$('addItem').addEventListener('click', async () => {
  const name = $('listItem').value.trim();
  if (!name) return;
  $('addItem').disabled = true;
  $('listmsg').textContent = 'Agregando…';
  try {
    const r = await call({ cmd: 'addListItem', name });
    $('listmsg').textContent = `Agregado "${r.added}" a la lista "${r.list}" (${r.auth}).`;
    await call({ cmd: 'pollNow' });
    refreshStatus();
  } catch (e) { $('listmsg').textContent = e.message; }
  $('addItem').disabled = false;
});

async function listAction(action, itemId, label) {
  $('listmsg').textContent = 'Aplicando…';
  try {
    const r = await call({ cmd: 'listItemAction', action, itemId });
    $('listmsg').textContent = `${label}: ${r.done} artículo(s).`;
  } catch (e) { $('listmsg').textContent = e.message; }
  refreshStatus();
}

function renderListPanel() {
  const ul = $('listPanel');
  const snap = lastStatus && lastStatus.state && lastStatus.state.listSnapshot;
  ul.innerHTML = '';
  const items = snap ? Object.values(snap.items) : [];
  if (!items.length) { ul.innerHTML = '<li class="muted small">La lista está vacía (o aún no se leyó).</li>'; return; }
  for (const it of items) {
    const li = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'tname';
    name.textContent = it.name;
    const sold = it.status === 'COMPLETE';
    const toggle = document.createElement('button');
    toggle.className = 'small-btn secondary';
    toggle.textContent = sold ? 'Marcar disponible' : 'Marcar agotado';
    toggle.addEventListener('click', () => listAction(sold ? 'activate' : 'complete', it.id, sold ? 'Disponible' : 'Agotado'));
    const del = document.createElement('button');
    del.className = 'small-btn danger';
    del.textContent = 'Borrar';
    del.addEventListener('click', () => listAction('delete', it.id, 'Borrado'));
    if (sold) name.classList.add('bad');
    li.append(name, toggle, del);
    ul.appendChild(li);
  }
}

// "Borrar todos" pide un segundo clic para confirmar.
let clearListArmed = null;
$('clearList').addEventListener('click', () => {
  const b = $('clearList');
  if (!clearListArmed) {
    b.textContent = '¿Seguro? Clic otra vez';
    clearListArmed = setTimeout(() => { clearListArmed = null; b.textContent = 'Borrar todos'; }, 4000);
    return;
  }
  clearTimeout(clearListArmed);
  clearListArmed = null;
  b.textContent = 'Borrar todos';
  listAction('clearAll', null, 'Borrados');
});

// ---------- CONFIGURACIÓN: calibración de nombres para voz ----------

let calNames = [];
async function readCalibration() {
  $('calmsg').textContent = 'Leyendo…';
  try {
    const r = await call({ cmd: 'getCalibration' });
    calNames = r.items.map((i) => i.name);
    const ul = $('calList');
    ul.innerHTML = '';
    if (!r.items.length) ul.innerHTML = '<li class="muted small">La lista está vacía: dicta algunos productos.</li>';
    // Repetidos = Alexa escribió lo mismo en varios intentos (buena señal de nombre estable).
    const counts = calNames.reduce((m, n) => ((m[n.toLowerCase()] = (m[n.toLowerCase()] || 0) + 1), m), {});
    for (const it of r.items) {
      const li = document.createElement('li');
      const name = document.createElement('span');
      name.className = 'tname';
      name.textContent = it.name;
      const times = document.createElement('span');
      times.className = 'muted small';
      times.textContent = counts[it.name.toLowerCase()] > 1 ? `×${counts[it.name.toLowerCase()]}` : '';
      const at = document.createElement('span');
      at.className = 'muted small';
      at.textContent = it.at ? new Date(it.at).toLocaleTimeString() : '';
      li.append(name, times, at);
      ul.appendChild(li);
    }
    $('calmsg').textContent = `${r.items.length} nombre(s) en la lista "${r.list}".`;
  } catch (e) { $('calmsg').textContent = e.message; }
}

$('calRead').addEventListener('click', readCalibration);
$('calCopy').addEventListener('click', () => {
  if (!calNames.length) { toast('Primero pulsa "Leer calibración"'); return; }
  copy([...new Set(calNames)].join('\n'));
});
let calClearArmed = null;
$('calClear').addEventListener('click', async () => {
  const b = $('calClear');
  if (!calClearArmed) {
    b.textContent = '¿Seguro? Clic otra vez';
    calClearArmed = setTimeout(() => { calClearArmed = null; b.textContent = 'Vaciar calibración'; }, 4000);
    return;
  }
  clearTimeout(calClearArmed);
  calClearArmed = null;
  b.textContent = 'Vaciar calibración';
  try {
    const r = await call({ cmd: 'clearCalibration' });
    toast(`Calibración vaciada (${r.removed})`);
  } catch (e) { toast(e.message); }
  readCalibration();
});

// ---------- DIAGNÓSTICO: voz ----------

function fillDevices(devices) {
  const sel = $('device');
  sel.innerHTML = '';
  for (const d of devices) {
    if (!d.timers_capable) continue;
    const o = document.createElement('option');
    o.value = d.serial;
    o.textContent = `${d.name} (${d.family}${d.online ? '' : ', offline'})`;
    sel.appendChild(o);
  }
  if (!sel.options.length) sel.innerHTML = '<option value="">No hay dispositivos compatibles</option>';
  $('speak').disabled = $('announce').disabled = !sel.value;
}

$('loadDevices').addEventListener('click', async () => {
  $('ttsmsg').textContent = 'Cargando…';
  try {
    fillDevices(await call({ cmd: 'getDevices' }));
    $('ttsmsg').textContent = '';
  } catch (e) { $('ttsmsg').textContent = e.message; }
});

for (const mode of ['speak', 'announce']) {
  $(mode).addEventListener('click', async () => {
    $('ttsmsg').textContent = 'Enviando…';
    try {
      await call({ cmd: 'speak', mode, serial: $('device').value, text: $('text').value });
      $('ttsmsg').textContent = 'Enviado. ¿Habló el Echo?';
    } catch (e) { $('ttsmsg').textContent = e.message; }
  });
}

// ---------- copiar / refrescar genéricos ----------

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('¡Copiado!');
  } catch (_) {
    toast('No se pudo copiar');
  }
}

for (const b of document.querySelectorAll('[data-copy]')) {
  b.addEventListener('click', async () => {
    const key = b.dataset.copy;
    if (key === 'bandeja') await refreshOutbox();
    if (key === 'estado') await refreshStatus();
    const v = copyData[key];
    if (v == null) { toast(key === 'chequeo' ? 'Primero pulsa "Ejecutar"' : 'Nada que copiar'); return; }
    copy(fmt(v));
  });
}

for (const b of document.querySelectorAll('[data-refresh]')) {
  b.addEventListener('click', async () => {
    if (b.dataset.refresh === 'bandeja') await refreshOutbox();
    else await refreshStatus();
    toast('Actualizado');
  });
}

// ---------- arranque ----------

refreshStatus();
if (document.querySelector('details[data-key="bandeja"]').open) refreshOutbox();
setInterval(tickCountdown, 1000);
setInterval(refreshStatus, 5000);
