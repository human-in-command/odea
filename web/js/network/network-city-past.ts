import { api } from '../core/core.ts';
import { currentContextFilter } from '../core/context-filter.ts';
import { contextMode } from '../core/context-filter-pure.ts';
import { TOOLS } from '../core/tools.ts';
import { blockOf, callsOf, lastCall, pastRead } from './network-city-past-pure.ts';
import type { Block } from './network-city-past-pure.ts';
import { cacheLifetimeMinutes } from './network-signs-pure.ts';
import { cacheWarmth } from './network-city-rise-pure.ts';
import { retryDelay } from './network-temporal-history-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

const blocks: Map<number, Block> = new Map();
let mode = '', reading = false, failures = 0, retryAt = 0;

function readPast(at: number) {
  if (reading || performance.now() < retryAt) return;
  const longest = Math.max(0, ...Object.keys(TOOLS).map((k) => cacheLifetimeMinutes(k) || 0));
  const read = longest ? pastRead(blocks.get(blockOf(at)), at, Date.now(), longest) : null;
  if (!read) return;
  reading = true;
  const through = mode;
  api('GET', `/api/v3/ui/message-history?window_h=${read.hours}&until=${new Date(read.until).toISOString()}&with_context=true`).then((r) => {
    const reply = r as Reply<'GET /api/v3/ui/message-history'>;
    failures = 0;
    if (through === mode) blocks.set(read.start, { to: read.until, calls: callsOf(reply.context) });
  }).catch(() => { retryAt = performance.now() + retryDelay(++failures); }).finally(() => { reading = false; });
}

interface PastSession {
  code?: string | null;
  handoff_codes?: string[] | null;
  agent_type?: string | null;
}

export function pastLastCall(sess: PastSession, at: number) {
  const now = contextMode(currentContextFilter());
  if (now !== mode) { blocks.clear(); mode = now; }
  readPast(at);
  const calls = blocks.get(blockOf(at))?.calls;
  const last = calls ? lastCall(calls, [sess.code, ...(sess.handoff_codes || [])], at) : null;
  return last === null ? null : new Date(last).toISOString();
}

export function pastWarmth(sess: PastSession, at: number) {
  const last = pastLastCall(sess, at);
  return last === null ? 0 : cacheWarmth(last, cacheLifetimeMinutes(sess.agent_type), at);
}
