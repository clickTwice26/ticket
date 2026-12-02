// Thin client for the Go buyer API. Every call is same-origin: NGINX serves
// this static site and proxies /api/v1/* to Go, so session cookies just work.

export class ApiError extends Error {
  constructor(status, code, message, details = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

const GENERIC = 'Something went wrong. Please try again.';
const OFFLINE = 'We could not reach the ticket service. Check your connection and try again.';

async function request(path, { method = 'GET', body, headers = {} } = {}) {
  let res;
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? headers : { 'Content-Type': 'application/json', ...headers },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'network', OFFLINE);
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const e = data?.error ?? {};
    throw new ApiError(res.status, e.code ?? 'unknown', e.message ?? GENERIC, e);
  }
  return data;
}

const enc = encodeURIComponent;

// The published event snapshot, served by NGINX with a short cache lifetime.
export function loadEvent() {
  return request('/event.json');
}

export function getAvailability(slug) {
  return request(`/api/v1/events/${enc(slug)}/availability`);
}

export function getQuote(slug, quantity) {
  return request(`/api/v1/events/${enc(slug)}/quote?quantity=${enc(quantity)}`);
}

let csrf = null;

// The session endpoint creates the anonymous buyer session and returns the
// CSRF token bound to it. It is cached for the life of the page.
// Concurrent first writes share one session request; a failure is not cached.
export function csrfToken() {
  csrf ??= request('/api/v1/session')
    .then((res) => res.csrf_token)
    .catch((err) => {
      csrf = null;
      throw err;
    });
  return csrf;
}

export function resetSessionCache() {
  csrf = null;
}

async function write(path, { body, headers = {} } = {}) {
  const send = async () => request(path, { method: 'POST', body, headers: { ...headers, 'X-CSRF-Token': await csrfToken() } });
  try {
    return await send();
  } catch (err) {
    if (err instanceof ApiError && err.code === 'bad_csrf') {
      csrf = null;
      return send();
    }
    throw err;
  }
}

export function createOrder(idempotencyKey, booking) {
  return write('/api/v1/orders', { body: booking, headers: { 'Idempotency-Key': idempotencyKey } });
}

export function getOrder(ref) {
  return request(`/api/v1/orders/${enc(ref)}`);
}

// Opens (or resumes) the payment session and returns the provider page URL.
export async function startCheckout(ref) {
  const res = await write(`/api/v1/orders/${enc(ref)}/checkout`);
  return res.redirect_url;
}

export function cancelOrder(ref) {
  return write(`/api/v1/orders/${enc(ref)}/cancel`);
}

// Trades the secret from an SMS pickup link for access in this browser session.
export function exchangePickup(secret) {
  return write('/api/v1/pickup/exchange', { body: { secret } });
}

// Lists the orders this browser opened through pickup links.
export function listPickups() {
  return request('/api/v1/pickup');
}

export function resendTickets(ref) {
  return write(`/api/v1/orders/${enc(ref)}/resend`);
}
