import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import { isHandingOverSession } from '../sessions/handoff-pure.ts';
import type { Apiv3SessionCacheLifetime } from '../../../tests/front/types/api.generated.js';



export type SessionSign = 'hibernated' | 'note' | 'working' | 'background' | 'warm' | 'cold';

export interface SignFacts {
  hibernated?: boolean;
  working?: boolean;
  background?: boolean;
  handoffAwaitingNote?: boolean;
  lastCallAt?: string | null;
}

export interface ServerSession {
  state: string;
  ended_at?: string | null;
  hibernated?: boolean;
  handing_over?: boolean;
  handoff?: { state?: string } | null;
  metrics?: { measured_at?: string | null; measured_for?: string | null } | null;
}

export function sessionSign(session: SignFacts | null | undefined, lifetimeMin: number | null | undefined, now: number): SessionSign {
  const s = session || {};
  if (s.hibernated) return 'hibernated';
  if (s.working && s.handoffAwaitingNote) return 'note';
  if (s.working) return 'working';
  if (s.background) return 'background';
  const last = Date.parse(s.lastCallAt || '');
  if (!Number.isFinite(lifetimeMin) || !((lifetimeMin as number) > 0) || Number.isNaN(last)) return 'warm';
  return now < last + (lifetimeMin as number) * 60_000 ? 'warm' : 'cold';
}


export function signFactsOf(session: ServerSession | null | undefined, working: boolean, background: boolean = false): SignFacts {
  if (!session) return { working, background: false, hibernated: false, handoffAwaitingNote: false, lastCallAt: null };
  const m = session.metrics;
  const ended = session.state === 'ended' || !!session.ended_at;
  return {
    working,
    background: !ended && !!background,
    hibernated: isHibernatedSession(session) || session.state === 'hibernated',
    handoffAwaitingNote: isHandingOverSession(session),
    lastCallAt: m ? (m.measured_for || m.measured_at || null) : null,
  };
}

export function cacheLifetimeMinutes(session: { cache_lifetime?: Apiv3SessionCacheLifetime | null } | null | undefined): number | null {
  const lifetime = session?.cache_lifetime?.lifetime;
  return lifetime ? lifetime.cold_after_minutes || lifetime.minutes : null;
}
