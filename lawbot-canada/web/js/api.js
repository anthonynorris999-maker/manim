// Talks to the app's own local server. Law answers are cached for the session.

import { request, phone } from './host.js';

const cache = new Map();
const LIMIT = 80;

export const AWAY = phone ? 'That did not load. Check your internet connection and try again.' : 'LawBot is not answering. If this does not clear by itself, close this window and open the app again.';

export class ApiError extends Error { constructor(msg, status) { super(msg); this.status = status; } }

async function call(method, path, body, signal) {
  if (request) {
    const { status, data } = await request(method, path, body, signal);
    if (status >= 300) throw new ApiError(status === 500 ? AWAY : data?.error || 'Something went wrong. Please try again.', status === 500 ? 0 : status);
    return data;
  }
  let res;
  try {
    res = await fetch('/api/' + path, { method, signal, headers: body ? { 'Content-Type': 'application/json' } : undefined, body: body ? JSON.stringify(body) : undefined });
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    throw new ApiError(AWAY, 0);
  }
  const data = res.headers.get('content-type')?.includes('json') ? await res.json() : null;
  if (!res.ok) throw new ApiError(data?.error || 'Something went wrong. Please try again.', res.status);
  return data;
}

const query = (path, params) => {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(params || {})) if (v !== undefined && v !== null && v !== '') p.set(k, v);
  return String(p) ? `${path}?${p}` : path;
};

/** GET with a session cache. Pass {fresh:true} for anything that changes. */
export async function get(path, params, { fresh = false, signal } = {}) {
  const key = query(path, params);
  if (!fresh && cache.has(key)) { const hit = cache.get(key); cache.delete(key); cache.set(key, hit); return hit; }
  const data = await call('GET', key, null, signal);
  if (!fresh) { cache.set(key, data); if (cache.size > LIMIT) cache.delete(cache.keys().next().value); }
  return data;
}
export const put = (path, body) => call('PUT', path, body);
export const post = (path, body = {}) => call('POST', path, body);
export const del = (path, params) => call('DELETE', query(path, params));
export const forget = (prefix = '') => { for (const k of [...cache.keys()]) if (k.startsWith(prefix)) cache.delete(k); };
