/**
 * Gato Cero — cliente de GitHub Issues (REST). Cero dependencias.
 *
 * Identidad preferida: GitHub App (GITHUB_APP_ID + GITHUB_APP_PRIVATE_KEY, opcional
 * GITHUB_APP_INSTALLATION_ID). Pide un token de una hora limitado a un repo y a "issues".
 * Alternativa para ensayos: GITHUB_TOKEN.
 */

export const API_VERSION = "2022-11-28";

export class GitHubError extends Error {
  constructor(status, method, path) {
    super(`GitHub ${method} ${path.split("?")[0]} -> ${status}`);
    this.status = status;
  }
}

const enc = new TextEncoder();

function b64url(bytes) {
  let bin = "";
  for (const b of new Uint8Array(bytes)) bin += String.fromCharCode(b);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function derElement(tag, body) {
  const len = [];
  if (body.length < 128) {
    len.push(body.length);
  } else {
    for (let n = body.length; n > 0; n >>= 8) len.unshift(n & 0xff);
    len.unshift(0x80 | len.length);
  }
  return Uint8Array.from([tag, ...len, ...body]);
}

/** GitHub entrega la llave en PKCS#1; WebCrypto exige PKCS#8. Acepta ambas. */
export function privateKeyToPkcs8(pem) {
  const text = String(pem).replace(/\\n/g, "\n");
  const b64 = text.replace(/-----[^-]+-----/g, "").replace(/\s+/g, "");
  const der = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  if (!text.includes("BEGIN RSA PRIVATE KEY")) return der;
  const version = [0x02, 0x01, 0x00];
  // AlgorithmIdentifier: rsaEncryption (1.2.840.113549.1.1.1) + NULL
  const algorithm = [0x30, 0x0d, 0x06, 0x09, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x01, 0x01, 0x05, 0x00];
  return derElement(0x30, [...version, ...algorithm, ...derElement(0x04, [...der])]);
}

export async function createAppJwt(appId, pem, nowMs) {
  const key = await globalThis.crypto.subtle.importKey(
    "pkcs8",
    privateKeyToPkcs8(pem),
    { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" },
    false,
    ["sign"]
  );
  const now = Math.floor(nowMs / 1000);
  const head = b64url(enc.encode(JSON.stringify({ alg: "RS256", typ: "JWT" })));
  const claims = b64url(enc.encode(JSON.stringify({ iat: now - 60, exp: now + 540, iss: String(appId) })));
  const sig = await globalThis.crypto.subtle.sign("RSASSA-PKCS1-v1_5", key, enc.encode(`${head}.${claims}`));
  return `${head}.${claims}.${b64url(sig)}`;
}

export function normalizeIssue(raw) {
  return {
    number: raw.number,
    title: raw.title || "",
    body: raw.body || "",
    state: raw.state,
    state_reason: raw.state_reason || null,
    labels: (raw.labels || []).map((l) => (typeof l === "string" ? l : l.name)),
    updated_at: raw.updated_at || null,
    closed_at: raw.closed_at || null,
    is_pull_request: Boolean(raw.pull_request),
  };
}

export class GitHubClient {
  constructor(env = {}, { fetchImpl, now } = {}) {
    this.env = env;
    this.fetchImpl = fetchImpl || ((...args) => fetch(...args));
    this.now = now || (() => Date.now());
    this._token = null;
  }

  get repo() {
    return this.env.GITHUB_REPO || "";
  }

  mode() {
    if (!/^[\w.-]+\/[\w.-]+$/.test(this.repo)) return null;
    if (this.env.GITHUB_APP_ID && this.env.GITHUB_APP_PRIVATE_KEY) return "app";
    return this.env.GITHUB_TOKEN ? "token" : null;
  }

  configured() {
    return this.mode() !== null;
  }

  async _send(method, path, bearer, body) {
    const base = this.env.GITHUB_API_URL || "https://api.github.com";
    const res = await this.fetchImpl(`${base}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${bearer}`,
        Accept: "application/vnd.github+json",
        "X-GitHub-Api-Version": API_VERSION,
        "User-Agent": "gato-cero-worker",
        ...(body ? { "Content-Type": "application/json" } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) throw new GitHubError(res.status, method, path);
    return res.status === 204 ? null : res.json();
  }

  async _authToken() {
    if (this.mode() === "token") return this.env.GITHUB_TOKEN;
    if (this._token && this._token.expiresMs - this.now() > 5 * 60_000) return this._token.value;
    const jwt = await createAppJwt(this.env.GITHUB_APP_ID, this.env.GITHUB_APP_PRIVATE_KEY, this.now());
    const installation =
      this.env.GITHUB_APP_INSTALLATION_ID || (await this._send("GET", `/repos/${this.repo}/installation`, jwt)).id;
    const granted = await this._send("POST", `/app/installations/${installation}/access_tokens`, jwt, {
      repositories: [this.repo.split("/")[1]],
      permissions: { issues: "write" },
    });
    this._token = { value: granted.token, expiresMs: Date.parse(granted.expires_at) };
    return granted.token;
  }

  async _repo(method, path, body) {
    if (!this.configured()) throw new GitHubError(0, method, path);
    try {
      return await this._send(method, `/repos/${this.repo}${path}`, await this._authToken(), body);
    } catch (err) {
      if (err.status === 401) this._token = null;
      throw err;
    }
  }

  async getIssue(number) {
    return normalizeIssue(await this._repo("GET", `/issues/${Number(number)}`));
  }

  /** Issues con la etiqueta de Gato, abiertos y cerrados, cambiados desde `since`. Sin pull requests. */
  async listIssues({ since, label = "gato-cero" } = {}) {
    const all = [];
    for (let page = 1; page <= 10; page++) {
      const q = new URLSearchParams({ state: "all", labels: label, sort: "updated", direction: "asc", per_page: "100", page: String(page) });
      if (since) q.set("since", since);
      const batch = await this._repo("GET", `/issues?${q}`);
      all.push(...batch.map(normalizeIssue).filter((i) => !i.is_pull_request));
      if (batch.length < 100) break;
    }
    return all;
  }

  async createIssue({ title, body, labels }) {
    return normalizeIssue(await this._repo("POST", "/issues", { title, body, labels }));
  }

  async comment(number, body) {
    await this._repo("POST", `/issues/${Number(number)}/comments`, { body });
  }

  async listComments(number) {
    const all = [];
    for (let page = 1; page <= 10; page++) {
      const batch = await this._repo("GET", `/issues/${Number(number)}/comments?per_page=100&page=${page}`);
      all.push(...batch.map((c) => ({ author: c.user?.login || "", body: c.body || "", created_at: c.created_at })));
      if (batch.length < 100) break;
    }
    return all;
  }

  /** Suma etiquetas sin tocar las que otras personas hayan puesto. */
  async addLabels(number, labels) {
    if (labels.length) await this._repo("POST", `/issues/${Number(number)}/labels`, { labels });
  }

  async removeLabel(number, name) {
    try {
      await this._repo("DELETE", `/issues/${Number(number)}/labels/${encodeURIComponent(name)}`);
    } catch (err) {
      if (err.status !== 404) throw err;
    }
  }

  /** Cambia solo el estado; nunca envía la lista de etiquetas. */
  async setState(number, state, stateReason) {
    await this._repo("PATCH", `/issues/${Number(number)}`, { state, ...(stateReason ? { state_reason: stateReason } : {}) });
  }
}
