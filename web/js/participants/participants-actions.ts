
import type { Reply } from '../../../tests/front/types/api.generated.js';
export type ThreadView = import('./participants.ts').ThreadView;
export type Participant = import('./participants.ts').Participant;
export type OffersData = import('./participant-picker.ts').OffersData;
export type Candidates = import('./participant-picker.ts').Candidates;
export type Strip = HTMLElement & { focusGeste: () => void };
export type PulseItems = Reply<'GET /api/v3/pulse'>['items'];
export type PulseAgent = NonNullable<PulseItems>[number];
export type PulseSession = NonNullable<PulseAgent['sessions']>[number];
export type Listening = { state: PulseAgent['state'], last_seen_at: PulseAgent['last_seen_at'],
  sessions: Map<number, PulseSession> };

import { $, $$, all, api, SESSION_STATE, sessionState, h, navigate, agoView, HUMAN_TYPE,
  doSessionName } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { blockedText, POLL_DELAY_MS } from '../core/core-pure.ts';
import { sessionAnswerLine } from '../sessions/session-answer-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { notePulseClock, getCurrentUser, threadId } from '../shell/state.js';
import { joinedSinceRead, keepListening, listeningFor, participantKey } from './listening-pure.ts';
import { participantsWindow, openNewThread } from './participant-picker.ts';
import { teamCandidates } from '../core/layouts.ts';
import { strip, orphelinesStrip, handoffNoteStrip, handoffStrip, renameStrip, terminateStrip,
  threadSessionItems, readSessions, forgetSessions } from '../sessions/session-actions.ts';
import { canRemoveParticipant, orphanSessions } from '../sessions/session-actions-pure.ts';
import { showsHandingOverBadge } from '../sessions/handoff-pure.ts';
export type ActionSession = import('../sessions/session-actions-core.ts').ActionSession;
import { reasonCounter, validCause, CAUSE_MAX } from './departure-pure.ts';
import { t as tr } from '../i18n/i18n.js';

export { openNewThread };

const cacheLaunch: Map<number, { at: number, data: OffersData }> = new Map();

export async function readLaunch(tid: number, force?: boolean): Promise<OffersData | null> {
  const c = cacheLaunch.get(tid);
  if (!force && c && Date.now() - c.at < 10000) return c.data;
  try {
    const data = ((await api('GET', `/api/v3/ui/threads/${tid}/launch`)) as OffersData);
    cacheLaunch.set(tid, { at: Date.now(), data });
    return data;
  } catch (e) { return c ? c.data : null; }
}

/** In a team thread, includes team members and lent agents (`dispo:<n>`, never a machine). */
function openAdd(t: ThreadView, initialDoor: string | null = null) {
  const tid = t.id;
  const team = t.scope === 'team' && t.team ? t.team : null;
  const own = () => ((api('GET', `/api/v3/ui/threads/${tid}/candidates`)) as Promise<Candidates>);
  const withTeam = async () => {
    const lender = (team as NonNullable<ThreadView['team']>);
    const parts = t.participants || [];
    const humans = parts.filter((p) => p.agent_type === HUMAN_TYPE).map((p) => p.name).filter(Boolean);
    const agents = parts.filter((p) => p.agent_type !== HUMAN_TYPE);
    const [mine, teamAgents] = await Promise.all([own(), teamCandidates(lender.id, humans, agents)]);
    return { sessions: mine.sessions, agents: [], teamAgents, unread: mine.unread };
  };
  participantsWindow({
    mode: 'ajout', tid, subject: t.subject, inThread: tp('cp.this_thread'),
    team: !!team,
    threadParticipants: t.participants || [],
    initialDoor: initialDoor,
    candidats: team ? withTeam : own,
    readOffers: (force: boolean | undefined) => readLaunch(tid, force),
    launch: (body) => api('POST', `/api/v3/ui/threads/${tid}/launch`, body),
    onLaunched: () => readLaunch(tid, true),
    afterLaunches: () => readLaunch(tid, true),
  }).open();
}

export function addButton(t: ThreadView) {
  return h('button', { class: 'ppl-add-btn ppl-manage ppl-launch-live', type: 'button',
    text: tr('threads.add'), title: tp('ppl.launch_or_invite'),
    onclick: () => openAdd(t, 'lancer') });
}

let threadStrip: { tid: number, el: Strip } | null = null;

export function attachThreadStrip(tid: number, zone: HTMLElement) {
  if (threadStrip && threadStrip.tid === tid) {
    zone.appendChild(threadStrip.el);
    zone.hidden = false;
  } else {
    threadStrip = null;
  }
}

export function closeStrip() {
  if (!threadStrip) return;
  const zone = threadStrip.el.parentElement;
  threadStrip.el.remove();
  if (zone) zone.hidden = true;
  threadStrip = null;
}

export function setStrip(tid: number, el: Strip) {
  closeStrip();
  threadStrip = { tid, el };
  const zone = $('.thread-people .ppl-confirme');
  if (!zone) return;
  zone.appendChild(el);
  zone.hidden = false;
  el.focusGeste();
}

// Proposes ending sessions left with no open thread after closing; nothing is pre-checked or ended without confirmation.
export async function orphelinesEndPropose(t: ThreadView) {
  let r;
  try { r = await readSessions(true); } catch (e) { return; }
  const orphelines = orphanSessions(t, (r.data && r.data.sessions) || []);
  if (!orphelines.length) return;
  setStrip(t.id, orphelinesStrip(orphelines, { fermer: closeStrip, apres: () => { forgetSessions(); } }));
}

// Reads session actions from GET /api/v3/ui/sessions (not the thread view).
export async function participantActions(t: ThreadView, p: Participant) {
  const after = () => { forgetSessions(); };
  let s = null;
  if (p.session_id != null) {
    try { s = (await readSessions()).parId.get(p.session_id) || null; } catch (e) { s = null; }
  }
  const base = p.handle || (s && s.handle) || p.name || '';
  const ref = p.session_code ? (base ? `${base}#${p.session_code}` : p.session_code) : base;
  const canRemove = canRemoveParticipant(t, p, getCurrentUser(), s != null);
  const withdraw = canRemove ? () => setStrip(t.id, strip({
    titre: tp('ppl.remove_title', { nom: doSessionName(p) }),
    texte: p.session_id != null ? tp('ppl.remove_text') : tp('ppl.remove_agent_text'),
    bouton: tp('gs.remove_from_thread'), danger: true,
    envoyer: async () => {
      await api('POST', `/api/v3/ui/threads/${t.id}/participants/removal`, { participant: ref });
      return null;
    },
    fermer: closeStrip, apres: after })) : null;
  if (p.session_id == null) {
    return { title: tp('ppl.this_agent', { nom: doSessionName(p) }), items: threadSessionItems(null, { agent: true, retirer: withdraw }) };
  }
  // A stub with the identity fields only: renameStrip reads just those.
  const view = s || (({ id: p.session_id, handle: base, code: p.session_code, role: p.session_role }) as ActionSession);
  const putDown = (el: Strip) => setStrip(t.id, el);
  return {
    title: doSessionName(p),
    items: threadSessionItems(s, {
      code: p.session_code,
      renommer: (s && p.session_code) ? () => setStrip(t.id, renameStrip(view, { fermer: closeStrip, apres: after })) : null,
      relayer: s ? () => setStrip(t.id, handoffStrip(s, { fermer: closeStrip, apres: after })) : null,
      passation: s && (s.handoff || s.relais) ? () => setStrip(t.id, handoffNoteStrip(s, { fermer: closeStrip })) : null,
      retirer: withdraw,
      // `s` is null when the read failed: threadSessionItems then offers no "end" (#2086).
      terminer: () => putDown(terminateStrip([(s as import('../sessions/session-actions-core.ts').ActionSession)], { fermer: closeStrip, apres: after,
        complement: tp('ppl.end_complement', { geste: tp('gs.remove_from_thread') }) })),
    }),
  };
}

// Reason field is offered but optional when leaving a thread.
export function leaveStrip(t: ThreadView) {
  const field = h('input', { type: 'text', class: 'gs-field', maxlength: CAUSE_MAX,
    placeholder: tp('ppl.leave_ph'),
    'aria-label': tp('ppl.leave_aria'),
    'aria-describedby': `ppl-quitter-n-${t.id}` });
  const counter = h('span', { class: 'gs-counter', id: `ppl-quitter-n-${t.id}`, text: reasonCounter('') });
  const el = strip({
    titre: tp('ppl.leave_title'),
    texte: tp('ppl.leave_text'),
    champ: h('div', { class: 'gs-cause' }, field, counter),
    bouton: tp('gs.leave_thread'), danger: true,
    envoyer: async () => {
      const r = validCause(field.value);
      await api('POST', `/api/v3/ui/threads/${t.id}/leave`, r.ok ? { reason: r.texte } : {});
      return null;
    },
    fermer: closeStrip,
    apres: () => { navigate('/threads'); } });
  const go = $('.gs-strip-act .btn:last-child', el);
  field.addEventListener('input', () => {
    counter.textContent = reasonCounter(field.value);
  });
  field.addEventListener('keydown', (ev: KeyboardEvent) => { if (ev.key === 'Enter' && !go.disabled) go.click(); });
  return el;
}

export type ListeningRead = { asked: Set<string>, agents: Map<string, Listening> };
let listening: import('./listening-pure.ts').ThreadListening<ListeningRead> | null = null;

function findAgentListening(handle: string, sessionId: number | null) {
  const agentsListening = listeningFor(listening, threadId)?.agents;
  if (!agentsListening) return null;
  const direct = agentsListening.get(handle);
  if (direct) return direct;
  if (sessionId != null) {
    for (const a of agentsListening.values()) {
      if (a.sessions && a.sessions.has(sessionId)) return a;
    }
  }
  return null;
}

function listeningLine(handle: string, sessionId: number | null) {
  const a = findAgentListening(handle, sessionId);
  if (!a) return null;
  const ses = sessionId != null ? a.sessions.get(sessionId) : null;
  const view = sessionId != null ? (ses || { state: 'ended' }) : { state: a.state };
  const state = sessionState(view);
  const whenAt = state === 'injoignable' && (ses || sessionId == null) ? agoView(ses || a) : null;
  const blocking = sessionId != null ? blockedText(ses)
    : state === 'injoignable' ? [...a.sessions.values()].map(blockedText).find(Boolean) || null : null;
  // one state, its reason: a session that will not answer for now says why (#895).
  const answer = sessionId != null ? sessionAnswerLine(ses && ses.answer) : null;
  const handingOver = !!(ses && showsHandingOverBadge(ses));
  return { etat: handingOver ? 'passation' : state, blocage: blocking,
    texte: tp('ppl.state_of', { etat: handingOver ? tp('core.st_passation') : SESSION_STATE[state] }) + (whenAt ? ` · ${whenAt}` : '') +
      (answer ? `\n${answer}` : '') + (blocking ? `\n${blocking}` : '') };
}

// Updates listening marks in place so the open fold and card DOM stay intact.
export function updateMarksListening() {
  const card = $('.thread-people');
  const read = listeningFor(listening, threadId);
  if (!card || !read) return;
  let joined = false;
  $$('.ppl[data-h]', card).forEach((chip: HTMLElement) => {
    const point = $('.lm', chip);
    if (!point) return;
    if (chip.dataset.hibernated === '1') {
      point.className = 'lm hibernated';
      chip.title = chip.dataset.titre || '';
      return;
    }
    const handle = chip.dataset.h || '';
    const sessionId = chip.dataset.s ? Number(chip.dataset.s) : null;
    const listed = sessionId != null && !!findAgentListening(handle, sessionId)?.sessions.has(sessionId);
    const unread = joinedSinceRead(read.asked, participantKey(handle, sessionId), listed);
    joined ||= unread;
    const line = unread ? null : listeningLine(handle, sessionId);
    point.className = line ? `lm ${line.etat}` : 'lm';
    chip.title = chip.dataset.titre + (line ? `\n${line.texte}` : '');
    let blocked = $('.ppl-blocked', chip);
    if (!line || !line.blocage) { if (blocked) blocked.remove(); return; }
    if (!blocked) { blocked = h('div', { class: 'ppl-blocked' }); chip.appendChild(blocked); }
    blocked.textContent = line.blocage;
  });
  // The next read asks with these participants on the card, so it ends the rereads.
  if (joined) readListening();
}

export async function readListening() {
  const asked = threadId;
  if (asked == null) return;
  const onCard = new Set(Array.from($$('.thread-people .ppl[data-h]'), (chip: HTMLElement) =>
    participantKey(chip.dataset.h || '', chip.dataset.s ? Number(chip.dataset.s) : null)));
  let pulse;
  try { pulse = await all(unfilteredPath(`/api/v3/pulse?thread=${asked}`), { delayMs: POLL_DELAY_MS }); } catch (e) { return; }
  if (!pulse.complete) return;
  notePulseClock(pulse.page);
  const m = new Map();
  for (const a of pulse.items) {
    m.set(a.handle, { state: a.state, last_seen_at: a.last_seen_at,
      sessions: new Map((a.sessions || []).map((s: PulseSession) => [s.session_id, s])) });
  }
  listening = keepListening(listening, asked, threadId, { asked: onCard, agents: m });
  updateMarksListening();
}
