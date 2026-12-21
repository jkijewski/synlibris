// Place labels and the library currency (CAT-080, CAT-120), loaded once and
// refreshed after a change. Until the first place exists, no page shows a
// location field.
import { get } from './api.js'

export const places = $state({ list: /** @type {{id: string, name: string, copies: number}[]} */ ([]), currency: 'PLN', loaded: false })

export async function loadPlaces() {
  try {
    const r = await get('locations')
    places.list = r.locations || []
    places.currency = r.currency || 'PLN'
    places.loaded = true
  } catch {
    // the pages work without places
  }
}

/**
 * A price or value in the library currency, e.g. "120.00 zł".
 * @param {number | null | undefined} v
 * @param {string} [currency]
 */
export function money(v, currency = places.currency) {
  if (v === null || v === undefined) return ''
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(v)
  } catch {
    return v.toFixed(2) + ' ' + currency
  }
}

// Currencies offered in Settings → Region; any other ISO 4217 code can be typed.
export const CURRENCIES = ['PLN', 'EUR', 'USD', 'GBP', 'CHF', 'CZK', 'SEK', 'NOK', 'DKK', 'HUF', 'UAH', 'JPY', 'CAD', 'AUD']
