
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('../core/core-pure.js').ReadOptions} ReadOptions */
/** @typedef {import('./session-actions-pure.js').ThreadRow} ThreadRow */

import { $, api, clear, h, doSessionName, all } from '../core/core.js';
import { formatApiError } from '../core/core-pure.js';
import { unfilteredPath } from '../core/context-filter-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { toTerminate, endEffect, endText } from './session-actions-pure.js';

/**
 * @typedef {import('./session-row-pure.js').SessionLine & {
 *   session_role?: string, effort?: { level?: string } | null }} ActionSession
 */

/**
 * @typedef {import('./session-row-pure.js').SessionLine} SessionItem
 */

/**
 * @typedef {{ at: number, data: Reply<'GET /api/v3/ui/sessions'>, parId: Map<number, SessionItem> }} SessionsRead
 */

/**
 * @typedef {{ session_id: number, ok: boolean, mode?: string, via?: string, status?: number,
 *   code?: string, reason?: string }} TerminateResult
 */

/** @typedef {TerminateResult & { name: string, text: string }} TerminateLine */

/** A line of an outcome: one session's result. @typedef {{ name: string, ok: boolean, text: string }} ResultLine */

/** A line of the strip's list: what a session gets. @typedef {{ name: string, effect: string, mode: string }} StripLine */

/** What `envoyer` gives back: a sentence, nothing (the strip closes), or the rows of the result (a strip's lines, or the results of an end or a handoff request). @typedef {ResultLine[] | TerminateLine[] | string | null} StripResult */

/** A confirmation strip: its root, with the `focusGeste` hook of the menu. @typedef {HTMLDivElement & { focusGeste: () => void }} Strip */

/**
 * @typedef {object} StripOptions
 * @property {string} titre
 * @property {string | null} [texte]
 * @property {StripLine[] | null} [lines]
 * @property {HTMLElement | null} [champ]
 * @property {string} bouton
 * @property {boolean} [danger]
 * @property {boolean} [sober]
 * @property {boolean} [disabled]
 * @property {() => Promise<StripResult>} envoyer
 * @property {() => void} fermer
 * @property {((r?: StripResult) => void) | null} [apres]
 */

/** @typedef {{ fermer: () => void, apres?: ((r?: StripResult) => void) | null }} CloseOptions */

/** @type {SessionsRead | null} */
let cache = null;
/** @type {Promise<SessionsRead> | null} */
let inFlight = null;
const CACHE_MS = 10000;

/**
 * @param {Reply<'GET /api/v3/ui/sessions'>} data
 * @returns {Map<number, SessionItem>}
 */
function sessionsById(data) {
  return new Map((data.sessions || []).map((s) => /** @type {const} */ ([s.id, s])));
}

/**
 * @param {boolean} [force]
 * @param {ReadOptions} [opts]
 * @returns {Promise<SessionsRead>}
 */
export async function readSessions(force, opts) {
  if (!force && cache && Date.now() - cache.at < CACHE_MS) return cache;
  if (inFlight) return inFlight;
  inFlight = (async () => {
    try {
      // Never filtered: gives session state and actions wherever a session appears.
      const data = /** @type {Reply<'GET /api/v3/ui/sessions'>} */ (
        await api('GET', unfilteredPath('/api/v3/ui/sessions'), undefined, opts));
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
/**
 * @param {ReadOptions} [opts]
 * @returns {Promise<SessionsRead>}
 */
export async function readScreenSessions(opts) {
  const data = /** @type {Reply<'GET /api/v3/ui/sessions'>} */ (
    await api('GET', '/api/v3/ui/sessions', undefined, opts));
  return { at: Date.now(), data, parId: sessionsById(data) };
}

globalThis.addEventListener('odea:context-filter', () => { cache = null; });

/**
 * @param {StripOptions} o
 * @returns {Strip}
 */
export function strip(o) {
  /** @type {HTMLElement} */
  const status = h('div', { class: 'gs-status', role: 'status' });
  /** @type {HTMLUListElement | null} */
  const list = o.lines && o.lines.length
    ? h('ul', { class: 'gs-lines' }, o.lines.map(stripLine)) : null;
  /** @type {HTMLButtonElement} */
  const go = h('button', { class: 'btn ' + (o.danger ? 'danger' : 'primary') + (o.sober ? ' sober' : ''), type: 'button',
    text: o.bouton, disabled: !!o.disabled });
  /** @type {HTMLButtonElement} */
  const cancel = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  /** @type {Strip} */
  const el = h('div', { class: 'gs-strip confirm' + (o.danger ? ' danger' : ''), role: 'group',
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
    /** @type {StripResult} */
    let r = null;
    try { r = await o.envoyer(); } catch (e) {
      go.disabled = false; cancel.disabled = false;
      if (e && e.status === 401) { status.textContent = ''; return; }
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

/**
 * @param {StripLine} l
 * @returns {HTMLLIElement}
 */
function stripLine(l) {
  return h('li', { class: `gs-line ${l.mode || ''}` },
    h('span', { class: 'gs-name', text: l.name }),
    h('span', { class: `gs-effet ${l.mode || ''}`, text: l.effect }));
}

/**
 * @param {ResultLine} r
 * @returns {HTMLLIElement}
 */
function resultLine(r) {
  return h('li', { class: `gs-line ${r.ok ? 'ok' : 'refus'}` },
    h('span', { class: 'gs-name', text: r.name }),
    h('span', { class: `gs-effet ${r.ok ? 'ok' : 'refus'}`, text: r.text }));
}

/**
 * @param {TerminateResult} r
 * @returns {string}
 */
function resultText(r) {
  if (!r.ok) {
    const why = String(r.reason || r.code || tp('rl.refused_short')).replace(/^Fin refusée\s*:\s*/, '').replace(/\.$/, '');
    return tp('gs.refused_session', { why });
  }
  if (r.mode === 'odea_only') return tp('gs.closed_in_agora');
  return tp('gs.stop_requested');
}

/**
 * @param {ActionSession[]} sessions
 * @param {string | null} [comment]
 * @returns {Promise<TerminateLine[]>}
 */
export async function terminateSessions(sessions, comment) {
  const body = comment ? { comment } : {};
  if (sessions.length === 1) {
    const s = sessions[0];
    /** @type {TerminateResult} */
    let r;
    try {
      // Route still returns via; generated API type omits it.
      const a = /** @type {Reply<'POST /api/v3/ui/sessions/{session_id}/terminate'> & { via?: string }} */ (
        await api('POST', `/api/v3/ui/sessions/${s.id}/terminate`, body));
      r = { session_id: s.id, ok: true, mode: a.mode, via: a.via };
    } catch (e) {
      if (e.status === 401 || e.status === 0) throw e;
      r = { session_id: s.id, ok: false, status: e.status, code: e.body && e.body.error,
        reason: (e.body && e.body.why) || tp('gs.refused_lower') };
    }
    return [{ ...r, name: doSessionName(s), text: resultText(r) }];
  }
  /** @type {Map<number, ActionSession>} */
  const byId = new Map(sessions.map((s) => [s.id, s]));
  const batch = /** @type {Reply<'POST /api/v3/ui/sessions/terminate'>} */ (
    await api('POST', '/api/v3/ui/sessions/terminate', { ...body, sessions: sessions.map((s) => s.id) }));
  return (batch.results || []).map((r) => ({ ...r, name: doSessionName(byId.get(r.session_id) || {}),
    text: resultText(r) }));
}

const COMMENT_MAX = 500;

/**
 * @returns {{ field: HTMLInputElement, counter: HTMLElement }}
 */
function commentField() {
  /** @type {HTMLInputElement} */
  const field = h('input', { type: 'text', class: 'gs-field', maxlength: COMMENT_MAX,
    placeholder: tp('gs.comment_ph'), 'aria-label': tp('gs.comment_aria'),
    'aria-describedby': 'gs-terminer-n' });
  /** @type {HTMLElement} */
  const counter = h('span', { class: 'gs-counter', id: 'gs-terminer-n',
    text: `0 / ${COMMENT_MAX}` });
  field.addEventListener('input', () => {
    counter.textContent = `${field.value.length} / ${COMMENT_MAX}`;
  });
  return { field, counter };
}

/**
 * @param {ActionSession[]} sessions
 * @param {CloseOptions & { complement?: string | null }} o
 * @returns {Strip}
 */
export function terminateStrip(sessions, o) {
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
  /** @type {HTMLButtonElement} */
  const go = /** @type {HTMLButtonElement} */ ($('.gs-strip-act .btn:last-child', b));
  comment.field.addEventListener('keydown',
    (ev) => { if (ev.key === 'Enter' && !go.disabled) go.click(); });
  return b;
}

/**
 * @param {ActionSession[]} orphans
 * @param {CloseOptions} o
 * @returns {Strip}
 */
export function orphelinesStrip(orphans, o) {
  const single = orphans.length === 1;
  /** @type {Set<number>} */
  const checkedOnes = new Set();
  /** @type {HTMLButtonElement | null} */
  let go = null;
  const update = () => {
    const n = toTerminate(orphans, checkedOnes).length;
    if (go) {
      go.disabled = !n;
      go.textContent = n ? tp('gs.end_n', { n, sessions: tn('rev.n_sessions', n) }) : tp('gs.end_selection');
    }
  };
  const comment = commentField();
  /** @type {HTMLElement} */
  const slots = h('ul', { class: 'gs-lines gs-cases' }, orphans.map((s) => {
    const e = endEffect(s);
    const prechecked = single && e.actif;
    if (prechecked) checkedOnes.add(s.id);
    /** @type {HTMLInputElement} */
    const box = h('input', { type: 'checkbox', class: 'ss-slot', disabled: !e.actif, checked: prechecked,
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
      ? 'Plus personne ne la réveille. La terminer ou la laisser ouverte (écran Sessions) ?'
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
  go = /** @type {HTMLButtonElement} */ ($('.gs-strip-act .btn:last-child', el));
  const cancel = /** @type {HTMLElement | null} */ ($('.gs-strip-act .btn:nth-last-child(2)', el));
  if (cancel) cancel.textContent = single ? 'Garder ouverte' : tp('gs.end_nothing');
  return el;
}
