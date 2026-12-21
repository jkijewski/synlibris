// Types shared by the pages, for the JSDoc type check (svelte-check).

/**
 * A JSON answer of the NAS, as api/openapi.yaml describes it. The server's
 * tests check every answer against that document, so the pages read fields
 * by name without a separate type per answer.
 * @typedef {Record<string, any>} Json
 */

/**
 * A timer handle of setTimeout / setInterval.
 * @typedef {ReturnType<typeof setTimeout>} Timer
 */

export {}
