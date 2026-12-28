import { isHibernatedSession } from './warm-hibernate-pure.ts';
import type { SessionLine } from './session-row-pure.ts';

export type SessionOpenThread = {
  id: number,
  subject?: string|null,
  participating: boolean,
  by_session?: boolean
};

export type ThreadParticipant = {
  agent_type?: string,
  session_id?: number|null,
  session_code?: string|null,
  handle?: string|null,
  name?: string|null,
  display_name?: string|null,
  user_id?: number|null,
  is_me?: boolean|undefined,
  is_mine?: boolean|undefined,
  external?: boolean,
  role?: string
};

export type ThreadRow = {
  id: number,
  subject: string,
  state: string,
  scope?: string|null,
  participants?: Array<ThreadParticipant> | null,
  me_participant?: boolean|undefined,
  created_by_me?: boolean|undefined,
  created_by?: {handle?: string|null, name?: string|null, display_name?: string|null, external?: boolean}|null,
  last_activity_at?: string|null
};

export type SessionActionContext = {
  apres?: (() => void)|null,
  openThread?: (() => void)|null,
  addToThread?: (() => void)|null,
  renommer?: (() => void)|null,
  effort?: (() => void)|null,
  relayer?: (() => void)|null,
  passation?: (() => void)|null,
  bienvenue?: (() => void)|null,
  retirer?: (() => void)|null,
  retirerAide?: string|null,
  terminer?: (() => void)|null,
  agent?: unknown,
  code?: string|null
};

export type MenuItem = {
  label: string,
  desactive: boolean,
  aide: string,
  action?: (() => void)|null,
  danger?: boolean
};

export type KnownUser = {
  id?: number|null,
  login?: string|null,
  display_name?: string|null
};

import { tn, tp } from '../i18n/i18n-pure.js';
import { handoffNoteItem, handoffItem } from './handoff-pure.ts';
import { FAMILIES, TOOLS } from '../core/tools.ts';

const HUMAN = 'human';

export function openThreads(s: SessionLine|null|undefined): SessionOpenThread[] {
  return ((s && s.threads && s.threads.open) || []).filter((f) => f.participating);
}

const VIA: Record<string, string> = { launch: 'gs.via_launch', key: 'gs.via_key', pid: 'gs.via_pid' };

// Server sends reason_code, never prose; translate to reader's language here.
const CAUSE: Record<string, string> = { session_ended: 'gs.already_ended_long' };

// Follow server end.mode rather than ended_at: hibernated sessions remain endable.
export function endEffect(s: SessionLine|null|undefined): {mode: string, actif: boolean, court: string, long: string} {
  if (!s) return { mode: 'none', actif: false, court: 'impossible',
    long: tp('gs.fin_unknown_long') };
  if (s.requested_end) return { mode: 'requested', actif: false, court: tp('gs.end_requested'),
    long: tp('gs.end_requested_long') };
  const f = (s.end || { mode: 'none' }) as {mode?: string, via?: string, reason_code?: string};
  // Only leave threads joined by session; agent-level rows remain.
  const n = openThreads(s).filter((x) => x.by_session !== false).length;
  const leaves = n ? tp('gs.will_leave', { n, fils: tn('gs.n_open_threads', n) }) : '';
  if (f.mode === 'process') {
    return { mode: 'process', actif: true, court: tp('gs.fin_process_short'),
      long: tp('gs.fin_process', { via: f.via && VIA[f.via] ? tp(VIA[f.via]) : (f.via || tp('gs.via_host')), quitte: leaves }) };
  }
  if (f.mode === 'odea_only') {
    return { mode: 'odea_only', actif: true, court: tp('gs.fin_agora_short'),
      long: tp('gs.fin_agora', { quitte: leaves }) };
  }
  return { mode: 'none', actif: false, court: 'impossible',
    long: tp((f.reason_code && CAUSE[f.reason_code]) || 'gs.fin_impossible') };
}

export function endText(e: {mode: string, actif: boolean, long: string}): string {
  return e.actif || e.mode === 'requested' ? e.long : tp('gs.impossible_colon', { raison: e.long });
}

export function canEndEffect(e: {actif?: boolean}|null|undefined): boolean {
  return !!(e && e.actif);
}

// Function so language changes after module load take effect.
const fullAgent = () => tp('gs.agent_entier');

function item(label: string, action: (() => void)|null|undefined, help: string|null|undefined, cause: string|null|undefined, extra?: {danger?: boolean}|null): MenuItem {
  return cause || !action
    ? { label, desactive: true, aide: cause || tp('gs.unavailable_here'), ...extra }
    : { label, desactive: false, aide: help ?? '', action, ...extra };
}

// Unknown tool falls back to its own family; effort_tool names spawn-configured families.
export function noHotEffortCause(tool: string|null|undefined): string {
  const family = (tool && TOOLS[tool] && TOOLS[tool].family) || tool || '';
  const name = FAMILIES[family] && FAMILIES[family].effort_tool;
  return name
    ? tp('gs.effort_at_launch', { outil: name })
    : tp('gs.effort_at_launch_model');
}

export function sessionItems(s: SessionLine|null|undefined, ctx: SessionActionContext): Array<MenuItem|'-'> {
  const agent = !!ctx.agent;
  const terminated = !!(s && s.ended_at);
  // Hibernated sessions also set ended_at; show wake-on-message reason instead of "ended".
  const sleeping = isHibernatedSession(s);
  const closedCause = sleeping ? tp('ra.why_hibernated') : tp('ra.why_ended');
  const unknownOne = !s && !agent ? tp('ra.why_unknown') : null;
  const cause = (extra?: string|null): string|null => (agent ? fullAgent() : terminated ? closedCause : extra || null);
  const items: Array<MenuItem|'-'> = [];
  items.push(item(tp('gs.open_thread_with'), ctx.openThread, tp('gs.open_thread_tip'),
    cause()));
  items.push(item(tp('gs.add_to_thread'), ctx.addToThread, tp('gs.add_to_thread_tip'),
    cause(unknownOne)));
  const code = s ? s.code : ctx.code;
  items.push(item(tp('gs.rename'), ctx.renommer, tp('gs.rename_tip'),
    cause(code ? null : tp('gs.no_code'))));
  items.push(item(tp('gs.change_effort'), ctx.effort, tp('gs.change_effort_tip'),
    cause(!s ? unknownOne : !s.hot_effort ? noHotEffortCause(s.tool)
      : s.requested_effort ? tp('gs.change_requested') : null)));
  const handoff = s && !terminated && !agent ? handoffItem(s) : null;
  if (s && handoff && !handoff.desactive) {
    items.push(item(handoff.label, ctx.relayer, handoff.aide,
      s.requested_end ? tp('gs.no_relay_end_requested') : null));
  }
  else if (handoff) items.push(handoff);
  else items.push(item(tp('gs.handoff'), null, null, cause(unknownOne)));
  const handoffNote = s && !agent ? handoffNoteItem(s) : null;
  if (handoffNote) items.push(item(handoffNote.label, ctx.passation, handoffNote.aide, null));
  items.push(item(tp('gs.welcome_read'), ctx.bienvenue, tp('gs.welcome_read_tip'),
    agent ? fullAgent() : unknownOne));
  items.push(agent
    ? item(tp('gs.remove_from_thread'), ctx.retirer, tp('gs.remove_agent_tip'), null)
    : item(tp('gs.remove_from_thread'), ctx.retirer,
      ctx.retirerAide || tp('gs.remove_tip'),
      ctx.retirer ? null : tp('gs.remove_outside')));
  items.push('-');
  // Follow server end.mode rather than ended_at: hibernated sessions remain endable.
  if (agent) {
    items.push(item(tp('gs.end_session'), null, null, fullAgent(), { danger: true }));
  } else {
    const e = endEffect(s);
    items.push(item(tp('gs.end_session'), ctx.terminer, e.long, e.actif ? null : endText(e), { danger: true }));
  }
  return items;
}

export function threadSessionItems(s: SessionLine|null|undefined, ctx: SessionActionContext = {}): Array<MenuItem|'-'> {
  const agent = !!ctx.agent;
  const terminated = !!(s && s.ended_at);
  const items: Array<MenuItem|'-'> = [];
  if (!agent && !terminated && s && ctx.relayer && !s.requested_end) {
    const handoff = handoffItem(s);
    if (handoff && !handoff.desactive) {
      items.push(item(handoff.label, ctx.relayer, tp('gs.handoff_here_tip'), null));
    }
  }
  const handoffNote = s && !agent && ctx.passation ? handoffNoteItem(s) : null;
  if (handoffNote && !handoffNote.desactive) {
    items.push(item(handoffNote.label, ctx.passation, handoffNote.aide, null));
  }
  const code = s ? s.code : ctx.code;
  if (!agent && !terminated && code && ctx.renommer) {
    items.push(item(tp('gs.rename_short'), ctx.renommer, tp('gs.rename_role_tip'), null));
  }
  if (ctx.retirer) {
    items.push(item(tp('gs.remove_from_thread'), ctx.retirer,
      agent ? tp('gs.remove_agent_short') : tp('gs.remove_continue_tip'), null));
  }
  // End requires the session row; omit when missing after a failed/empty read (#2086).
  if (!agent && s && !terminated && ctx.terminer) {
    const e = endEffect(s);
    if (e.actif) {
      if (items.length) items.push('-');
      items.push(item(tp('gs.end_session'), ctx.terminer, e.court, null, { danger: true }));
    }
  }
  return items;
}

export function isMyLine(t: ThreadRow|null|undefined, p: ThreadParticipant|null, me: KnownUser|null = null): boolean {
  if (!p || p.agent_type !== HUMAN || p.external) return false;
  if (typeof p.is_me === 'boolean') return p.is_me;
  if (t && t.scope === 'team') {
    if (!t.me_participant) return false;
    if (me) {
      if (p.user_id != null && me.id != null) return Number(p.user_id) === Number(me.id);
      const login = (me.login || '').trim().toLowerCase();
      if (login) {
        const handleUser = String(p.handle || '').split('@')[0].trim().toLowerCase();
        const nameLow = String(p.name || '').trim().toLowerCase();
        if (handleUser && handleUser === login) return true;
        if (nameLow && nameLow === login) return true;
        return false;
      }
      const dn = (me.display_name || '').trim().toLowerCase();
      if (dn) {
        return String(p.display_name || p.name || '').trim().toLowerCase() === dn;
      }
    }
    return true;
  }
  return true;
}

export function canRemoveParticipant(t: ThreadRow|null|undefined, p: ThreadParticipant|null, me: KnownUser|null = null, ownSession: boolean|null = null): boolean {
  if (!t || !p || t.state === 'archived' || p.agent_type === HUMAN) return false;
  if (typeof p.is_mine === 'boolean' && p.is_mine) return true;
  if (ownSession) return true;
  if (typeof t.created_by_me === 'boolean') return t.created_by_me;
  if (t.scope !== 'team') return true;
  const creatorPart = (t.participants || []).find((q) => q && q.role === 'creator');
  if (creatorPart && isMyLine(t, creatorPart, me)) return true;
  const cb = t.created_by;
  if (cb && typeof cb === 'object' && me) {
    if (cb.external) return false;
    const login = (me.login || '').trim().toLowerCase();
    if (login) {
      const cbHandleUser = String(cb.handle || '').split('@')[0].trim().toLowerCase();
      const cbName = String(cb.name || '').trim().toLowerCase();
      if ((cbHandleUser && cbHandleUser === login) || (cbName && cbName === login)) return true;
    }
    const dn = (me.display_name || '').trim().toLowerCase();
    if (dn && String(cb.display_name || cb.name || '').trim().toLowerCase() === dn) return true;
  }
  return false;
}

export function humanItems(t: ThreadRow|null|undefined, quit: (() => void)|null): MenuItem[] {
  return [item(tp('gs.leave_thread'), quit,
    tp('gs.leave_tip'),
    t && t.state === 'archived' ? tp('gs.thread_archived') : null, { danger: true })];
}

// Closed thread itself is excluded whether sessions are read before or after closing.
export function orphanSessions(t: ThreadRow|null|undefined, sessions: SessionLine[]|null): SessionLine[] {
  if (!t || !sessions) return [];
  const shares = (t.participants || []).filter((p) => p.agent_type !== HUMAN);
  const ids = new Set(shares.filter((p) => p.session_id != null).map((p) => p.session_id));
  const agents = new Set(shares.filter((p) => p.session_id == null && p.handle).map((p) => p.handle));
  return sessions.filter((s) => !s.ended_at && (ids.has(s.id) || agents.has(s.handle))
    && !openThreads(s).some((f) => f.id !== t.id));
}

// Require both human selection and active endability; never end automatically.
export function toTerminate(sessions: SessionLine[]|null, checkedOnes: Set<number>): SessionLine[] {
  return (sessions || []).filter((s) => checkedOnes.has(s.id) && endEffect(s).actif);
}

export function refSession(s: SessionLine|null|undefined): string|null {
  return s && s.handle && s.code ? `${s.handle}#${s.code}` : null;
}

export function addableThreads(threadList: ThreadRow[]|null, s: SessionLine|null|undefined): Array<{id: number, subject: string}> {
  const already = new Set(openThreads(s).map((f) => f.id));
  const here = (t: ThreadRow) => (t.participants || []).some((p) => p.agent_type !== HUMAN
    && s && p.handle === s.handle && p.session_code === s.code);
  return (threadList || []).filter((t) => t.state === 'open' && !already.has(t.id) && !here(t))
    .sort((a, b) => String(b.last_activity_at || '').localeCompare(String(a.last_activity_at || '')))
    .map((t) => ({ id: t.id, subject: t.subject }));
}

export function oneToOneThread(threadList: ThreadRow[]|null, handle: string, code: string|null): ThreadRow|null {
  return (threadList || []).find((t) => {
    const ps = t.participants || [];
    return ps.length === 2
      && ps.some((p) => p.agent_type === HUMAN)
      && ps.some((p) => p.agent_type !== HUMAN && p.handle === handle
        && (code ? p.session_code === code : !p.session_code));
  }) || null;
}
