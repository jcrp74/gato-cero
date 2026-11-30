const DEFAULTS = {
  enabled: true, endpointUrl: '', token: '', businessId: '', amazonPage: 'amazon.com',
  locale: 'es-US', pollSeconds: 30, spoofOrigin: true, cachedNotifications: true,
  stockListName: 'stock', calibrationListName: 'calibracion',
};
const form = document.getElementById('f');
const msg = document.getElementById('msg');

(async () => {
  const { config } = await chrome.storage.local.get('config');
  const c = { ...DEFAULTS, ...(config || {}) };
  for (const [k, v] of Object.entries(c)) {
    const el = form.elements[k];
    if (!el) continue;
    if (el.type === 'checkbox') el.checked = !!v; else el.value = v;
  }
})();

form.addEventListener('submit', async (ev) => {
  ev.preventDefault();
  const c = {};
  for (const k of Object.keys(DEFAULTS)) {
    const el = form.elements[k];
    c[k] = el.type === 'checkbox' ? el.checked : el.type === 'number' ? Number(el.value) : el.value.trim();
  }
  c.pollSeconds = Math.max(30, c.pollSeconds || 30);
  c.amazonPage = (c.amazonPage || 'amazon.com').replace(/^https?:\/\//, '').replace(/^(www|alexa)\./, '');
  if (c.endpointUrl) {
    // Permiso para que el service worker pueda enviar al endpoint sin depender de CORS.
    const origin = new URL(c.endpointUrl).origin + '/*';
    const granted = await chrome.permissions.request({ origins: [origin] });
    if (!granted) { msg.textContent = 'Sin permiso para el endpoint: los envíos dependerán de CORS.'; }
  }
  await chrome.storage.local.set({ config: c });
  msg.textContent = 'Guardado. El lector se reprogramó.';
});
