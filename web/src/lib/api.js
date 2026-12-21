// Small client for the owner API on the web listener. Paths are relative so
// the UI works at /synlibris/ behind DSM. Every change sends the CSRF token.

/** @import { Json } from './types.js' */

let csrf = ''

export class ApiError extends Error {
  /**
   * @param {number} status
   * @param {any} body the error answer ({message, code, details})
   */
  constructor(status, body) {
    super(body?.message || `HTTP ${status}`)
    this.status = status
    this.code = body?.code || ''
    this.details = body?.details || {}
  }
}

/** @param {string | null | undefined} token */
export function setCsrf(token) {
  csrf = token || ''
}

/**
 * @param {string} method
 * @param {string} path  e.g. "items?q=lalka"
 * @param {any} [body]
 * @param {Record<string,string>} [headers]
 */
export async function api(method, path, body, headers = {}) {
  /** @type {Record<string, string>} */
  const h = { Accept: 'application/json', ...headers }
  let payload
  if (body instanceof Blob || body instanceof FormData) {
    payload = body
  } else if (body !== undefined) {
    h['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  if (method !== 'GET' && csrf) h['X-CSRF-Token'] = csrf
  const res = await fetch('api/v1/' + path, { method, headers: h, body: payload, credentials: 'same-origin' })
  if (res.status === 204) return { data: null, etag: '' }
  let data = null
  const ct = res.headers.get('Content-Type') || ''
  if (ct.includes('json')) data = await res.json()
  if (!res.ok) throw new ApiError(res.status, data)
  return { data, etag: res.headers.get('ETag') || '' }
}

/**
 * A request whose answer is a picture (ADD-155): the Blob, or null for 204.
 * @param {string} method @param {string} path @param {Blob|FormData} body
 * @returns {Promise<Blob|null>}
 */
export async function apiBlob(method, path, body) {
  /** @type {Record<string, string>} */
  const h = { Accept: 'image/jpeg, application/json' }
  if (csrf) h['X-CSRF-Token'] = csrf
  const res = await fetch('api/v1/' + path, { method, headers: h, body, credentials: 'same-origin' })
  if (res.status === 204) return null
  if (!res.ok) {
    const ct = res.headers.get('Content-Type') || ''
    throw new ApiError(res.status, ct.includes('json') ? await res.json() : null)
  }
  return res.blob()
}

/** @param {string} p @returns {Promise<Json>} */
export const get = (p) => api('GET', p).then((r) => r.data)
/** @param {string} p @param {any} [b] @param {Record<string,string>} [h] @returns {Promise<Json>} */
export const post = (p, b, h) => api('POST', p, b, h).then((r) => r.data)
/** @param {string} p @param {any} [b] @returns {Promise<Json>} */
export const put = (p, b) => api('PUT', p, b).then((r) => r.data)
/** @param {string} p @returns {Promise<Json>} */
export const del = (p) => api('DELETE', p).then((r) => r.data)

/**
 * query string from an object, skipping empty values
 * @param {Record<string, any>} o
 */
export function qs(o) {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(o)) if (v !== '' && v !== undefined && v !== null && v !== false) p.set(k, String(v))
  const s = p.toString()
  return s ? '?' + s : ''
}

/**
 * Only http(s) links from catalogue data are shown as links (defence in depth
 * besides the CSP): a javascript: or data: URL from a source becomes no link.
 * @param {unknown} u
 */
export function safeUrl(u) {
  try {
    const url = new URL(String(u))
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : ''
  } catch {
    return ''
  }
}

/**
 * Downloads a file the NAS makes on a POST (exports, EXP-010): the answer
 * is saved under the name in Content-Disposition, nothing is opened.
 * @param {string} path
 * @param {any} body
 * @returns {Promise<string>} the file name
 */
export async function download(path, body) {
  /** @type {Record<string, string>} */
  const h = { 'Content-Type': 'application/json' }
  if (csrf) h['X-CSRF-Token'] = csrf
  const res = await fetch('api/v1/' + path, { method: 'POST', headers: h, body: JSON.stringify(body), credentials: 'same-origin' })
  if (!res.ok) {
    const ct = res.headers.get('Content-Type') || ''
    throw new ApiError(res.status, ct.includes('json') ? await res.json() : null)
  }
  const name = /filename="([^"]+)"/.exec(res.headers.get('Content-Disposition') || '')?.[1] || 'synlibris-export'
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 60000)
  return name
}

/**
 * A random UUID for Idempotency-Key. crypto.randomUUID exists only on HTTPS
 * pages; over plain HTTP at home (WEB-010) build one from getRandomValues.
 * @returns {string}
 */
export function newKey() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const h = [...b].map((x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}

/**
 * Copies text. navigator.clipboard exists only on HTTPS pages; over plain
 * HTTP at home (WEB-010) fall back to a hidden text field and execCommand.
 * @param {string} text
 */
export async function copyText(text) {
  if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(text)
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  ta.select()
  const ok = document.execCommand('copy')
  ta.remove()
  if (!ok) throw new Error('Copying is not possible here: select the text and copy it yourself.')
}
