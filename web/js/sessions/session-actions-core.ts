import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';
import type { SessionLine } from './session-row-pure.ts';

import { $, api, clear, h, doSessionName, all } from '../core/core.ts';
import { errorInfo, errorStatus, formatApiError } from '../core/core-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { toTerminate, endEffect, endText } from './session-actions-pure.ts';

export type ActionSession = SessionLine & {
  session_role?: string, effort?: { level?: string } | null };

export type SessionItem = SessionLine;

export type SessionsRead = { at: number, data: Reply<'GET /api/v3/ui/sessions'>, parId: Map<number, SessionItem> };

export type TerminateResult = { session_id: number, ok: boolean, mode?: string, via?: string, status?: number,
  code?: string, reason?: string };

export type TerminateLine = TerminateResult & { name: string, text: string };

/** A line of an outcome: one session's result. */
export type ResultLine = { name: string, ok: boolean, text: string };

/** A line of the strip's list: what a session gets. */
export type StripLine = { name: string, effect: string, mode: string };

/** What `envoyer` gives back: a sentence, nothing (the strip closes), or the rows of the result (a strip's lines, or the results of an end or a handoff request). */
export type StripResult = ResultLine[] | TerminateLine[] | string | null;

/** A confirmation strip: its root, with the `focusGeste` hook of the menu. */
export type Strip = HTMLDivElement & { focusGeste: () => void };

export type StripOptions = {
  titre: string;
  texte?: string | null;
  lines?: StripLine[] | null;
  champ?: HTMLElement | null;
  bouton: string;
  danger?: boolean;
  sober?: boolean;
  disabled?: boolean;
  envoyer: () => Promise<StripResult>;
  fermer: () => void;
  apres?: ((r?: StripResult) => void) | null;
};

export type CloseOptions = { fermer: () => void, apres?: ((r?: StripResult) => void) | null };

let cache: SessionsRead | null = null;
let inFlight: Promise<SessionsRead> | null = null;
const CACHE_MS = 10000;

function sessionsById(data: Reply<'GET /api/v3/ui/sessions'>): Map<number, SessionItem> {
  return new Map((data.sessions || []).map((s) => ([s.id, s] as const)));
}

export async function readSessions(force?: boolean, opts?: ReadOptions): Promise<SessionsRead> {
  if (!force && cache && Date.now() - cache.at < CACHE_MS) return cache;
  if (inFlight) return inFlight;
  inFlight = (async () => {
    try {
      // Never filtered: gives session state and actions wherever a session appears.
      const data = (
        await api('GET', unfilteredPath('/api/v3/ui/sessions'), undefined, opts)) as Reply<'GET /api/v3/ui/sessions'>;
      cache = { at: Date.now(), data, parId: sessionsById(data) };
      return cache;
    } catch (e) {
      if (cache) return cache;
      throw e;
    } finally { inFlight = null; }
  })();
  return inFlight;
}

export function forgetSessions() { cache = null; }

// Uncached and context-filtered for the Sessions screen list.
export async function readScreenSessions(opts?: ReadOptions): Promise<SessionsRead> {
  const data = (
    await api('GET', '/api/v3/ui/sessions', undefined, opts)) as Reply<'GET /api/v3/ui/sessions'>;
  return { at: Date.now(), data, parId: sessionsById(data) };
}

globalThis.addEventListener('odea:context-filter', () => { cache = null; });

export function strip(o: StripOptions): Strip {
  const status: HTMLElement = h('div', { class: 'gs-status', role: 'status' });
  const list: HTMLUListElement | null = o.lines && o.lines.length
    ? h('ul', { class: 'gs-lines' }, o.lines.map(stripLine)) : null;
  const go: HTMLButtonElement = h('button', { class: 'btn ' + (o.danger ? 'danger' : 'primary') + (o.sober ? ' sober' : ''), type: 'button',
    text: o.bouton, disabled: !!o.disabled });
  const cancel: HTMLButtonElement = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  const el: Strip = h('div', { class: 'gs-strip confirm' + (o.danger ? ' danger' : ''), role: 'group',
    'aria-label': o.titre },
    h('div', { class: 'gs-strip-title' }, h('b', { text: o.titre }),
      o.texte ? h('span', { text: ' ' + o.texte }) : null),
    o.champ || null, list,
    h('div', { class: 'gs-strip-act' }, status, h('span', { class: 'pt-fill' }), cancel, go));
  cancel.addEventListener('click', () => o.fermer());
  let done = false;
  go.addEventListener('click', async () => {
    if (done) { o.fermer(); return; }
    go.disabled = true; cancel.disabled = true; status.textContent = tp('gs.sending_lower');
    status.className = 'gs-status';
    let r: StripResult = null;
    try { r = await o.envoyer(); } catch (e) {
      go.disabled = false; cancel.disabled = false;
      if (errorStatus(e) === 401) { status.textContent = ''; return; }
      status.textContent = formatApiError(e, tp('gs.refused_dot')).why;
      status.className = 'gs-status err';
      return;
    }
    if (r === null || r === undefined) { o.fermer(); if (o.apres) o.apres(); return; }
    done = true;
    if (typeof r === 'string') { status.textContent = r; }
    else {
      const refusal = r.filter((x) => !x.ok).length;
      if (list) clear(list).append(...r.map(resultLine));
      else if (o.champ) o.champ.replaceWith(h('ul', { class: 'gs-lines' }, r.map(resultLine)));
      status.textContent = [r.length - refusal ? tn('gs.n_done', r.length - refusal) : null,
        refusal ? tn('gs.n_refused', refusal) : null].filter(Boolean).join(' · ');
      status.className = 'gs-status' + (refusal ? ' err' : ' ok');
    }
    cancel.hidden = true;
    go.disabled = false;
    go.className = 'btn';
    go.textContent = tp('common.close');
    if (o.apres) o.apres(r);
  });
  el.focusGeste = () => {
    el.scrollIntoView({ block: 'nearest' });
    const field = o.champ && (o.champ.matches('input') ? o.champ : $('input:not([disabled])', o.champ));
    (field || go).focus({ preventScroll: true });
  };
  return el;
}

function stripLine(l: StripLine): HTMLLIElement {
  return h('li', { class: `gs-line ${l.mode || ''}` },
    h('span', { class: 'gs-name', text: l.name }),
    h('span', { class: `gs-effet ${l.mode || ''}`, text: l.effect }));
}

function resultLine(r: ResultLine): HTMLLIElement {
  return h('li', { class: `gs-line ${r.ok ? 'ok' : 'refus'}` },
    h('span', { class: 'gs-name', text: r.name }),
    h('span', { class: `gs-effet ${r.ok ? 'ok' : 'refus'}`, text: r.text }));
}

function resultText(r: TerminateResult): string {
  if (!r.ok) {
    const why = String(r.reason || r.code || tp('rl.refused_short')).replace(/\.$/, '');
    return tp('gs.refused_session', { why });
  }
  if (r.mode === 'odea_only') return tp('gs.closed_in_agora');
  return tp('gs.stop_requested');
}

export async function terminateSessions(sessions: ActionSession[], comment?: string | null): Promise<TerminateLine[]> {
  const body = comment ? { comment } : {};
  if (sessions.length === 1) {
    const s = sessions[0];
    let r: TerminateResult;
    try {
      // Route still returns via; generated API type omits it.
      const a = (
        await api('POST', `/api/v3/ui/sessions/${s.id}/terminate`, body)) as Reply<'POST /api/v3/ui/sessions/{session_id}/terminate'> & { via?: string };
      r = { session_id: s.id, ok: true, mode: a.mode, via: a.via };
    } catch (e) {
      const { status: errStatus, body: errBody } = errorInfo(e);
      if (errStatus === 401 || errStatus === 0) throw e;
      r = { session_id: s.id, ok: false, status: errStatus, code: typeof errBody?.error === 'string' ? errBody.error : undefined,
        reason: (typeof errBody?.why === 'string' && errBody.why) || tp('gs.refused_lower') };
    }
    return [{ ...r, name: doSessionName(s), text: resultText(r) }];
  }
  const byId: Map<number, ActionSession> = new Map(sessions.map((s) => [s.id, s]));
  const batch = (
    await api('POST', '/api/v3/ui/sessions/terminate', { ...body, sessions: sessions.map((s) => s.id) })) as Reply<'POST /api/v3/ui/sessions/terminate'>;
  return (batch.results || []).map((r) => ({ ...r, name: doSessionName(byId.get(r.session_id) || {}),
    text: resultText(r) }));
}

const COMMENT_MAX = 500;

function commentField(): { field: HTMLInputElement, counter: HTMLElement } {
  const field: HTMLInputElement = h('input', { type: 'text', class: 'gs-field', maxlength: COMMENT_MAX,
    placeholder: tp('gs.comment_ph'), 'aria-label': tp('gs.comment_aria'),
    'aria-describedby': 'gs-terminer-n' });
  const counter: HTMLElement = h('span', { class: 'gs-counter', id: 'gs-terminer-n',
    text: `0 / ${COMMENT_MAX}` });
  field.addEventListener('input', () => {
    counter.textContent = `${field.value.length} / ${COMMENT_MAX}`;
  });
  return { field, counter };
}

export function terminateStrip(sessions: ActionSession[], o: CloseOptions & { complement?: string | null }): Strip {
  const lines = sessions.map((s) => {
    const e = endEffect(s);
    return { name: doSessionName(s), effect: endText(e), mode: e.mode };
  });
  const parts = sessions.filter((s) => endEffect(s).actif);
  const one = sessions.length === 1;
  const comment = commentField();
  const b = strip({
    titre: one ? tp('gs.end_one_title', { nom: doSessionName(sessions[0]) })
      : tp('gs.end_n_title', { n: sessions.length, sessions: tn('rev.n_sessions', sessions.length) }),
    texte: o.complement || null,
    champ: h('div', { class: 'gs-cause' }, comment.field, comment.counter),
    lines, danger: true, disabled: !parts.length,
    bouton: one ? tp('gs.end_session_btn') : tp('gs.end_n', { n: parts.length, sessions: tn('rev.n_sessions', parts.length) }),
    envoyer: async () => {
      const r = await terminateSessions(parts, comment.field.value.trim() || null);
      forgetSessions();
      return r;
    },
    fermer: o.fermer, apres: o.apres,
  });
  const go: HTMLButtonElement = ($('.gs-strip-act .btn:last-child', b) as HTMLButtonElement);
  comment.field.addEventListener('keydown',
    (ev) => { if (ev.key === 'Enter' && !go.disabled) go.click(); });
  return b;
}

export function orphelinesStrip(orphans: ActionSession[], o: CloseOptions): Strip {
  const single = orphans.length === 1;
  const checkedOnes: Set<number> = new Set();
  let go: HTMLButtonElement | null = null;
  const update = () => {
    const n = toTerminate(orphans, checkedOnes).length;
    if (go) {
      go.disabled = !n;
      go.textContent = n ? tp('gs.end_n', { n, sessions: tn('rev.n_sessions', n) }) : tp('gs.end_selection');
    }
  };
  const comment = commentField();
  const slots: HTMLElement = h('ul', { class: 'gs-lines gs-cases' }, orphans.map((s) => {
    const e = endEffect(s);
    const prechecked = single && e.actif;
    if (prechecked) checkedOnes.add(s.id);
    const box: HTMLInputElement = h('input', { type: 'checkbox', class: 'ss-slot', disabled: !e.actif, checked: prechecked,
      'aria-label': tp('gs.end_x', { nom: doSessionName(s) }) });
    box.addEventListener('change', () => {
      if (box.checked) checkedOnes.add(s.id); else checkedOnes.delete(s.id);
      update();
    });
    return h('li', { class: `gs-line ${e.mode}` },
      h('label', { class: 'gs-slot-l' }, box, h('span', { class: 'gs-name', text: doSessionName(s) })),
      h('span', { class: `gs-effet ${e.mode}`, text: endText(e) }));
  }));
  const initialN = toTerminate(orphans, checkedOnes).length;
  const el = strip({
    titre: !single
      ? tp('gs.n_no_thread', { n: orphans.length, sessions: tn('rev.n_sessions', orphans.length) })
      : tp('gs.no_thread', { nom: doSessionName(orphans[0]) }),
    texte: single
      ? tp('gs.no_thread_one_text')
      : tp('gs.no_thread_text'),
    champ: single
      ? h('div', { class: 'gs-cause' }, slots)
      : h('div', { class: 'gs-cause' }, comment.field, comment.counter, slots),
    danger: true,
    disabled: !initialN,
    bouton: initialN ? tp('gs.end_n', { n: initialN, sessions: tn('rev.n_sessions', initialN) }) : tp('gs.end_selection'),
    envoyer: async () => {
      const r = await terminateSessions(toTerminate(orphans, checkedOnes),
        comment.field.value.trim() || null);
      forgetSessions();
      return r;
    },
    fermer: o.fermer, apres: o.apres,
  });
  go = ($('.gs-strip-act .btn:last-child', el) as HTMLButtonElement);
  const cancel: HTMLElement | null = ($('.gs-strip-act .btn:nth-last-child(2)', el) as HTMLElement | null);
  if (cancel) cancel.textContent = single ? tp('gs.keep_open') : tp('gs.end_nothing');
  return el;
}
