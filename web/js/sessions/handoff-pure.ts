import type { SessionLine } from './session-row-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';

export type { SessionLine };

export type HandoffRef = {
  id: number,
  state: string,
  has_note?: boolean,
  successor?: {name?: string, ended_at?: string|null}|null,
  previous?: {name?: string}|null,
  feedback?: {state?: string}|null,
  end_mode?: string,
  reason?: string|null,
  seen_at?: string|null,
  trigger_kind?: string,
  trigger?: string,
  triggered_context?: number|null,
  triggered_threshold?: number|null,
  done_at?: string|null,
  abandoned_at?: string|null
};

export type SpawnOffer = {
  machine: string,
  tool: string,
  browse?: boolean,
  capabilities?: {browse?: boolean}|null,
  repositories?: Array<string|{name?: string, path?: string}>
};

export type HandoffBatchResult = {
  session_id: number,
  ok: boolean,
  line?: string|null,
  reason?: string|null,
  code?: string|null
};

const ACTIVE_ONES = ['handoff_note', 'launch'];

// Trim whitespace and trailing periods so "{raison}." never renders as "..".
function normalizeAbandonReason(reason: string|null|undefined): string {
  const cleaned = String(reason || '').trim().replace(/\.+$/, '').trim();
  return cleaned || '?';
}

function isActive(r: HandoffRef|null|undefined): HandoffRef|null { return r && ACTIVE_ONES.includes(r.state) ? r : null; }

export function isHandingOverSession(s: {ended_at?: string|null, state?: string|null, handing_over?: boolean, handoff?: {state?: string}|null}|null|undefined): boolean {
  if (!s || typeof s !== 'object' || s.ended_at || s.state === 'ended') return false;
  if (s.handing_over === true) return true;
  const st = s.handoff && s.handoff.state;
  return st === 'handoff_note' || st === 'launch';
}

export function showsHandingOverBadge(s: {ended_at?: string|null, state?: string|null, handing_over?: boolean, handoff?: {state?: string}|null}|null|undefined): boolean {
  return isHandingOverSession(s) && !(s && s.state === 'will_not_answer');
}

function marked(r: HandoffRef|null|undefined): r is HandoffRef { return !!(r && r.state === 'done' && !(r.successor && r.successor.ended_at)); }

export function isCreditPausedSession(s: SessionLine|null|undefined): boolean {
  if (!s || typeof s !== 'object') return false;
  if (s.delivery_blocked === 'turn') return true;
  const reason = s.answer && s.answer.reason;
  return s.state === 'will_not_answer' && (reason === 'subscription_paused' || reason === 'subscription_suspended');
}

export function handoffItem(s: SessionLine|null|undefined): {label: string, desactive: boolean, aide: string}|null {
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

export function handoffNoteItem(s: SessionLine|null|undefined): {label: string, desactive: boolean, aide: string}|null {
  const r = s && s.handoff;
  if (!r || !r.has_note) return null;
  return { label: tp('rl.read_handoff'), desactive: false,
    aide: r.successor ? tp('rl.taken_over_by', { nom: r.successor.name }) : tp('rl.what_relay_gets') };
}

export function handoffNoteThreadsText(threads: Array<{id: number, subject?: string|null}>|null|undefined): string|null {
  const list = Array.isArray(threads) ? threads : [];
  if (!list.length) return null;
  const quoted = list.slice(0, 12).map((f) => `#${f.id}${f.subject ? ` ${tp('ev.quoted', { texte: f.subject })}` : ''}`);
  const remainder = list.length > 12 ? tp('rl.and_more', { n: list.length - 12 }) : '';
  return tp('rl.threads_taken_over', { n: list.length, fils: quoted.join(', '), reste: remainder });
}

// Hide abandoned tag once seen in "For You".
export function handoffTag(r: HandoffRef|null|undefined): {texte: string, titre: string}|null {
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

export function successorOf(s: SessionLine|null|undefined): string|null {
  return s && s.takeover_of ? tp('rl.relay_of', { nom: s.takeover_of.name || `n° ${s.takeover_of.id}` }) : null;
}

export function handoffEffect(s: SessionLine, choice: {outilNom?: string, modele?: string, effort?: string}|null = null): string {
  const f = ((s && s.end) || {}) as {mode?: string, via?: string, reason?: string};
  let after: string;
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

function normalizePath(p: string|null|undefined): string {
  let c = String(p || '').trim().replace(/\\/g, '/').toLowerCase();
  while (c.length > 1 && c.endsWith('/') && !/^[a-z]:\/$/.test(c)) c = c.slice(0, -1);
  return c;
}

function pathMatchesRepo(pathNorm: string, repoNorm: string): boolean {
  if (!pathNorm || !repoNorm) return false;
  return pathNorm === repoNorm || pathNorm.endsWith(`/${repoNorm}`);
}

function offerRepoMatches(entry: string|{name?: unknown, path?: unknown}|null|undefined, repoNorm: string): boolean {
  if (!repoNorm) return false;
  if (typeof entry === 'string') {
    return pathMatchesRepo(normalizePath(entry), repoNorm);
  }
  if (!entry || typeof entry !== 'object') return false;
  const nameNorm = typeof entry.name === 'string' ? normalizePath(entry.name) : '';
  const pathNorm = typeof entry.path === 'string' ? normalizePath(entry.path) : '';
  return nameNorm === repoNorm || pathMatchesRepo(pathNorm, repoNorm);
}

export function sessionHandoffOffers(offers: SpawnOffer[]|null|undefined, s: SessionLine|null|undefined): SpawnOffer[] {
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
export function handoffBodyUI({ outilInitial: initialTool, outil: tool, modele: model, effort }: {outilInitial?: string, outil?: string, modele?: string, effort?: string} = {}): {tool?: string, model?: string, reasoning?: string} {
  const body: {tool?: string, model?: string, reasoning?: string} = {};
  const o = typeof tool === 'string' ? tool.trim() : '';
  const init = typeof initialTool === 'string' ? initialTool.trim() : '';
  if (o && o !== init) body.tool = o;
  if (model === '__outil__') body.model = '';
  else if (typeof model === 'string' && model.trim()) body.model = model.trim();
  if (typeof effort === 'string' && effort.trim()) body.reasoning = effort.trim();
  return body;
}

// Server rejects handoff batches larger than 10.
export const HANDOFF_BATCH_MAX = 10;

export function noHandoffCause(s: SessionLine|null|undefined): string|null {
  if (!s || s.ended_at) return tp('rl.ended');
  const it = handoffItem(s);
  // `handoffItem` is null only for an ended or unknown session, both excluded above.
  if (!it || !it.desactive) return null;
  return isActive(s.handoff) ? tp('rl.in_progress_short') : tp('rl.done_lower');
}

export function handoffBatch(chosenOnes: SessionLine[]|null, max: number = HANDOFF_BATCH_MAX): {parties: SessionLine[], exclues: Array<{s: SessionLine, raison: string}>, tooMany: boolean, desactive: boolean, libelle: string, titre: string} {
  const parts: SessionLine[] = []; const excludedOnes: Array<{s: SessionLine, raison: string}> = [];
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

export function batchHandoffEffect(n: number, pausedCount: number = 0): string {
  if (pausedCount > 0 && pausedCount >= n) {
    return n > 1 ? tp('rl.lot_effect_paused_many', { n }) : tp('rl.lot_effect_paused_one');
  }
  if (pausedCount > 0) {
    return tp('rl.lot_effect_mixed', { n, paused: pausedCount });
  }
  return n > 1 ? tp('rl.lot_effect_many', { n }) : tp('rl.lot_effect_one', { n });
}

export function shortHandoffEffect(s: SessionLine|null|undefined): string {
  const f = ((s && s.end) || {}) as {mode?: string, via?: string, reason?: string};
  const paused = isCreditPausedSession(s);
  if (f.mode === 'process' && f.via === 'launch') return tp(paused ? 'rl.court_paused_ended' : 'rl.court_ended');
  if (f.mode === 'odea_only') return tp(paused ? 'rl.court_paused_closed' : 'rl.court_closed');
  return tp(paused ? 'rl.court_paused_marked' : 'rl.court_marked');
}

export function handoffResult(r: HandoffBatchResult|null|undefined): string {
  if (r && r.ok) return r.line || tp('rl.requested_lower');
  const why = String((r && (r.reason || r.code)) || tp('rl.refused_short')).replace(/\.$/, '');
  return tp('rl.refused', { why });
}

// Automatic hibernation or handoff must never be labeled as requested by a human.
