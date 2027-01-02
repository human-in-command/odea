import type { Participant, Plan, PlanThread, Seat } from './structure-model-pure.ts';
import type { PlanParty } from './structure-placement-pure.ts';

export interface Party { party: PlanParty; seat?: string }

export const allThreads = (plan: Plan): PlanThread[] => [...(plan.threads || []), ...(plan.templates || [])];

export function freeKey(prefix: string, taken: readonly string[]): string {
  let index = 1;
  while (taken.includes(`${prefix}-${index}`)) index += 1;
  return `${prefix}-${index}`;
}

export function partyOf(node: string): Party | null {
  const [party, ...rest] = node.split(':');
  if (party === 'seat') return { party, seat: rest.join(':') };
  return party === 'owner' || party === 'owner_agents' || party === 'outside' ? { party } : null;
}

export const sameParty = (one: Party, other: Party): boolean => one.party === other.party && (one.seat || '') === (other.seat || '');

const joining = (party: Party, entry: Participant['entry']): Participant => ({ ...party, entry, woken_by_all: false });

export function addThread(plan: Plan, name: string, parties: readonly Party[]): { plan: Plan; key: string } {
  const key = freeKey('thread', allThreads(plan).map((thread) => thread.key));
  const thread: PlanThread = { key, name, participants: parties.map((party) => joining(party, 'present')), end: { kind: 'never' } };
  return { plan: { ...plan, threads: [...(plan.threads || []), thread] }, key };
}

export function addSeat(plan: Plan, names: { seat: string; thread: string }, above?: string): { plan: Plan; key: string } {
  const superior = plan.seats.find((seat) => seat.key === above) || plan.seats.find((seat) => !seat.above);
  const key = freeKey('seat', plan.seats.map((seat) => seat.key));
  const seat: Seat = {
    key, name: names.seat, levels: { highest: 'standard' }, held_by: 1, questions_owner: false, answer_within: '2h',
    sessions_end: 'when_delivered', ...(superior ? { above: superior.key } : {}),
  };
  const over: Party = superior ? { party: 'seat', seat: superior.key } : { party: 'owner' };
  const linked = addThread({ ...plan, seats: [...plan.seats, seat] }, names.thread, [over, { party: 'seat', seat: key }]);
  return { plan: linked.plan, key };
}

function mapThreads(plan: Plan, change: (thread: PlanThread) => PlanThread | null): Plan {
  const kept = (list: readonly PlanThread[] = []): PlanThread[] => list.map(change).filter((thread): thread is PlanThread => !!thread);
  return { ...plan, threads: kept(plan.threads), templates: kept(plan.templates) };
}

export function withoutParty(thread: PlanThread, party: Party): PlanThread {
  const seat = party.party === 'seat' ? party.seat : undefined;
  return {
    ...thread,
    participants: thread.participants.filter((participant) => !sameParty(participant, party)),
    wakeups: (thread.wakeups || []).map((wakeup) => ({ ...wakeup, seats: wakeup.seats.filter((key) => key !== seat) }))
      .filter((wakeup) => wakeup.seats.length),
    end: {
      ...thread.end,
      ...(thread.end.seats ? { seats: thread.end.seats.filter((key) => key !== seat) } : {}),
      ...(party.party === 'owner' ? { owner: false } : {}),
    },
  };
}

export function removeThread(plan: Plan, key: string): Plan {
  const next = mapThreads(plan, (thread) => (thread.key === key ? null : thread));
  return {
    ...next,
    seats: next.seats.map((seat) => (seat.opens_threads?.templates?.some((entry) => entry.template === key)
      ? { ...seat, opens_threads: { ...seat.opens_threads, templates: seat.opens_threads.templates.filter((entry) => entry.template !== key) } }
      : seat)),
  };
}

export function removableSeat(plan: Plan, key: string): boolean {
  const seat = plan.seats.find((candidate) => candidate.key === key);
  return !!seat && (!!seat.above || plan.seats.filter((candidate) => candidate.above === key).length <= 1);
}

export function removeSeat(plan: Plan, key: string, threadName: string): Plan {
  if (!removableSeat(plan, key)) return plan;
  const above = plan.seats.find((seat) => seat.key === key)?.above;
  const orphans = plan.seats.filter((seat) => seat.above === key).map((seat) => seat.key);
  const seats = plan.seats.filter((seat) => seat.key !== key).map((seat) => {
    if (seat.above !== key) return seat;
    const { above: _, ...rest } = seat;
    return above ? { ...rest, above } : rest;
  });
  let next = mapThreads({ ...plan, seats }, (thread) => {
    if (!thread.participants.some((participant) => participant.seat === key)) return thread;
    const left = withoutParty(thread, { party: 'seat', seat: key });
    return left.participants.length > 1 ? left : null;
  });
  const kept = new Set(allThreads(next).map((thread) => thread.key));
  for (const gone of allThreads(plan).map((thread) => thread.key).filter((held) => !kept.has(held))) next = removeThread(next, gone);
  const over: Party = above ? { party: 'seat', seat: above } : { party: 'owner' };
  for (const orphan of orphans) {
    const child: Party = { party: 'seat', seat: orphan };
    const linked = (next.threads || []).some((thread) =>
      [over, child].every((party) => thread.participants.some((participant) => participant.entry === 'present' && sameParty(participant, party))));
    if (!linked) next = addThread(next, threadName, [over, child]).plan;
  }
  return next;
}

export type PlanJsonResult = { plan: Plan; error?: undefined } | { plan?: undefined; error: 'empty' | 'invalid_json' | 'invalid_plan' };

export function parsePlanJson(raw: string): PlanJsonResult {
  const trimmed = raw.trim();
  if (!trimmed) return { error: 'empty' };
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return { error: 'invalid_json' };
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return { error: 'invalid_plan' };
  const candidate = parsed as { seats?: unknown };
  if (!Array.isArray(candidate.seats) || candidate.seats.length === 0) return { error: 'invalid_plan' };
  return { plan: parsed as Plan };
}

export function join(plan: Plan, key: string, party: Party, entry: Participant['entry'] = 'present'): Plan {
  return mapThreads(plan, (thread) => (thread.key !== key || thread.participants.some((participant) => sameParty(participant, party))
    ? thread
    : { ...thread, participants: [...thread.participants, joining(party, entry)] }));
}
