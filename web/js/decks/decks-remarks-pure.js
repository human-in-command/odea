// @ts-check
/*
 * Odea v2 — decks-remarks-pure.js: the threads of remarks on a deck: their resolution, the margins they sit in,
 * and the agent's view of them.
 *
 * Pure logic: neither DOM nor network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { parisDayKey, parisParts } from '../core/formats-pure.js';
import { CITATION_MAX, squeeze, tighten } from './decks-anchors-pure.js';

/** @typedef {import('./decks-blocks-pure.js').BlockRemark} BlockRemark */
/** @typedef {import('./decks-anchors-pure.js').Anchor} Anchor */

/**
 * A remark of a deck, as the document list or a block gives it: its block (null for a global
 * remark), its passage and the state of that passage.
 * @typedef {{ id: number, block?: number | null, body?: string, anchor?: Partial<Anchor> | null, anchor_version?: number | null, anchor_state?: string | null, resolved_at?: string | null, resolved_by?: unknown, author?: unknown, created_at?: string | null, silent?: boolean }} DeckRemark
 */

/**
 * The resolution of a thread of remarks: whether the server can resolve it, whether all of it is
 * resolved, and by whom and when the last one was.
 * @typedef {{ resolvable: boolean, resolved: boolean, resolved_by: unknown, resolved_at: string | null }} ResolutionResult
 */

/**
 * A margin card of the deck: a global remark (`kind` 'global'), a block remark without passage
 * ('bloc'), or a passage with its remarks ('passage'). `key` tells the card, `remarks` lists its
 * remarks in order.
 * @typedef {ResolutionResult & { key: string, kind: string, block: number | null, anchor: Partial<Anchor> | null, state: string | null, version: number | null, remarks: DeckRemark[] }} RemarkThread
 */

/**
 * The top of a margin card and its height, as the placement reads them: `global` for a global
 * card, `active` for the card of the passage being commented.
 * @typedef {{ y: number, h: number, global?: boolean, active?: boolean }} MarginItem
 */

/**
 * The margin cards, in list order (chronological): one per global remark (`global`), one per
 * block remark without passage (`bloc`), one per passage (`passage`): remarks of one block
 * with the same quote (spaces ignored) follow one another, the first on top, the others as
 * replies. The passage takes the anchor and version of the first; it is only changed if all
 * say so.
 * @param {DeckRemark[] | null | undefined} remarks
 * @returns {RemarkThread[]}
 */
export function remarkThreads(remarks) {
  /** @type {RemarkThread[]} */
  const threads = [];
  /** @type {Map<string, RemarkThread>} */
  const byKey = new Map();
  for (const r of remarks || []) {
    if (!r) continue;
    if (r.block == null) { threads.push(newThread(`g${r.id}`, 'global', null, null, null, [r])); continue; }
    const c = r.anchor ? squeeze(r.anchor.quote).t : '';
    if (!c) { threads.push(newThread(`b${r.id}`, 'bloc', r.block, null, null, [r])); continue; }
    const key = `p${r.block}|${c}`;
    let f = byKey.get(key);
    if (!f) {
      f = newThread(key, 'passage', r.block, r.anchor || null, r.anchor_version ?? null, []);
      byKey.set(key, f);
      threads.push(f);
    }
    f.remarks.push(r);
  }
  for (const f of byKey.values()) {
    // The thread card is local to the margin; the anchor state it shows comes from the API.
    const alive = f.remarks.find((r) => r.anchor_state !== 'modified');
    f.state = alive ? (alive.anchor_state || 'intact') : 'modified';
  }
  for (const f of threads) Object.assign(f, resolutionResult(f.remarks));
  return threads;
}


/**
 * A thread of remarks before its resolution is read.
 * @param {string} key
 * @param {string} kind
 * @param {number | null} block
 * @param {Partial<Anchor> | null} anchor
 * @param {number | null} version
 * @param {DeckRemark[]} remarks
 * @returns {RemarkThread}
 */
function newThread(key, kind, block, anchor, version, remarks) {
  return {
    key, kind, block, anchor, state: null, version, remarks,
    resolvable: false, resolved: false, resolved_by: null, resolved_at: null,
  };
}


/**
 * "Resolved": `resolvable`, the server says the state of each remark (v67); `resolved`, all
 * are, by whom and when, the most recent.
 * @param {DeckRemark[] | null | undefined} remarks
 * @returns {ResolutionResult}
 */
export function resolutionResult(remarks) {
  const rs = remarks || [];
  const resolvable = rs.length > 0 && rs.every((r) => r && 'resolved_at' in r);
  const resolved = resolvable && rs.every((r) => !!r.resolved_at);
  /** @type {DeckRemark | null} */
  let latest = null;
  if (resolved) for (const r of rs) if (!latest || String(r.resolved_at) > String(latest.resolved_at)) latest = r;
  return {
    resolvable,
    resolved,
    resolved_by: latest ? latest.resolved_by : null,
    resolved_at: latest ? latest.resolved_at ?? null : null,
  };
}


/**
 * The action of a card, remark by remark: those not already in the targeted state.
 * @param {DeckRemark[] | null | undefined} remarks
 * @param {string} action
 * @returns {number[]}
 */
export function toResolve(remarks, action) {
  return (remarks || []).filter((r) => r && 'resolved_at' in r && (action === 'resolve' ? !r.resolved_at : !!r.resolved_at)).map((r) => r.id);
}


/**
 * @param {string | number} tid
 * @param {string | number} rid
 * @param {string} action
 * @returns {string}
 */
export const resolutionPath = (tid, rid, action) => `/api/v3/ui/threads/${tid}/remarks/${rid}/${action === 'reopen' ? 'reopen' : 'resolve'}`;


/**
 * The folded line of a resolved card; `by`: who resolved it; `whenAt`: the date already put into words.
 * @param {string | null | undefined} by
 * @param {string | null | undefined} whenAt
 * @returns {string}
 */
export const resolvedLabel = (by, whenAt) => (by ? tp('trv.resolved_by', { par: by }) : tp('trv.resolved')) + (whenAt ? ` · ${whenAt}` : '');


/**
 * The body of a remark: its text, and the anchor of the passage it targets if any. Optional
 * `opts` (`silent`, `auto_resume`) for the quiet pass.
 * @param {unknown} text
 * @param {Partial<Anchor> | null | undefined} anchor
 * @param {{ silent?: boolean, auto_resume?: boolean } | null} [opts]
 * @returns {{ body: string, anchor?: Anchor, silent?: boolean, auto_resume?: boolean }}
 */
export function remarkBody(text, anchor, opts = null) {
  /** @type {{ body: string, anchor?: Anchor, silent?: boolean, auto_resume?: boolean }} */
  const body = { body: String(text || '').trim() };
  if (anchor && anchor.quote) body.anchor = { quote: anchor.quote, before: anchor.before || '', after: anchor.after || '' };
  if (opts && opts.silent) body.silent = true;
  if (opts && opts.auto_resume) body.auto_resume = true;
  return body;
}

/**
 * @param {(id: number, anchor: null, text: string) => Promise<any>} send
 * @param {() => void} draw
 * @returns {(id: number, text: string) => Promise<any>}
 */
export function remarkFromFullScreen(send, draw) {
  return (id, text) => send(id, null, text).then((r) => { draw(); return r; });
}


/**
 * @param {Partial<Anchor> | null | undefined} anchor
 * @returns {boolean}
 */
export const quoteTooLong = (anchor) => !!anchor && String(anchor.quote || '').length > CITATION_MAX;


/** @returns {string} */
export const tooLongLabel = () => tp('trv.passage_too_long');


/**
 * @param {number | null | undefined} v
 * @returns {string}
 */
export const modifiedLabel = (v) => (v == null ? '' : tp('trv.since_version', { v }));


/**
 * @param {number} n
 * @returns {string}
 */
export const messagesLabel = (n) => tn('fl.msgs', n);


/**
 * The top of each margin card (same order as `items`): each facing its passage (`y`), global
 * ones on top, none above `floorValue`, `gap` between two. The `active` card is exactly
 * facing; earlier ones go up above it, later ones go down. `keep` (an input open in the
 * active card): it no longer moves when the earlier ones do not fit; they go up in cascade
 * and only those hitting `floorValue` overlap, far from the input.
 * @param {MarginItem[]} items
 * @param {number} floorValue
 * @param {number} [gap]
 * @param {boolean} [keep]
 * @returns {number[]}
 */
export function placeMargin(items, floorValue, gap = 10, keep = false) {
  const order = items.map((x, i) => ({ ...x, i, y: x.global ? floorValue : Math.max(x.y, floorValue) }))
    .sort((a, b) => (!!a.global !== !!b.global ? (a.global ? -1 : 1) : (a.y - b.y) || (a.i - b.i)));
  const tops = order.map((x) => x.y);
  /** @param {number} from */
  const goDown = (from) => {
    for (let k = Math.max(1, from); k < order.length; k++) tops[k] = Math.max(order[k].y, tops[k - 1] + order[k - 1].h + gap);
  };
  const iAt = order.findIndex((x) => x.active);
  if (iAt > 0) {
    goDown(iAt + 1);
    for (let k = iAt - 1; k >= 0; k--) tops[k] = Math.min(order[k].y, tops[k + 1] - order[k].h - gap);
    if (keep) { for (let k = 0; k < iAt && tops[k] < floorValue; k++) tops[k] = floorValue; } else if (tops[0] < floorValue) { tops[0] = floorValue; goDown(1); }
  } else goDown(1);
  /** @type {number[]} */
  const out = new Array(items.length);
  order.forEach((x, k) => { out[x.i] = tops[k]; });
  return out;
}


/**
 * The number of remarks under each title: `titles`, the place of each title in the text
 * (increasing); `positioned`, [{pos, n}]. Before the first title, under the first.
 * @param {number[]} titles
 * @param {{ pos: number, n: number }[] | null | undefined} positioned
 * @returns {number[]}
 */
export function remarksByTitle(titles, positioned) {
  const n = titles.map(() => 0);
  if (!titles.length) return n;
  for (const p of positioned || []) {
    let k = 0;
    while (k + 1 < titles.length && titles[k + 1] <= p.pos) k++;
    n[k] += p.n;
  }
  return n;
}


/**
 * What the agent rereads of a remark (`odea travail lire`, connector): "── remarque #id ·
 * who · HH:MM", the targeted passage ("· passage changed" if it cannot be found), the text.
 * @param {DeckRemark & { author?: { session_role?: string, session_code?: string, handle?: string, name?: string } | null }} r
 * @param {Date} [now]
 * @returns {string[]}
 */
export function agentView(r, now = new Date()) {
  const a = r.author || {};
  const name = a.session_role || a.session_code;
  const who = `${a.handle || a.name || '?'}${name ? ` « ${name} »` : ''}`;
  const d = r.created_at ? new Date(r.created_at) : null;
  let hm = '?';
  if (d && !Number.isNaN(d.getTime())) {
    const p = parisParts(d);
    hm = `${p.hour}:${p.minute}`;
    if (parisDayKey(d) !== parisDayKey(now)) hm = `${p.day}/${p.month} ${hm}`;
  }
  const lines = [`── remarque #${r.id} · ${who} · ${hm}${r.resolved_at ? ' (résolue)' : ''}`];
  if (r.anchor && r.anchor.quote) lines.push(`sur « ${tighten(r.anchor.quote)} »${r.anchor_state === 'modified' ? ' · passage modifié' : ''}`);
  lines.push(r.body || '');
  return lines;
}
