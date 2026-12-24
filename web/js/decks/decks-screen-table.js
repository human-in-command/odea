/*
 * Odea v2 — the user's interface, decks-screen-table.js: the panels that share their choices,
 * as one table: a row per panel, a column per choice, and "Follow the recommendations".
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { h } from '../core/core.js';
import { blockCommentButtonState, remarksLabel, statusClass, verdictButtonTitle } from './decks-pure.js';
import { choicesElsewhere, recommendedKey } from './decks-answer-pure.js';
import { diagramRanks, followVerdicts, recommendedCounts, rowText } from './decks-table-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { ic } from './decks-screen-shared.js';

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-table-pure.js').TableGroup} TableGroup */

/**
 * @typedef {Pick<DeckDeps, 'state' | 'brs' | 'choose' | 'decide' | 'openBlockModal' | 'readOnlyReasonFor' | 'propositionsMark'> & {
 *   decideMany: (verdicts: ReturnType<typeof followVerdicts>) => unknown,
 * }} TableContext
 */

/** @param {TableContext} ctx @param {DeckBlock} b @param {TableGroup} group @param {Map<number, number>} ranks */
function rowOf(ctx, b, group, ranks) {
  const { state, brs, choose, decide, openBlockModal, readOnlyReasonFor, propositionsMark } = ctx;
  const { title, line, more } = rowText(b, ranks.get(b.id));
  const roReason = readOnlyReasonFor(b);
  const advised = recommendedKey(b);
  const elsewhere = choicesElsewhere(state.doc);
  const open = h('button', { class: 'trv-trow-t', type: 'button', title: tp('te.read_full'), dataset: { f: `t${b.id}` } },
    h('span', { class: 'trv-trow-title', text: title }),
    line ? h('span', { class: 'trv-trow-line', text: line }) : null,
    more ? h('span', { class: 'trv-trow-more', text: tp('te.read_full') }) : null);
  open.addEventListener('click', () => { choose(b.id, false); openBlockModal(b.id); });
  const n = (b.remarks || []).length;
  const rqState = blockCommentButtonState({ readOnlyReason: roReason || undefined, remarkCount: n });
  const remark = h('button', { class: 'trv-rq', type: 'button', disabled: rqState.disabled, title: rqState.title, dataset: { f: `r${b.id}` },
    'aria-label': tp('te.write_block_aria', { id: b.id, rem: remarksLabel(n) }) + (brs.has(b.id) ? tp('te.a_draft_suffix') : '') },
  ic('bulle'), n ? String(n) : null, brs.has(b.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
  remark.addEventListener('click', () => { choose(b.id, false); openBlockModal(b.id); });
  const note = state.notes.get(b.id);
  const cells = group.choices.map((c) => {
    if (elsewhere) {
      return h('td', { class: 'trv-tcell' }, h('span', { class: 'trv-cell-mark', role: 'img', 'aria-label': `${title} : ${c.label}`, text: b.status === c.key ? '●' : '○' }),
        c.key === advised ? h('span', { class: 'trv-cell-reco', title: tp('te.choice_recommended', { label: c.label }), text: '★' }) : null);
    }
    const on = b.status === c.key;
    const reco = c.key === advised;
    const label = reco ? tp('te.choice_recommended', { label: c.label }) : c.label;
    const x = h('button', { class: `trv-cell st-${statusClass(c.key)}${reco ? ' reco' : ''}${on ? ' on' : ''}`, type: 'button',
      'aria-pressed': String(on), 'aria-label': `${title} : ${label}`, disabled: !!roReason || state.sending.has(b.id),
      title: verdictButtonTitle({ choiceLabel: label, isActive: on, readOnlyReason: roReason || undefined }),
      dataset: { f: `s${b.id}-${c.key}` } },
    h('span', { class: 'trv-cell-mark', 'aria-hidden': 'true', text: on ? '●' : '○' }),
    reco ? h('span', { class: 'trv-cell-reco', 'aria-hidden': 'true', text: '★' }) : null);
    x.addEventListener('click', (/** @type {MouseEvent} */ ev) => { choose(b.id, false); decide(b.id, c.key, false, ev.detail > 0); });
    return h('td', { class: 'trv-tcell' }, x);
  });
  const row = h('tr', { class: `trv-trow${state.current === b.id ? ' foc' : ''}`, dataset: { bloc: b.id, f: `c${b.id}` }, tabindex: '-1' },
    h('th', { class: 'trv-trow-h', scope: 'row' }, open,
      note ? h('div', { class: 'cmp-stat', role: 'alert', text: note }) : null),
    cells,
    h('td', { class: 'trv-trow-end' }, propositionsMark(b), remark));
  row.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    if (!(/** @type {Element} */ (ev.target).closest('button, a'))) choose(b.id, false);
  });
  return row;
}

/**
 * The table of a run of panels: `rows`, those the view shows; `all`, those of the group.
 * @param {TableContext} ctx
 * @param {DeckBlock[]} rows
 * @param {DeckBlock[]} all
 * @param {TableGroup} group
 */
function tableOf(ctx, rows, all, group) {
  const { state, readOnlyReasonFor, decideMany } = ctx;
  const ranks = diagramRanks(state.blocks);
  const counts = recommendedCounts(all, group.choices);
  let head = null;
  if (counts.length && !choicesElsewhere(state.doc)) {
    const verdicts = followVerdicts(rows.filter((b) => !readOnlyReasonFor(b)));
    const follow = h('button', { class: 'btn small trv-follow', type: 'button', text: tp('te.follow_reco'),
      disabled: !verdicts.length || verdicts.some((v) => state.sending.has(v.block_id)), dataset: { f: `follow${group.ids[0]}` } });
    follow.addEventListener('click', () => decideMany(verdicts));
    head = h('div', { class: 'trv-table-head' },
      h('span', { class: 'trv-table-counts', text: tp('te.reco_counts', { list: counts.map((c) => `${c.n} × ${c.label}`).join(', ') }) }),
      follow);
  }
  return h('div', { class: 'trv-table-wrap' }, head,
    h('table', { class: 'trv-table' },
      h('thead', {}, h('tr', {},
        h('th', { scope: 'col', text: tp('te.table_panel') }),
        group.choices.map((c) => h('th', { class: 'trv-tcell', scope: 'col', text: c.label })),
        h('td', {}))),
      h('tbody', {}, rows.map((b) => rowOf(ctx, b, group, ranks)))));
}

/**
 * The table of panels that share their choices.
 * @param {TableContext} deps
 */
export function createDeckTable({
  state, brs, choose, decide, decideMany, openBlockModal, readOnlyReasonFor, propositionsMark,
}) {
  const ctx = { state, brs, choose, decide, decideMany, openBlockModal, readOnlyReasonFor, propositionsMark };
  const drawTable = (/** @type {DeckBlock[]} */ rows, /** @type {DeckBlock[]} */ all, /** @type {TableGroup} */ group) => tableOf(ctx, rows, all, group);
  return { drawTable };
}
