import { heldAfter, retryDelay } from './network-temporal-history-pure.ts';
import type { Span } from './network-temporal-history-pure.ts';
import { FRESH_MS, WEEK_FRESH_MS, activityAsked, messagesRead, nextSlice, sessionsMerged } from './network-temporal-reads-pure.ts';
import { axisOf } from './network-temporal-pure.ts';
import type { Facts, Message } from './network-temporal-pure.ts';
import type { Reply, UiHistoryLife } from '../../../tests/front/types/api.generated.js';
import { lifeKey } from '../sessions/session-relays-pure.ts';
import type { LifeKey } from '../sessions/session-relays-pure.ts';

type HistoryReply = Reply<'GET /api/v3/ui/message-history'>;
type ActivityReply = Reply<'GET /api/v3/activity/history'>;
type OverviewReply = Reply<'GET /api/v3/ui/overview'>;
type ActivityRead = { readAt: number; stepMs: number; reply: ActivityReply };

const MINUTE_MS = 60000;
const DAY_HOURS = 24;

export function createTemporalReader({ get, clock, onChange }: {
  get: (path: string) => Promise<unknown>;
  clock: () => number;
  onChange: () => void;
}) {
  let context = '', turn = 0;
  let messages: Map<number, Message> = new Map();
  let ordered: Message[] | null = null;
  let lives: Map<LifeKey, UiHistoryLife> = new Map();
  let held: Span | null = null;
  let freshAt = -Infinity;
  let activity: Map<number, ActivityRead> = new Map();
  let older: { readAt: number; reply: OverviewReply } | null = null;
  let failed: Map<string, { failures: number; retryAt: number }> = new Map();
  let reading: Set<string> = new Set();

  async function read<T>(kind: string, path: string, keep: (reply: T) => void): Promise<boolean> {
    const trouble = failed.get(kind);
    if (reading.has(kind) || (trouble && clock() < trouble.retryAt)) return false;
    const mine = turn;
    reading.add(kind);
    try {
      const reply = await get(path) as T;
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

  function keepHistory(reply: HistoryReply) {
    for (const m of messagesRead(reply.messages)) messages.set(m.id, m);
    for (const life of reply.lives?.sessions || []) lives.set(lifeKey(life), life);
    held = heldAfter(held, { since: Date.parse(reply.since), until: Date.parse(reply.until),
      nextUntil: reply.next_until ? Date.parse(reply.next_until) : null });
    ordered = null;
  }

  async function readHistory(hours: number, wanted: () => boolean) {
    for (;;) {
      const now = clock(), slice = nextSlice(held, freshAt, axisOf(hours, now).startMs, now);
      if (!slice || !wanted()) return;
      const until = slice.until === null ? '' : `&until=${new Date(slice.until).toISOString()}`;
      if (!await read<HistoryReply>('history', `/api/v3/ui/message-history?window_h=${slice.hours}${until}&with_lives=true`, keepHistory)) return;
      if (slice.until === null) freshAt = now;
      else if (!held || held.from >= slice.until) return;
    }
  }

  return {
    // mode: the context filter the answers depend on; wanted: whether the period is still looked at.
    read(hours: number, mode: string, wanted: () => boolean) {
      if (mode !== context) {
        context = mode;
        turn += 1;
        messages = new Map(); ordered = null; lives = new Map(); held = null; freshAt = -Infinity;
        activity = new Map(); older = null; failed = new Map(); reading = new Set();
      }
      const now = clock(), kept = activity.get(hours);
      if (!kept || now - kept.readAt >= FRESH_MS) {
        const { since, step } = activityAsked(hours, now);
        read<ActivityReply>(`activity-${hours}`, `/api/v3/activity/history?since=${since}&step=${step}`,
          (reply) => { activity.set(hours, { readAt: now, stepMs: step * MINUTE_MS, reply }); });
      }
      if (hours > DAY_HOURS && (!older || now - older.readAt >= WEEK_FRESH_MS)) {
        read<OverviewReply>('older', `/api/v3/ui/overview?window_h=${hours}`, (reply) => { older = { readAt: now, reply }; });
      }
      readHistory(hours, wanted);
    },
    facts(hours: number, shown: OverviewReply['window'] | null | undefined): { facts: Facts; subjects: Map<number, string>; state: 'loading' | 'ready' | 'failed' } {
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
