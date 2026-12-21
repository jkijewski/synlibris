// After adding an item or a copy: what happened to the owner's own wishlist
// (WISH-040). Entries closed automatically are announced; entries to ask
// about ("This is on your wishlist. Remove it?") are asked one by one.
/** @import { Json } from './types.js' */
import { post } from './api.js'
import { t } from './i18n.js'

/** @param {Json} it the answer to POST items or items/{id}/copies */
export async function afterAdd(it) {
  const w = it?.wishlist
  if (!w) return
  for (const c of w.closed || []) alert(t('wish_auto_closed').replace('{t}', c.title))
  for (const a of w.ask || []) {
    if (confirm(t('wish_q_remove').replace('{t}', a.title))) {
      try { await post('wishlist/' + a.id + '/close', { reason: 'got' }) } catch {}
    }
  }
}
