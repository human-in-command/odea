import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import { isHandingOverSession } from '../sessions/handoff-pure.ts';
import { TOOLS } from '../core/tools.ts';



export type SessionSign = 'hibernated' | 'note' | 'working' | 'warm' | 'cold';

export interface SignFacts {
  hibernated?: boolean;
  working?: boolean;
  handoffAwaitingNote?: boolean;
  lastCallAt?: string | null;
}

export interface ServerSession {
  state: string;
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
  const last = Date.parse(s.lastCallAt || '');
  if (!Number.isFinite(lifetimeMin) || !((lifetimeMin as number) > 0) || Number.isNaN(last)) return 'warm';
  return now < last + (lifetimeMin as number) * 60_000 ? 'warm' : 'cold';
}


export function signFactsOf(session: ServerSession | null | undefined, working: boolean): SignFacts {
  if (!session) return { working, hibernated: false, handoffAwaitingNote: false, lastCallAt: null };
  const m = session.metrics;
  return {
    working,
    hibernated: isHibernatedSession(session) || session.state === 'hibernated',
    handoffAwaitingNote: isHandingOverSession(session),
    lastCallAt: m ? (m.measured_for || m.measured_at || null) : null,
  };
}

export function cacheLifetimeMinutes(agentType: string | null | undefined): number | null {
  const m = agentType != null ? TOOLS[agentType]?.promptCache?.lifetime_minutes : undefined;
  return typeof m === 'number' ? m : null;
}
