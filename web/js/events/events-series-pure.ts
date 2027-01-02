import { instanceParts } from '../core/formats-pure.ts';
import { classifyEvent } from './events-pure.ts';
import type { DocState, ThreadGroup } from './events-pure.ts';
import { eventIconKind } from './event-icons-pure.ts';
import type { EventIconKind } from './event-icons-pure.ts';
import { scheduledWakeupRendering } from './events-notices-pure.ts';
import { payload } from './events-shared-pure.ts';
import type { EventPayload, EventRendering, ThreadLine } from './events-shared-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export { eventIconKind };
export type { EventIconKind };

type EventName = keyof import('../../../tests/front/types/api.generated.js').EventDataByName;

export type EventDisplayLevel = 'foreground' | 'quiet' | 'grouped';

type LevelRule = EventDisplayLevel | ((d: EventPayload, docState: DocState | null, m: ThreadLine) => EventDisplayLevel);

function classifyInvitedDisplayLevel(d: EventPayload, docState: DocState | null, m: ThreadLine): EventDisplayLevel {
  if (classifyEvent(m, docState)) return 'foreground';
  if (d.cause === 'handoff') {
    if (d.handoff?.stage === 'launch_requested') return 'foreground';
    return 'grouped';
  }
  if (d.cause === 'credit_moved' || d.cause === 'turn_cut_wait' || (d.cause === 'zdr' && !d.zdr?.client)) {
    return 'quiet';
  }
  return 'grouped';
}

export const EVENT_DISPLAY_LEVEL: Record<EventName, LevelRule> = {
  access_changed: 'quiet',
  answer_automatic: 'grouped',
  answer_corrected: 'grouped',
  answer_missing: 'foreground',
  request_unanswered: 'foreground',
  block_remark: 'grouped',
  block_status: 'grouped',
  closed: 'quiet',
  closed_cold: 'foreground',
  closed_no_agent: 'foreground',
  crew_paused: 'foreground',
  document: (_d, docState, m) => (classifyEvent(m, docState) ? 'foreground' : 'grouped'),
  document_remark: 'grouped',
  end_done: 'grouped',
  end_failed: 'foreground',
  end_requested: 'grouped',
  end_warned: 'grouped',
  gateway_proposal: 'foreground',
  gateway_proposal_decided: 'quiet',
  goal: 'quiet',
  invite_approved: 'quiet',
  invite_pending: 'foreground',
  invite_refused: 'quiet',
  invited: classifyInvitedDisplayLevel,
  joined: 'grouped',
  launch: 'grouped',
  launch_done: 'grouped',
  launch_failed: 'foreground',
  left: 'grouped',
  mandate: 'quiet',
  opened: 'quiet',
  question_closed: 'grouped',
  question_expired: 'grouped',
  question_reminder: 'grouped',
  removed: 'grouped',
  renamed: 'quiet',
  reopened: 'quiet',
  request_withdrawn: 'grouped',
  secret_for_human: 'foreground',
  waiting_turn: 'grouped',
  step_added: 'grouped',
  step_removed: 'grouped',
  step_status: 'grouped',
  wake: 'grouped',
};

export function eventDisplayLevel(m: ThreadLine | null | undefined, docState: DocState | null = null): EventDisplayLevel {
  if (!m || m.kind !== 'system') return 'foreground';
  if (m.event && Object.hasOwn(EVENT_DISPLAY_LEVEL, m.event)) {
    const rule = EVENT_DISPLAY_LEVEL[m.event as EventName];
    return typeof rule === 'function' ? rule(payload(m), docState, m) : rule;
  }
  if (scheduledWakeupRendering(m)) return 'grouped';
  return 'quiet';
}

export function groupRepresentative(group: ThreadGroup): ThreadLine {
  const last = group.members[group.members.length - 1];
  if (last && group.members.length > 1 && payload(group.m).handoff?.stage === 'launch_requested') {
    return last;
  }
  return group.m;
}

export function groupDisplayLevel(group: ThreadGroup, docState: DocState | null = null): EventDisplayLevel {
  const rep = groupRepresentative(group);
  return eventDisplayLevel(rep, docState);
}

const renderingField = <K extends keyof EventRendering>(r: EventRendering, key: K): EventRendering[K] => r[key];

export interface QuietEntry {
  group: ThreadGroup;
  msg: ThreadLine;
  rendering: EventRendering;
  docState: DocState | null;
  iconKind: EventIconKind;
}

export interface QuietSeries {
  kind: 'series';
  level: 'quiet' | 'grouped';
  entries: QuietEntry[];
  icons: EventIconKind[];
  repeatCount: number;
  lastCreatedAt: string;
  primaryId: number;
  memberIds: number[];
}

export type ThreadStreamItem =
  | { kind: 'pass'; group: ThreadGroup }
  | QuietSeries;

function buildSeriesItem(level: 'quiet' | 'grouped', entries: QuietEntry[]): QuietSeries {
  const icons: EventIconKind[] = [];
  for (const e of entries) {
    if (!icons.includes(e.iconKind)) icons.push(e.iconKind);
  }
  const repeatCount = icons.length === 1 && entries.length > 1 ? entries.length : 0;
  const lastEntry = entries[entries.length - 1];
  const lastMember = lastEntry.group.members[lastEntry.group.members.length - 1] || lastEntry.msg;
  const memberIds: number[] = [];
  for (const e of entries) {
    for (const m of e.group.members) {
      if (typeof m.id === 'number') memberIds.push(m.id);
    }
  }
  const firstId = entries[0].group.m.id;
  return {
    kind: 'series',
    level,
    entries,
    icons,
    repeatCount,
    lastCreatedAt: lastMember.created_at || '',
    primaryId: typeof firstId === 'number' ? firstId : (memberIds[0] || 0),
    memberIds,
  };
}

function entryLastCreatedAt(entry: QuietEntry): string {
  const lastMember = entry.group.members[entry.group.members.length - 1] || entry.msg;
  return lastMember.created_at || '';
}

function minuteKey(createdAt: string | null | undefined): string | null {
  if (!createdAt) return null;
  const normalized = createdAt.replace(/(\.\d{3})\d+/, '$1');
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) return null;
  const p = instanceParts(d);
  if (!p.year || !p.month || !p.day || !p.hour || !p.minute) return null;
  return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`;
}

export function groupEventSeries(
  groups: ThreadGroup[] | null | undefined,
  getDocState: (m: ThreadLine) => DocState | null = () => null,
): ThreadStreamItem[] {
  const out: ThreadStreamItem[] = [];
  let pendingEntries: QuietEntry[] = [];
  let pendingLevel: 'quiet' | 'grouped' = 'quiet';

  const flushPending = () => {
    if (!pendingEntries.length) return;
    out.push(buildSeriesItem(pendingLevel, pendingEntries));
    pendingEntries = [];
    pendingLevel = 'quiet';
  };

  for (const g of groups || []) {
    if (!g.rendering || renderingField(g.rendering, 'demande')) {
      flushPending();
      out.push({ kind: 'pass', group: g });
      continue;
    }
    const rep = groupRepresentative(g);
    const docState = getDocState(rep);
    const level = groupDisplayLevel(g, docState);
    if (level === 'foreground') {
      flushPending();
      out.push({ kind: 'pass', group: g });
      continue;
    }
    const entry: QuietEntry = {
      group: g,
      msg: rep,
      rendering: g.rendering,
      docState,
      iconKind: eventIconKind(rep, g.rendering),
    };
    if (!pendingEntries.length) {
      pendingEntries.push(entry);
      pendingLevel = level;
      continue;
    }
    if (level === 'grouped' && pendingLevel === 'grouped') {
      pendingEntries.push(entry);
      continue;
    }
    const prevMin = minuteKey(entryLastCreatedAt(pendingEntries[pendingEntries.length - 1]));
    const currMin = minuteKey(entryLastCreatedAt(entry));
    if (prevMin !== null && prevMin === currMin) {
      pendingEntries.push(entry);
      if (level === 'grouped') pendingLevel = 'grouped';
    } else {
      flushPending();
      pendingEntries.push(entry);
      pendingLevel = level;
    }
  }
  flushPending();
  return out;
}

export function seriesSummaryText(series: QuietSeries, timeText: string): string {
  const texts = series.entries.map((e) => renderingField(e.rendering, 'texte')).filter(Boolean);
  if (!texts.length) return timeText;
  const shown = texts.length > 3
    ? `${texts.slice(0, 2).join(' · ')} · ${tp('ev.quiet_more_events', { n: texts.length - 2 })}`
    : texts.join(' · ');
  return timeText ? `${shown} (${timeText})` : shown;
}

const SESSION_LABEL_ICONS = new Set<EventIconKind>([
  'arrivee', 'sortie', 'handoff_relais', 'invite_approved', 'invite_refused', 'end_warned', 'waiting_turn',
]);

export function seriesInlineLabel(series: QuietSeries): string | null {
  if (!series.entries.length) return null;
  if (series.entries.length === 1) {
    const entry = series.entries[0];
    const m = entry.msg;
    const d = payload(m);
    const who = renderingField(entry.rendering, 'qui');
    if (m.event === 'goal') {
      const action = d.action || (d.confirmed ? 'confirm' : (d.previous ? 'replace' : 'set'));
      if (action === 'confirm') return tp('ev.quiet_goal_confirmed');
      if (action === 'achieved') return tp('ev.quiet_goal_achieved');
      if (action === 'clear') return tp('ev.quiet_goal_cleared');
      return tp('ev.quiet_goal_updated');
    }
    if (entry.iconKind === 'handoff_relais') {
      return renderingField(entry.rendering, 'short') || (who ? tp('ev.quiet_handoff_relay', { qui: who }) : null);
    }
    if (SESSION_LABEL_ICONS.has(entry.iconKind) && who) {
      return who;
    }
    return null;
  }
  const firstWho = renderingField(series.entries[0].rendering, 'qui');
  if (!firstWho) return null;
  const sameSession = series.entries.every(
    (e) => SESSION_LABEL_ICONS.has(e.iconKind) && renderingField(e.rendering, 'qui') === firstWho,
  );
  if (!sameSession) return null;
  if (series.entries.every((e) => e.iconKind === 'handoff_relais')) {
    return renderingField(series.entries[series.entries.length - 1].rendering, 'short')
      || tp('ev.quiet_handoff_relay', { qui: firstWho });
  }
  return firstWho;
}
