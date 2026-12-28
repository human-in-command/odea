import { heldAfter, retryDelay } from './network-temporal-history-pure.ts';
import { FRESH_MS, WEEK_FRESH_MS, activityAsked, messagesRead, nextSlice, sessionsMerged } from './network-temporal-reads-pure.ts';
import { axisOf } from './network-temporal-pure.ts';

/** @typedef {import('./network-temporal-pure.ts').Facts} Facts */
/** @typedef {import('./network-temporal-pure.ts').Message} Message */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiHistoryLife} HistoryLife */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/message-history'>} HistoryReply */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/activity/history'>} ActivityReply */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/overview'>} OverviewReply */
/** @typedef {{ readAt: number, stepMs: number, reply: ActivityReply }} ActivityRead */

const MINUTE_MS = 60000;
const DAY_HOURS = 24;

/**
 * @param {{ get: (path: string) => Promise<any>, clock: () => number, onChange: () => void }} ports
 */
export function createTemporalReader({ get, clock, onChange }) {
  let context = '', turn = 0;
  /** @type {Map<number, Message>} */
  let messages = new Map();
  /** @type {Message[] | null} */
  let ordered = null;
  /** @type {Map<string, HistoryLife>} */
  let lives = new Map();
  /** @type {import('./network-temporal-history-pure.ts').Span | null} */
  let held = null;
  let freshAt = -Infinity;
  /** @type {Map<number, ActivityRead>} */
  let activity = new Map();
  /** @type {{ readAt: number, reply: OverviewReply } | null} */
  let older = null;
  /** @type {Map<string, { failures: number, retryAt: number }>} */
  let failed = new Map();
  /** @type {Set<string>} */
  let reading = new Set();

  /**
   * @param {string} kind @param {string} path @param {(reply: any) => void} keep
   * @returns {Promise<boolean>}
   */
  async function read(kind, path, keep) {
    const trouble = failed.get(kind);
    if (reading.has(kind) || (trouble && clock() < trouble.retryAt)) return false;
    const mine = turn;
    reading.add(kind);
    try {
      const reply = await get(path);
      if (mine !== turn) return false;
      keep(reply);
      failed.delete(kind);
      return true;
    } catch {
      if (mine !== turn) return false;
      const failures = (trouble?.failures || 0) + 1;
      failed.set(kind, { failures, retryAt: clock() + retryDelay(failures) });
      return false;
    } finally {
      if (mine === turn) { reading.delete(kind); onChange(); }
    }
  }

  /** @param {HistoryReply} reply */
  function keepHistory(reply) {
    for (const m of messagesRead(reply.messages)) messages.set(m.id, m);
    for (const life of reply.lives?.sessions || []) lives.set(life.session_code, life);
    held = heldAfter(held, { since: Date.parse(reply.since), until: Date.parse(reply.until),
      nextUntil: reply.next_until ? Date.parse(reply.next_until) : null });
    ordered = null;
  }

  /** @param {number} hours @param {() => boolean} wanted */
  async function readHistory(hours, wanted) {
    for (;;) {
      const now = clock(), slice = nextSlice(held, freshAt, axisOf(hours, now).startMs, now);
      if (!slice || !wanted()) return;
      const until = slice.until === null ? '' : `&until=${new Date(slice.until).toISOString()}`;
      if (!await read('history', `/api/v3/ui/message-history?window_h=${slice.hours}${until}&with_lives=true`, keepHistory)) return;
      if (slice.until === null) freshAt = now;
      else if (!held || held.from >= slice.until) return;
    }
  }

  return {
    /**
     * @param {number} hours @param {string} mode the context filter the answers depend on
     * @param {() => boolean} wanted whether the period is still looked at
     */
    read(hours, mode, wanted) {
      if (mode !== context) {
        context = mode;
        turn += 1;
        messages = new Map(); ordered = null; lives = new Map(); held = null; freshAt = -Infinity;
        activity = new Map(); older = null; failed = new Map(); reading = new Set();
      }
      const now = clock(), kept = activity.get(hours);
      if (!kept || now - kept.readAt >= FRESH_MS) {
        const { since, step } = activityAsked(hours, now);
        read(`activity-${hours}`, `/api/v3/activity/history?since=${since}&step=${step}`,
          (reply) => { activity.set(hours, { readAt: now, stepMs: step * MINUTE_MS, reply }); });
      }
      if (hours > DAY_HOURS && (!older || now - older.readAt >= WEEK_FRESH_MS)) {
        read('older', `/api/v3/ui/overview?window_h=${hours}`, (reply) => { older = { readAt: now, reply }; });
      }
      readHistory(hours, wanted);
    },
    /**
     * @param {number} hours
     * @param {OverviewReply['window'] | null | undefined} shown the period the screen holds
     * @returns {{ facts: Facts, subjects: Map<number, string>, state: 'loading' | 'ready' | 'failed' }}
     */
    facts(hours, shown) {
      const long = hours > DAY_HOURS ? older?.reply.window : null, kept = activity.get(hours);
      ordered ||= [...messages.values()].sort((a, b) => a.atMs - b.atMs || a.id - b.id);
      const subjects = new Map([...(long?.threads || []), ...(shown?.threads || [])].map((t) => [t.id, t.subject]));
      const covered = !!held && held.from <= axisOf(hours, clock()).startMs + MINUTE_MS;
      const complete = covered && !!kept && (hours <= DAY_HOURS || !!older);
      return { subjects, state: failed.size ? 'failed' : complete ? 'ready' : 'loading',
        facts: { sessions: sessionsMerged(shown?.sessions || [], long?.sessions || []), activity: kept?.reply.sessions || [],
          activityStepMs: kept?.stepMs || 0, messages: ordered, lives, coveredFromMs: held ? held.from : Infinity } };
    },
  };
}
