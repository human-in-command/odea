// @ts-check

/**
 * @typedef {import('./session-row-pure.js').SessionLine} SessionLine
 */

/**
 * @typedef {object} HandoffRef
 * @property {number} id
 * @property {string} state
 * @property {boolean} [has_note]
 * @property {{name?: string, ended_at?: string|null}|null} [successor]
 * @property {{name?: string}|null} [previous]
 * @property {{state?: string}|null} [feedback]
 * @property {string} [end_mode]
 * @property {string|null} [reason]
 * @property {string|null} [seen_at]
 * @property {string} [trigger_kind]
 * @property {string} [trigger]
 * @property {number|null} [triggered_context]
 * @property {number|null} [triggered_threshold]
 * @property {string|null} [done_at]
 * @property {string|null} [abandoned_at]
 */

/**
 * @typedef {object} AbandonedHandoff
 * @property {string} state
 * @property {string|null} [reason]
 * @property {{name?: string, ended_at?: string|null}|null} [successor]
 * @property {{name?: string}|null} [previous]
 * @property {string|null} [done_at]
 * @property {string|null} [abandoned_at]
 * @property {string} [trigger_kind]
 */

/**
 * @typedef {object} SpawnOffer
 * @property {string} machine
 * @property {string} tool
 * @property {boolean} [browse]
 * @property {{browse?: boolean}|null} [capabilities]
 * @property {Array.<string|{name?: string, path?: string}>} [repositories]
 */

/**
 * @typedef {object} HandoffBatchResult
 * @property {number} session_id
 * @property {boolean} ok
 * @property {string|null} [line]
 * @property {string|null} [reason]
 * @property {string|null} [code]
 */

import { tn, tp } from '../i18n/i18n-pure.js';

const ACTIVE_ONES = ['handoff_note', 'launch'];

// Trim whitespace and trailing periods so "{raison}." never renders as "..".
/** @param {string|null|undefined} reason @returns {string} */
function normalizeAbandonReason(reason) {
  const cleaned = String(reason || '').trim().replace(/\.+$/, '').trim();
  return cleaned || '?';
}

/** @param {HandoffRef|null|undefined} r @returns {HandoffRef|null} */
function isActive(r) { return r && ACTIVE_ONES.includes(r.state) ? r : null; }

/**
 * @param {{ended_at?: string|null, state?: string|null, handing_over?: boolean, handoff?: {state?: string}|null}|null|undefined} s
 * @returns {boolean}
 */
export function isHandingOverSession(s) {
  if (!s || typeof s !== 'object' || s.ended_at || s.state === 'ended') return false;
  if (s.handing_over === true) return true;
  const st = s.handoff && s.handoff.state;
  return st === 'handoff_note' || st === 'launch';
}

/**
 * @param {{ended_at?: string|null, state?: string|null, handing_over?: boolean, handoff?: {state?: string}|null}|null|undefined} s
 * @returns {boolean}
 */
export function showsHandingOverBadge(s) {
  return isHandingOverSession(s) && !(s && s.state === 'will_not_answer');
}

/** @param {HandoffRef|null|undefined} r @returns {r is HandoffRef} */
function marked(r) { return !!(r && r.state === 'done' && !(r.successor && r.successor.ended_at)); }

/**
 * @param {SessionLine|null|undefined} s
 * @returns {boolean}
 */
export function isCreditPausedSession(s) {
  if (!s || typeof s !== 'object') return false;
  if (s.delivery_blocked === 'turn') return true;
  const reason = s.answer && s.answer.reason;
  return s.state === 'will_not_answer' && (reason === 'subscription_paused' || reason === 'subscription_suspended');
}

/**
 * @param {SessionLine|null|undefined} s
 * @returns {{label: string, desactive: boolean, aide: string}|null}
 */
export function handoffItem(s) {
  if (!s || s.ended_at) return null;
  const r = s.handoff;
  const active = isActive(r);
  if (active) {
    return { label: tp('rl.in_progress'), desactive: true,
      aide: tp(active.state === 'handoff_note' ? 'rl.in_progress_tip' : 'rl.declared_tip') };
  }
  if (marked(r)) {
    return { label: tp('rl.done'), desactive: true,
      aide: tp('rl.done_by', { nom: (r.successor && r.successor.name) || tp('rl.its_relay') }) };
  }
  return { label: tp('gs.handoff'), desactive: false, aide: tp('gs.handoff_tip') };
}

/**
 * @param {SessionLine|null|undefined} s
 * @returns {{label: string, desactive: boolean, aide: string}|null}
 */
export function handoffNoteItem(s) {
  const r = s && s.handoff;
  if (!r || !r.has_note) return null;
  return { label: tp('rl.read_handoff'), desactive: false,
    aide: r.successor ? tp('rl.taken_over_by', { nom: r.successor.name }) : tp('rl.what_relay_gets') };
}

/**
 * @param {Array.<{id: number, subject?: string|null}>|null|undefined} threads
 * @returns {string|null}
 */
export function handoffNoteThreadsText(threads) {
  const list = Array.isArray(threads) ? threads : [];
  if (!list.length) return null;
  const quoted = list.slice(0, 12).map((f) => `#${f.id}${f.subject ? ` ${tp('ev.quoted', { texte: f.subject })}` : ''}`);
  const remainder = list.length > 12 ? tp('rl.and_more', { n: list.length - 12 }) : '';
  return tp('rl.threads_taken_over', { n: list.length, fils: quoted.join(', '), reste: remainder });
}

// Hide abandoned tag once seen in "For You".
/**
 * @param {HandoffRef|null|undefined} r
 * @returns {{texte: string, titre: string}|null}
 */
export function handoffTag(r) {
  if (!r) return null;
  if (r.state === 'handoff_note') {
    return { texte: tp('rl.handoff_requested'), titre: tp('rl.handoff_writing', { n: r.id }) };
  }
  if (r.state === 'launch') {
    return { texte: tp('rl.relay_launched'), titre: tp('rl.handoff_declaring', { n: r.id }) };
  }
  if (r.state === 'hibernated') {
    return { texte: tp('wh.badge'), titre: tp('wh.wake_tip') };
  }
  if (r.state === 'done') {
    const name = (r.successor && r.successor.name) || tp('rl.its_relay');
    const silent = r.feedback && r.feedback.state === 'silent';
    return { texte: tp('rl.done_by_short', { nom: name }) + (silent ? tp('rl.silent_relay_suffix') : ''), titre: silent
      ? tp('rl.silent_relay_tip', { nom: name })
      : r.end_mode === 'marked' ? tp('rl.outside_tip') : tp('rl.passed_to_relay_tip') };
  }
  if (r.state === 'abandoned' && !r.seen_at) {
    return { texte: tp('rl.abandoned'), titre: tp('rl.abandoned_tip', { raison: normalizeAbandonReason(r.reason) }) };
  }
  return null;
}

/**
 * @param {SessionLine|null|undefined} s
 * @returns {string|null}
 */
export function successorOf(s) {
  return s && s.takeover_of ? tp('rl.relay_of', { nom: s.takeover_of.name || `n° ${s.takeover_of.id}` }) : null;
}

/**
 * @param {SessionLine} s
 * @param {{outilNom?: string, modele?: string, effort?: string}|null} [choice]
 * @returns {string}
 */
export function handoffEffect(s, choice = null) {
  const f = /** @type {{mode?: string, via?: string, reason?: string}} */ ((s && s.end) || {});
  let after;
  if (f.mode === 'process' && f.via === 'launch') after = tp('rl.then_ended');
  else if (f.mode === 'odea_only') after = tp('rl.then_closed');
  else after = tp('rl.then_marked');
  const toolName = (choice && choice.outilNom) || s.tool || '?';
  const details = [toolName];
  if (choice && choice.modele) details.push(tp('ev.model_of', { modele: choice.modele === '__outil__' ? tp('ev.tool_default_short') : choice.modele }));
  if (choice && choice.effort) details.push(tp('ev.effort_of', { effort: choice.effort }));
  const key = isCreditPausedSession(s) ? 'rl.effect_paused' : 'rl.effect';
  return tp(key, { machine: s.machine || '?', details: details.join(', '), apres: after });
}

/** @param {string|null|undefined} p @returns {string} */
function normalizePath(p) {
  let c = String(p || '').trim().replace(/\\/g, '/').toLowerCase();
  while (c.length > 1 && c.endsWith('/') && !/^[a-z]:\/$/.test(c)) c = c.slice(0, -1);
  return c;
}

/** @param {string} pathNorm @param {string} repoNorm @returns {boolean} */
function pathMatchesRepo(pathNorm, repoNorm) {
  if (!pathNorm || !repoNorm) return false;
  return pathNorm === repoNorm || pathNorm.endsWith(`/${repoNorm}`);
}

/**
 * @param {string|{name?: unknown, path?: unknown}|null|undefined} entry
 * @param {string} repoNorm
 * @returns {boolean}
 */
function offerRepoMatches(entry, repoNorm) {
  if (!repoNorm) return false;
  if (typeof entry === 'string') {
    return pathMatchesRepo(normalizePath(entry), repoNorm);
  }
  if (!entry || typeof entry !== 'object') return false;
  const nameNorm = typeof entry.name === 'string' ? normalizePath(entry.name) : '';
  const pathNorm = typeof entry.path === 'string' ? normalizePath(entry.path) : '';
  return nameNorm === repoNorm || pathMatchesRepo(pathNorm, repoNorm);
}

/**
 * @param {SpawnOffer[]|null|undefined} offers
 * @param {SessionLine|null|undefined} s
 * @returns {SpawnOffer[]}
 */
export function sessionHandoffOffers(offers, s) {
  if (!s || !s.machine) return [];
  const repoRaw = typeof s.repo === 'string' ? s.repo.trim() : '';
  const repoNorm = repoRaw && repoRaw !== 'aucun' ? normalizePath(repoRaw) : '';
  const hasFolder = !!s.has_folder;
  return (offers || []).filter((o) => {
    if (!o || o.machine !== s.machine || !o.tool) return false;
    if (hasFolder && (o.browse || o.capabilities?.browse)) return true;
    if (!Array.isArray(o.repositories)) return false;
    return o.repositories.some((entry) => offerRepoMatches(entry, repoNorm));
  });
}

// Empty body inherits tool/model/effort from the previous session.
/**
 * @param {{outilInitial?: string, outil?: string, modele?: string, effort?: string}} [choice]
 * @returns {{tool?: string, model?: string, reasoning?: string}}
 */
export function handoffBodyUI({ outilInitial: initialTool, outil: tool, modele: model, effort } = {}) {
  const body = {};
  const o = typeof tool === 'string' ? tool.trim() : '';
  const init = typeof initialTool === 'string' ? initialTool.trim() : '';
  if (o && o !== init) body.tool = o;
  if (model === '__outil__') body.model = '';
  else if (typeof model === 'string' && model.trim()) body.model = model.trim();
  if (typeof effort === 'string' && effort.trim()) body.reasoning = effort.trim();
  return body;
}

/** @param {number} n @returns {string} */
export function abandonsTitle(n) { return n > 1 ? tp('rl.abandoned_many') : tp('rl.abandoned_one'); }

/**
 * @param {AbandonedHandoff[]} list
 * @returns {string}
 */
export function handoffTitle(list) {
  const silentOnes = list.filter((r) => r.state === 'done').length;
  if (!silentOnes) return abandonsTitle(list.length);
  if (silentOnes === list.length) return silentOnes > 1 ? tp('rl.silent_many') : tp('rl.silent_one');
  return tp('rl.to_check');
}

/**
 * @param {AbandonedHandoff} r
 * @returns {string}
 */
export function abandonLine(r) {
  const name = (r.previous && r.previous.name) || tp('rl.the_session');
  if (r.state === 'done') {
    return tp('rl.silent_line', { releve: (r.successor && r.successor.name) || '?', nom: name });
  }
  return tp('rl.abandoned_line', { nom: name, raison: normalizeAbandonReason(r.reason) });
}

/**
 * @param {AbandonedHandoff} r
 * @returns {string|null|undefined}
 */
export function handoffDate(r) { return r.state === 'done' ? r.done_at : r.abandoned_at; }

// Server rejects handoff batches larger than 10.
export const HANDOFF_BATCH_MAX = 10;

/**
 * @param {SessionLine|null|undefined} s
 * @returns {string|null}
 */
export function noHandoffCause(s) {
  if (!s || s.ended_at) return tp('rl.ended');
  const it = handoffItem(s);
  // `handoffItem` is null only for an ended or unknown session, both excluded above.
  if (!it || !it.desactive) return null;
  return isActive(s.handoff) ? tp('rl.in_progress_short') : tp('rl.done_lower');
}

/**
 * @param {SessionLine[]|null} chosenOnes
 * @param {number} [max]
 * @returns {{parties: SessionLine[], exclues: Array.<{s: SessionLine, raison: string}>, tooMany: boolean, desactive: boolean, libelle: string, titre: string}}
 */
export function handoffBatch(chosenOnes, max = HANDOFF_BATCH_MAX) {
  const parts = []; const excludedOnes = [];
  for (const s of chosenOnes || []) {
    const cause = noHandoffCause(s);
    if (cause) excludedOnes.push({ s, raison: cause }); else parts.push(s);
  }
  const tooMany = parts.length > max;
  return {
    parties: parts, exclues: excludedOnes, tooMany, desactive: !parts.length || tooMany,
    libelle: tooMany ? tp('rl.lot_too_many', { max, n: parts.length }) : tp('rl.lot_label'),
    titre: tooMany ? tp('rl.lot_too_many_tip', { max, n: parts.length - max })
      : !parts.length ? tp('rl.lot_none_tip')
        : tp('rl.lot_tip', { sessions: tn('rev.n_sessions', parts.length) }),
  };
}

/**
 * @param {number} n
 * @param {number} [pausedCount]
 * @returns {string}
 */
export function batchHandoffEffect(n, pausedCount = 0) {
  if (pausedCount > 0 && pausedCount >= n) {
    return n > 1 ? tp('rl.lot_effect_paused_many', { n }) : tp('rl.lot_effect_paused_one');
  }
  if (pausedCount > 0) {
    return tp('rl.lot_effect_mixed', { n, paused: pausedCount });
  }
  return n > 1 ? tp('rl.lot_effect_many', { n }) : tp('rl.lot_effect_one', { n });
}

/**
 * @param {SessionLine|null|undefined} s
 * @returns {string}
 */
export function shortHandoffEffect(s) {
  const f = /** @type {{mode?: string, via?: string, reason?: string}} */ ((s && s.end) || {});
  const paused = isCreditPausedSession(s);
  if (f.mode === 'process' && f.via === 'launch') return tp(paused ? 'rl.court_paused_ended' : 'rl.court_ended');
  if (f.mode === 'odea_only') return tp(paused ? 'rl.court_paused_closed' : 'rl.court_closed');
  return tp(paused ? 'rl.court_paused_marked' : 'rl.court_marked');
}

/**
 * @param {HandoffBatchResult|null|undefined} r
 * @returns {string}
 */
export function handoffResult(r) {
  if (r && r.ok) return r.line || tp('rl.requested_lower');
  const why = String((r && (r.reason || r.code)) || tp('rl.refused_short')).replace(/\.$/, '');
  return tp('rl.refused', { why });
}

// Automatic hibernation or handoff must never be labeled as requested by a human.
/**
 * @param {HandoffRef|AbandonedHandoff|null|undefined} r
 * @param {string} who
 * @param {string} agoText
 * @returns {string}
 */
export function handoffMetaLine(r, who, agoText) {
  if (r && r.trigger_kind === 'hibernate') return tp('pt.auto_hibernate_meta', { ago: agoText });
  if (r && r.trigger_kind === 'auto') return tp('pt.auto_handoff_meta', { ago: agoText });
  return tp('pt.requested_by', { qui: who, ago: agoText });
}
