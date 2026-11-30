/*
 * gato-bridge.js — Puente Chrome Native Messaging hacia Gato Cero.
 *
 * UMD clásico (igual que core.js): funciona como script clásico en el
 * service worker y como módulo CommonJS en Node (pruebas).
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  root.AlexaGatoBridge = api;
})(typeof self !== 'undefined' ? self : globalThis, function () {
  'use strict';

  const HOST_NAME = 'pe.visorperu.gato_cero';
  const SCHEMA = 'gato-heartbeat-v1';

  const SENSITIVE = new Set([
    'cookie', 'csrf', 'token', 'auth', 'session', 'customer', 'email', 'phone',
  ]);

  function isSensitive(key) {
    const k = String(key).toLowerCase();
    for (const s of SENSITIVE) {
      if (k.includes(s)) return true;
    }
    return false;
  }

  function sanitizeShape(sample, depth, count) {
    depth = depth || 0;
    count = count || 0;
    if (depth > 5 || count > 25) return ':redacted';
    if (sample === null || sample === undefined) return 'null';
    const t = typeof sample;
    if (t === 'string') return 'string';
    if (t === 'number') return 'number';
    if (t === 'boolean') return 'boolean';
    if (Array.isArray(sample)) return 'array';
    if (t === 'object') {
      const keys = Object.keys(sample);
      if (keys.length === 0) return 'object';
      const out = {};
      let n = 0;
      for (const k of keys) {
        if (n >= 25) break;
        if (isSensitive(k)) {
          out[k] = ':redacted';
        } else {
          out[k] = sanitizeShape(sample[k], depth + 1, n + 1);
        }
        n++;
      }
      return out;
    }
    return t;
  }

  function classifyPollOutcome(opts) {
    const { pollOk, error, rawNotifications } = opts;
    if (pollOk && Array.isArray(rawNotifications)) {
      return { status: 'ok', needsCaptureRot: false, errorCode: '' };
    }
    if (
      (rawNotifications !== null && rawNotifications !== undefined && !Array.isArray(rawNotifications)) ||
      (error && error.kind === 'parse')
    ) {
      return { status: 'capture_rot', needsCaptureRot: true, errorCode: 'CAPTURE_ROT' };
    }
    if (!pollOk && error && error.kind === 'auth') {
      return { status: 'auth_wall', needsCaptureRot: false, errorCode: 'AUTH_WALL' };
    }
    return { status: 'transient', needsCaptureRot: false, errorCode: (error && error.kind) || 'network' };
  }

  function buildHeartbeatFrame(opts) {
    const {
      extensionId, extensionVersion, profileHint,
      status, errorCode, detail, lastOkAtMs, nowMs,
    } = opts;
    return {
      schema: SCHEMA,
      ts: new Date(nowMs || Date.now()).toISOString(),
      extension_id: extensionId || 'njnilegieoakpmdaeedcplhnniamphbo',
      extension_version: extensionVersion || '0.4.0',
      profile_hint: profileHint || 'Default',
      apps: [{
        app_id: 'alexa',
        enabled: true,
        status: status,
        last_ok_ts: lastOkAtMs ? new Date(lastOkAtMs).toISOString() : '',
        tab_open: true,
        needs_login: status === 'auth_wall',
        error_code: errorCode || '',
        selector_version: 'alexa-v0.4',
        detail: String(detail || '').slice(0, 120),
      }],
    };
  }

  function buildCaptureRotEnvelope(opts) {
    const { extensionVersion, urlPath, sample } = opts;
    return {
      event: 'capture_rot',
      payload: {
        app_id: 'alexa',
        url_path: urlPath || '/api/notifications',
        capture_shape: sanitizeShape(sample || {}),
        extension_version: extensionVersion || '0.4.0',
      },
    };
  }

  async function reportPoll(opts) {
    opts = opts || {};
    const outcome = classifyPollOutcome(opts);
    if (outcome.status === 'transient') {
      return { sent: false, reason: 'transient', outcome };
    }

    const send = opts.sendNative || async function (host, msg) {
      if (typeof chrome === 'undefined' || !chrome.runtime || !chrome.runtime.sendNativeMessage) {
        throw new Error('sendNativeMessage unavailable');
      }
      return chrome.runtime.sendNativeMessage(host, msg);
    };

    try {
      if (outcome.needsCaptureRot) {
        await send(HOST_NAME, buildCaptureRotEnvelope({
          extensionVersion: opts.extensionVersion,
          urlPath: opts.urlPath,
          sample: opts.rawNotifications,
        }));
      }

      await send(HOST_NAME, buildHeartbeatFrame({
        extensionId: opts.extensionId,
        extensionVersion: opts.extensionVersion,
        profileHint: opts.profileHint,
        status: outcome.status,
        errorCode: outcome.errorCode,
        detail: opts.detail,
        lastOkAtMs: opts.lastOkAtMs,
        nowMs: opts.nowMs,
      }));

      return { sent: true, outcome };
    } catch (err) {
      return { sent: false, error: String((err && err.message) || err), outcome };
    }
  }

  return {
    HOST_NAME,
    SCHEMA,
    sanitizeShape,
    classifyPollOutcome,
    buildHeartbeatFrame,
    buildCaptureRotEnvelope,
    reportPoll,
  };
});
