// Lending helpers shared by the Loans, Friend and Item pages (LEND-010..090).
/** @import { Json } from './types.js' */
import { t } from './i18n.js'

/**
 * "15 Jan 2027" from YYYY-MM-DD (no time zone shift: dates are NAS dates).
 * @param {string | undefined} d
 */
export function fmtDay(d) {
  if (!d) return ''
  const [y, m, day] = d.split('-').map(Number)
  if (!y || !m || !day) return d
  return new Date(Date.UTC(y, m - 1, day)).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/**
 * The due part of a loan: "Return by 15 Jan 2027 · 3 days left", "5 days overdue".
 * Overdue is said in words, not by colour alone (LEND-070).
 * @param {Json} l
 */
export function dueText(l) {
  if (l.state === 'returned') return `${t('ln_returned_on')} ${fmtDay((l.returned_at || '').slice(0, 10))}`
  if (!l.due_on) return t('ln_no_date')
  const n = l.days_left
  let rest = ''
  if (typeof n === 'number') {
    if (n < 0) rest = `${-n} ${t('ln_days_overdue')}`
    else if (n === 0) rest = t('ln_today')
    else if (n === 1) rest = t('ln_tomorrow')
    else rest = `${n} ${t('ln_days_left')}`
  }
  return `${t('ln_due')} ${fmtDay(l.due_on)}${rest ? ' · ' + rest : ''}`
}

/** Bootstrap badge class for a loan state. @param {string} state */
export function stateClass(state) {
  return state === 'overdue' ? 'text-bg-danger' : state === 'due_soon' ? 'text-bg-warning' : 'text-bg-secondary'
}

/** Periods offered when lending (LEND-030). */
export const PERIODS = ['2w', '1m', '3m', 'none']
