import { tn, tp } from '../i18n/i18n-pure.ts';
import { listed } from './structure-lists-pure.ts';
import type { Crew } from './structure-lists-pure.ts';

export const CREW_REMOVAL_SESSION_STATES = ['active', 'asleep', 'launching'] as const;
export type CrewRemovalSessionState = typeof CREW_REMOVAL_SESSION_STATES[number];

export const CREW_REMOVAL_PLAN_OBJECTS = ['thread', 'template'] as const;
export type CrewRemovalPlanObject = typeof CREW_REMOVAL_PLAN_OBJECTS[number];

export const REMOVAL_REASON_MAX = 500;

export interface CrewRemovalSession {
  session_id?: number;
  action_id?: number;
  seat?: string;
  seat_name?: string;
  counts_for?: string;
  counts_for_name?: string;
  handle?: string;
  role?: string;
  machine_name?: string;
  state: CrewRemovalSessionState;
  machine_offline?: boolean;
  open_requests?: number;
}

export interface CrewRemovalThread {
  thread_id: number;
  subject: string;
  plan_object: CrewRemovalPlanObject;
  plan_key: string;
  open_requests?: number;
  has_external_participants?: boolean;
}

export interface CrewRemovalPreview {
  crew_id: number;
  crew_name: string;
  structure_id: number;
  structure_name: string;
  active_crew_count: number;
  waiting_removal: boolean;
  stopping_sessions: readonly CrewRemovalSession[] | null;
  freed_sessions: readonly CrewRemovalSession[] | null;
  closing_threads: readonly CrewRemovalThread[] | null;
  detached_threads: readonly CrewRemovalThread[] | null;
  pending_agreements: number;
  open_requests: number;
  scheduled_wakeups: number;
  offline_machines: readonly string[] | null;
}

export interface RemoveCrewBody {
  reason?: string;
  apply_now?: boolean;
}

export interface RemovalPreviewItem {
  title: string;
  detail: string;
  warn: boolean;
}

export interface RemovalPreviewSection {
  kind: 'stopping' | 'freed' | 'closing' | 'detached';
  heading: string;
  items: RemovalPreviewItem[];
}

export interface RemovalPreviewModel {
  sections: RemovalPreviewSection[];
  counters: string[];
  offlineNote: string;
  emptyNote: string;
  localFilesNote: string;
}

const STATE_KEYS: Record<CrewRemovalSessionState, string> = {
  active: 'structures.removal_state_active',
  asleep: 'structures.removal_state_asleep',
  launching: 'structures.removal_state_launching',
};

export function isWaitingRemoval(crew: Pick<Crew, 'waiting_change'> | null | undefined): boolean {
  return crew?.waiting_change?.gesture === 'remove';
}

export function archiveMode(crews: readonly Pick<Crew, 'id' | 'name'>[]): 'direct' | 'with_only_crew' | 'blocked' {
  if (crews.length === 0) return 'direct';
  if (crews.length === 1) return 'with_only_crew';
  return 'blocked';
}

export function buildRemoveBody(reason: string, applyNow: boolean): RemoveCrewBody {
  const trimmed = reason.trim().slice(0, REMOVAL_REASON_MAX);
  return trimmed ? { reason: trimmed, apply_now: applyNow } : { apply_now: applyNow };
}

function sessionStateText(state: string): string {
  return Object.hasOwn(STATE_KEYS, state) ? tp(STATE_KEYS[state as CrewRemovalSessionState]) : state;
}

function formatSession(session: CrewRemovalSession): RemovalPreviewItem {
  const seat = session.seat_name || session.seat || '';
  const who = session.role || session.handle || '';
  const title = seat || who || (session.session_id ? `#${session.session_id}` : session.action_id ? `#${session.action_id}` : '—');
  const helper = session.counts_for_name || session.counts_for || '';
  const parts: string[] = [];
  if (helper) parts.push(tp('structures.removal_helps', { seat: helper }));
  if (seat && who) parts.push(who);
  if (session.state) parts.push(sessionStateText(session.state));
  if (session.machine_name) parts.push(session.machine_name);
  if (session.machine_offline) parts.push(tp('structures.removal_machine_offline'));
  if ((session.open_requests ?? 0) > 0) parts.push(tn('structures.removal_open_requests', session.open_requests!));
  return {
    title,
    detail: parts.join(' · '),
    warn: Boolean(session.machine_offline || (session.open_requests ?? 0) > 0),
  };
}

function formatThread(thread: CrewRemovalThread): RemovalPreviewItem {
  const title = thread.subject || `#${thread.thread_id}`;
  const parts: string[] = [];
  if (thread.plan_object === 'template') parts.push(tp('structures.temporary'));
  if (thread.has_external_participants) parts.push(tp('structures.removal_external_participants'));
  if ((thread.open_requests ?? 0) > 0) parts.push(tn('structures.removal_open_requests', thread.open_requests!));
  return {
    title,
    detail: parts.join(' · '),
    warn: Boolean(thread.has_external_participants || (thread.open_requests ?? 0) > 0),
  };
}

export function removalPreviewModel(preview: CrewRemovalPreview): RemovalPreviewModel {
  const stopping = preview.stopping_sessions || [];
  const freed = preview.freed_sessions || [];
  const closing = preview.closing_threads || [];
  const detached = preview.detached_threads || [];
  const offline = preview.offline_machines || [];

  const sections: RemovalPreviewSection[] = [];
  if (stopping.length) {
    sections.push({
      kind: 'stopping',
      heading: tp('structures.removal_stopping_title', { count: stopping.length }),
      items: stopping.map(formatSession),
    });
  }
  if (freed.length) {
    sections.push({
      kind: 'freed',
      heading: tp('structures.removal_freed_title', { count: freed.length }),
      items: freed.map(formatSession),
    });
  }
  if (closing.length) {
    sections.push({
      kind: 'closing',
      heading: tp('structures.removal_closing_title', { count: closing.length }),
      items: closing.map(formatThread),
    });
  }
  if (detached.length) {
    sections.push({
      kind: 'detached',
      heading: tp('structures.removal_detached_title', { count: detached.length }),
      items: detached.map(formatThread),
    });
  }

  const counters: string[] = [];
  if (preview.pending_agreements > 0) counters.push(tn('structures.removal_pending_agreements', preview.pending_agreements));
  if (preview.open_requests > 0) counters.push(tn('structures.removal_open_requests', preview.open_requests));
  if (preview.scheduled_wakeups > 0) counters.push(tn('structures.removal_scheduled_wakeups', preview.scheduled_wakeups));

  const offlineNote = offline.length
    ? tn('structures.removal_offline_machines', offline.length, { names: listed(offline) })
    : '';
  const emptyNote = !sections.length && !counters.length && !offlineNote
    ? tp('structures.removal_nothing_affected')
    : '';

  return {
    sections,
    counters,
    offlineNote,
    emptyNote,
    localFilesNote: tp('structures.removal_local_files_note'),
  };
}
