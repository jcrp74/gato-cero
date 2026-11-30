/*
 * alexa-client.js — Cliente mínimo de la API interna (no oficial) de Alexa.
 *
 * Usa la sesión de Amazon que ya está iniciada en este perfil de Chrome
 * (fetch con credentials: 'include'). Nunca lee ni guarda contraseñas.
 * El token CSRF se lee de la cookie "csrf" y solo vive en memoria.
 *
 * Referencias (ver docs/INVESTIGACION.md): alexapy (alexaapi.py),
 * alexa-remote / alexa-cookie (Apollon77).
 */
(function (root) {
  'use strict';

  // Rutas que, al visitarlas con la sesión iniciada, hacen que Amazon setee la cookie csrf
  // (mismo orden que alexa-cookie: getCSRFFromCookies).
  const CSRF_PATHS = [
    '/api/language',
    '/spa/index.html',
    '/api/devices-v2/device?cached=false',
    '/templates/oobe/d-device-pick.handlebars',
    '/api/strings',
  ];
  const TTS_MAX_CHARS = 250;

  class AlexaError extends Error {
    constructor(kind, message, status) {
      super(message);
      this.name = 'AlexaError';
      this.kind = kind; // auth | rate | http | network | parse
      this.status = status || null;
    }
  }

  class AlexaClient {
    /**
     * @param {object} opts
     * @param {string} [opts.amazonPage='amazon.com']  dominio del marketplace de la cuenta
     * @param {string} [opts.locale='es-US']           locale para TTS
     * @param {string} [opts.acceptLanguage]
     * @param {(url:string, name:string)=>Promise<string|null>} opts.getCookie  lector de cookies (chrome.cookies)
     * @param {typeof fetch} [opts.fetchImpl]
     */
    constructor(opts) {
      this.amazonPage = opts.amazonPage || 'amazon.com';
      this.locale = opts.locale || 'es-US';
      this.acceptLanguage = opts.acceptLanguage || 'es-US,es;q=0.9,en;q=0.5';
      this.getCookie = opts.getCookie;
      this.fetchImpl = opts.fetchImpl || ((...a) => fetch(...a));
      this.baseUrl = null;
      this.csrf = null;
      this.bytesIn = 0; // bytes recibidos por este cliente (métrica de peso)
      this.requests = 0;
    }

    get bootstrapUrl() {
      return `https://alexa.${this.amazonPage}`;
    }

    async _fetch(url, init) {
      try {
        return await this.fetchImpl(url, { credentials: 'include', cache: 'no-store', redirect: 'follow', ...init });
      } catch (e) {
        throw new AlexaError('network', `Fallo de red hacia ${new URL(url).host}: ${e.message}`);
      }
    }

    /** Descubre el host real de la API (websiteApiUrl), como hacen alexapy y alexa-remote. */
    async ensureBase() {
      if (this.baseUrl) return this.baseUrl;
      try {
        const r = await this._fetch(`${this.bootstrapUrl}/api/endpoints`, { headers: { Accept: 'application/json' } });
        if (r.ok) {
          const j = await r.json();
          if (j && j.websiteApiUrl) this.baseUrl = String(j.websiteApiUrl).replace(/\/+$/, '');
        }
      } catch (_) {
        /* se usa el host por defecto */
      }
      if (!this.baseUrl) this.baseUrl = this.bootstrapUrl;
      return this.baseUrl;
    }

    async ensureCsrf(force) {
      if (this.csrf && !force) return this.csrf;
      const base = await this.ensureBase();
      this.csrf = await this.getCookie(base, 'csrf');
      if (this.csrf) return this.csrf;
      for (const path of CSRF_PATHS) {
        await this._fetch(base + path, { headers: { Accept: '*/*', 'Accept-Language': this.acceptLanguage } }).catch(() => null);
        this.csrf = await this.getCookie(base, 'csrf');
        if (this.csrf) return this.csrf;
      }
      throw new AlexaError('auth', 'No se obtuvo la cookie csrf: la sesión de Amazon no está iniciada en este perfil o no sirve para la API de Alexa.');
    }

    async request(path, { method = 'GET', body, retryAuth = true } = {}) {
      const base = await this.ensureBase();
      const csrf = await this.ensureCsrf();
      const headers = {
        Accept: 'application/json; charset=utf-8',
        'Accept-Language': this.acceptLanguage,
        csrf,
      };
      if (body !== undefined) headers['Content-Type'] = 'application/json; charset=utf-8';
      const r = await this._fetch(base + path, {
        method,
        headers,
        body: body !== undefined ? JSON.stringify(body) : undefined,
      });
      const text = await r.text();
      this.requests += 1;
      this.bytesIn += text.length;
      if (r.status === 401 || r.status === 403) {
        if (retryAuth) {
          await this.ensureCsrf(true).catch(() => null);
          return this.request(path, { method, body, retryAuth: false });
        }
        throw new AlexaError('auth', `Amazon respondió ${r.status} en ${path}: sesión vencida o rechazada.`, r.status);
      }
      if ((r.status === 400 || r.status === 429 || r.status === 503) && /rate exceeded|throttl|too many requests/i.test(text)) {
        throw new AlexaError('rate', `Amazon limitó la frecuencia (${r.status}) en ${path}.`, r.status);
      }
      if (!r.ok) {
        throw new AlexaError('http', `Amazon respondió ${r.status} en ${path}: ${text.slice(0, 200)}`, r.status);
      }
      // Si nos redirigió a la página de login, llega HTML con 200.
      if (/^\s*</.test(text)) {
        throw new AlexaError('auth', `Amazon devolvió HTML en ${path} (probablemente la página de inicio de sesión).`, r.status);
      }
      if (!text) return null;
      try {
        return JSON.parse(text);
      } catch (e) {
        throw new AlexaError('parse', `Respuesta no JSON en ${path}.`, r.status);
      }
    }

    /** Lista cruda de alarmas, recordatorios y timers. */
    async getNotifications({ cached = true } = {}) {
      const j = await this.request(`/api/notifications?cached=${cached ? 'true' : 'false'}&_=${Date.now()}`);
      return (j && Array.isArray(j.notifications) && j.notifications) || [];
    }

    async getDevices() {
      const j = await this.request(`/api/devices-v2/device?cached=true&_=${Date.now()}`);
      return (j && Array.isArray(j.devices) && j.devices) || [];
    }

    _sequence(type, device, payload) {
      return {
        behaviorId: 'PREVIEW',
        status: 'ENABLED',
        sequenceJson: JSON.stringify({
          '@type': 'com.amazon.alexa.behaviors.model.Sequence',
          startNode: {
            '@type': 'com.amazon.alexa.behaviors.model.OpaquePayloadOperationNode',
            type,
            operationPayload: {
              deviceType: device.deviceType,
              deviceSerialNumber: device.serialNumber,
              customerId: device.deviceOwnerCustomerId,
              locale: this.locale,
              ...payload,
            },
          },
        }),
      };
    }

    // ---------------- LISTAS ----------------
    // Desde jul 2024 las listas ya no viven en alexa.amazon.com/api/namedLists sino en
    // www.amazon.<mkt>/alexashoppinglists/api/v2 (ruta usada por pyalexatodo / Home Assistant 2026.7).
    // Usa la misma sesión de amazon.com del navegador. Si Amazon exige token anti-CSRF,
    // se toma de la página web de listas (sin mostrarlo nunca).

    get listsBaseUrl() {
      return `https://www.${this.amazonPage}/alexashoppinglists/api/v2`;
    }

    async _loadListsCsrf() {
      this.listsCsrfTried = true;
      try {
        const r = await this._fetch(`https://www.${this.amazonPage}/alexaquantum/sp/alexaShoppingList`, { headers: { Accept: 'text/html' } });
        const html = await r.text();
        const m =
          html.match(/name=["']anti-csrftoken-a2z["'][^>]*content=["']([^"']+)["']/i) ||
          html.match(/content=["']([^"']+)["'][^>]*name=["']anti-csrftoken-a2z["']/i) ||
          html.match(/["']anti-csrftoken-a2z["']\s*:\s*["']([^"']+)["']/i) ||
          html.match(/["']csrfToken["']\s*:\s*["']([^"']+)["']/i);
        this.listsCsrf = m ? m[1] : null;
      } catch (_) {
        this.listsCsrf = null;
      }
      return !!this.listsCsrf;
    }

    async listsRequest(path, { method = 'POST', body = {} } = {}) {
      const send = async () => {
        const headers = {
          Accept: 'application/json',
          'Content-Type': 'application/json',
          'Accept-Language': this.acceptLanguage,
        };
        if (this.listsCsrf) headers['anti-csrftoken-a2z'] = this.listsCsrf;
        const r = await this._fetch(this.listsBaseUrl + path, { method, headers, body: method === 'GET' ? undefined : JSON.stringify(body) });
        const text = await r.text();
        this.requests += 1;
        this.bytesIn += text.length;
        return { r, text };
      };
      let { r, text } = await send();
      if ((r.status === 401 || r.status === 403) && !this.listsCsrfTried && (await this._loadListsCsrf())) {
        ({ r, text } = await send());
      }
      this.listsAuthMode = this.listsCsrf ? 'sesión + token anti-CSRF' : 'solo sesión';
      if (r.status === 401 || r.status === 403) throw new AlexaError('auth', `Listas: Amazon respondió ${r.status} (${this.listsAuthMode}).`, r.status);
      if (r.status === 429 || /rate exceeded|throttl/i.test(text)) throw new AlexaError('rate', `Listas: Amazon limitó la frecuencia (${r.status}).`, r.status);
      if (!r.ok) throw new AlexaError('http', `Listas: Amazon respondió ${r.status}: ${text.slice(0, 200)}`, r.status);
      if (/^\s*</.test(text)) throw new AlexaError('auth', 'Listas: Amazon devolvió HTML (probablemente la página de inicio de sesión).', r.status);
      try { return text ? JSON.parse(text) : null; } catch (_) { throw new AlexaError('parse', 'Listas: respuesta no JSON.', r.status); }
    }

    /** Todas las listas: compras (SHOP), tareas (TODO) y personalizadas (CUSTOM). */
    async getLists() {
      const j = await this.listsRequest('/lists/fetch');
      return (j && (j.listInfoList || j.lists)) || [];
    }

    /** Artículos de una lista (pagina de a 100, tope 10 páginas). */
    async getListItems(listId) {
      const items = [];
      let nextToken = null;
      for (let page = 0; page < 10; page++) {
        const j = await this.listsRequest(`/lists/${encodeURIComponent(listId)}/items/fetch?limit=100`, { body: nextToken ? { nextToken } : {} });
        items.push(...((j && (j.itemInfoList || j.items)) || []));
        nextToken = j && j.nextToken;
        if (!nextToken) break;
      }
      return items;
    }

    /** Agrega un artículo a una lista (escritura: base de la carga diaria de la carta). */
    async addListItem(listId, name) {
      const itemName = String(name || '').trim().slice(0, 256);
      if (!itemName) throw new AlexaError('http', 'Nombre vacío.');
      return this.listsRequest(`/lists/${encodeURIComponent(listId)}/items`, {
        body: { items: [{ itemType: 'KEYWORD', itemName }] },
      });
    }

    /** Marca (COMPLETE) o desmarca (ACTIVE) un artículo. `version` es la actual del artículo. */
    async setListItemStatus(listId, itemId, version, status) {
      return this.listsRequest(`/lists/${encodeURIComponent(listId)}/items/${encodeURIComponent(itemId)}?version=${Number(version)}`, {
        method: 'PUT',
        body: { itemAttributesToUpdate: [{ type: 'itemStatus', value: status === 'COMPLETE' ? 'COMPLETE' : 'ACTIVE' }], itemAttributesToRemove: [] },
      });
    }

    /** Borra un artículo de la lista. */
    async deleteListItem(listId, itemId, version) {
      return this.listsRequest(`/lists/${encodeURIComponent(listId)}/items/${encodeURIComponent(itemId)}?version=${Number(version)}`, {
        method: 'DELETE',
        body: {},
      });
    }

    /** TTS nativo: el Echo dice el texto (sin "ding" previo). */
    async speak(device, text) {
      const t = String(text || '').trim().slice(0, TTS_MAX_CHARS);
      if (!t) throw new AlexaError('http', 'Texto vacío.');
      return this.request('/api/behaviors/preview', {
        method: 'POST',
        body: this._sequence('Alexa.Speak', device, { textToSpeak: t, skillId: 'amzn1.ask.1p.saysomething' }),
      });
    }

    /** Anuncio: suena el tono de anuncio y luego el texto. */
    async announce(device, text, title) {
      const t = String(text || '').trim().slice(0, TTS_MAX_CHARS);
      if (!t) throw new AlexaError('http', 'Texto vacío.');
      return this.request('/api/behaviors/preview', {
        method: 'POST',
        body: this._sequence('AlexaAnnouncement', device, {
          expireAfter: 'PT5S',
          skillId: 'amzn1.ask.1p.routines.messaging',
          content: [{
            locale: this.locale,
            display: { title: title || 'Aviso', body: t },
            speak: { type: 'text', value: t },
          }],
          target: { customerId: device.deviceOwnerCustomerId, devices: [{ deviceSerialNumber: device.serialNumber, deviceTypeId: device.deviceType }] },
        }),
      });
    }
  }

  root.AlexaClient = AlexaClient;
  root.AlexaError = AlexaError;
})(typeof self !== 'undefined' ? self : globalThis);
