// Hash router: #/library, #/item/<id>, #/add, #/settings, #/users.
export const route = $state({ path: '/library', parts: ['library'], query: new URLSearchParams() })

function read() {
  const h = location.hash.replace(/^#/, '') || '/library'
  const [p, q] = h.split('?')
  route.path = p
  route.parts = p.split('/').filter(Boolean)
  route.query = new URLSearchParams(q || '')
}
read()
addEventListener('hashchange', read)

/** @param {string} path */
export function go(path) {
  location.hash = '#' + path
}
