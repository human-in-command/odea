/*
 * Odea v2 — the user's interface, network-city-past.js:
 * how warm the prompt cache of each session was at the replayed instant, from the message
 * history read with its context. Owner of the blocks read.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { api } from '../core/core.js';
import { currentContextFilter } from '../core/context-filter.js';
import { contextMode } from '../core/context-filter-pure.js';
import { TOOLS } from '../core/tools.js';
import { blockOf, callsOf, lastCall, pastRead } from './network-city-past-pure.js';
import { cacheLifetimeMinutes } from './network-signs-pure.js';
import { cacheWarmth } from './network-city-rise-pure.js';
import { retryDelay } from './network-forest-history-pure.js';

/** @type {Map<number, import('./network-city-past-pure.js').Block>} by the start of the block */
const blocks = new Map();
/** The context filter the blocks were read through. */
let mode = '', reading = false, failures = 0, retryAt = 0;

/** Reads the block the instant calls for, if any; one read at a time. */
function readPast(/** @type {number} */ at) {
  if (reading || performance.now() < retryAt) return;
  const longest = Math.max(0, ...Object.keys(TOOLS).map((k) => cacheLifetimeMinutes(k) || 0));
  const read = longest ? pastRead(blocks.get(blockOf(at)), at, Date.now(), longest) : null;
  if (!read) return;
  reading = true;
  const through = mode;
  api('GET', `/api/v3/ui/message-history?window_h=${read.hours}&until=${new Date(read.until).toISOString()}&with_context=true`).then((r) => {
    /** @type {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/message-history'>} */
    const reply = r;
    failures = 0;
    if (through === mode) blocks.set(read.start, { to: read.until, calls: callsOf(reply.context) });
  }).catch(() => { retryAt = performance.now() + retryDelay(++failures); }).finally(() => { reading = false; });
}

export function pastLastCall(/** @type {any} */ sess, /** @type {number} */ at) {
  const now = contextMode(currentContextFilter());
  if (now !== mode) { blocks.clear(); mode = now; }
  readPast(at);
  const calls = blocks.get(blockOf(at))?.calls;
  const last = calls ? lastCall(calls, [sess.code, ...(sess.handoff_codes || [])], at) : null;
  return last === null ? null : new Date(last).toISOString();
}

/**
 * The warmth of the cache of a session at a replayed instant, from 1 to 0; 0 until it is read.
 *
 * @param {any} sess @param {number} at
 */
export function pastWarmth(sess, at) {
  const last = pastLastCall(sess, at);
  return last === null ? 0 : cacheWarmth(last, cacheLifetimeMinutes(sess.agent_type), at);
}
