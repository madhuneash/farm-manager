// API client. Writes that fail because the phone is offline are queued and sent when the network returns.

const OUTBOX_KEY = "fm.outbox";

export class ApiError extends Error {
  constructor(status, message, data) {
    super(message);
    this.status = status;
    this.data = data || {};
  }
}

async function request(method, path, body) {
  const opts = { method, headers: {}, credentials: "same-origin" };
  if (method !== "GET") opts.headers["X-Requested-With"] = "farm-manager";
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  const text = await res.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = { error: text }; }
  }
  if (!res.ok) throw new ApiError(res.status, (data && data.error) || res.statusText, data);
  if (method !== "GET" && path.startsWith("/api/farms/")) window.dispatchEvent(new Event("fm:saved"));
  return data;
}

export const api = {
  get: (p) => request("GET", p),
  post: (p, b) => request("POST", p, b ?? {}),
  put: (p, b) => request("PUT", p, b ?? {}),
  patch: (p, b) => request("PATCH", p, b ?? {}),
  del: (p) => request("DELETE", p),
};

// ---- Offline outbox for events and money entries (they carry a client-made id, so replays are safe) ----

export function newId() {
  const b = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
}

function readOutbox() {
  try { return JSON.parse(localStorage.getItem(OUTBOX_KEY) || "[]"); } catch { return []; }
}
function writeOutbox(items) { localStorage.setItem(OUTBOX_KEY, JSON.stringify(items)); }

export function outboxCount() { return readOutbox().length; }

// postQueued sends now, or queues the write if the device is offline. Returns {queued: true} when queued.
export async function postQueued(path, body) {
  if (!body.id) body.id = newId();
  if (!navigator.onLine) {
    writeOutbox([...readOutbox(), { path, body, at: Date.now() }]);
    return { queued: true };
  }
  try {
    return await api.post(path, body);
  } catch (err) {
    if (err instanceof TypeError) { // network failure, not a server "no"
      writeOutbox([...readOutbox(), { path, body, at: Date.now() }]);
      return { queued: true };
    }
    throw err;
  }
}

let flushing = false;
// flushOutbox sends queued writes in order. Entries the server refuses (e.g. the animal was sold meanwhile)
// are returned with the reason so the app can tell the user, instead of being lost silently.
export async function flushOutbox() {
  const result = { sent: 0, failed: [] };
  if (flushing || !navigator.onLine) return result;
  flushing = true;
  try {
    let items = readOutbox();
    while (items.length) {
      const it = items[0];
      try {
        await api.post(it.path, it.body);
        result.sent++;
      } catch (err) {
        if (err instanceof TypeError) break; // still offline
        result.failed.push({ entry: it, reason: err.message });
      }
      items = items.slice(1);
      writeOutbox(items);
    }
  } finally {
    flushing = false;
  }
  return result;
}
