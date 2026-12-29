
import { h } from '../core/core.ts';
import { blockCommentButtonState, remarksLabel, statusClass, verdictButtonTitle , captionCorrected, titleCorrected } from './decks-pure.ts';
import { correctButton } from './decks-screen-correction.ts';
import { choicesElsewhere, recommendedKey } from './decks-answer-pure.ts';
import { diagramRanks, followVerdicts, recommendedCounts, rowText } from './decks-table-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { ic } from './decks-screen-shared.ts';

export type DeckBlock = import('./decks-screen-shared.ts').DeckBlock;
export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type TableGroup = import('./decks-table-pure.ts').TableGroup;

export type TableContext = Pick<DeckDeps, 'state' | 'brs' | 'choose' | 'decide' | 'openBlockModal' | 'readOnlyReasonFor' | 'propositionsMark' | 'canCorrect' | 'correctDialog'> & {
   decideMany: (verdicts: ReturnType<typeof followVerdicts>) => unknown,
 };

function rowOf(ctx: TableContext, b: DeckBlock, group: TableGroup, ranks: Map<number, number>) {
  const { state, brs, choose, decide, openBlockModal, readOnlyReasonFor, propositionsMark, canCorrect, correctDialog } = ctx;
  const { title, line, more } = rowText(b, ranks.get(b.id));
  const roReason = readOnlyReasonFor(b);
  const advised = recommendedKey(b);
  const elsewhere = choicesElsewhere(state.doc);
  const open = h('button', { class: 'trv-trow-t', type: 'button', title: tp('te.read_full'), dataset: { f: `t${b.id}` } },
    h('span', { class: `trv-trow-title${titleCorrected(b) || captionCorrected(b) ? ' trv-corr-all' : ''}`, text: title }),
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
    x.addEventListener('click', (ev: MouseEvent) => { choose(b.id, false); decide(b.id, c.key, false, ev.detail > 0); });
    return h('td', { class: 'trv-tcell' }, x);
  });
  const row = h('tr', { class: `trv-trow${state.current === b.id ? ' foc' : ''}`, dataset: { bloc: b.id, f: `c${b.id}` }, tabindex: '-1' },
    h('th', { class: 'trv-trow-h', scope: 'row' }, open,
      note ? h('div', { class: 'cmp-stat', role: 'alert', text: note }) : null),
    cells,
    h('td', { class: 'trv-trow-end' }, correctButton(b, canCorrect, correctDialog), propositionsMark(b), remark));
  row.addEventListener('click', (ev: MouseEvent) => {
    if (!((ev.target as Element).closest('button, a'))) choose(b.id, false);
  });
  return row;
}

function tableOf(ctx: TableContext, rows: DeckBlock[], all: DeckBlock[], group: TableGroup) {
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

export function createDeckTable({
  state, brs, choose, decide, decideMany, openBlockModal, readOnlyReasonFor, propositionsMark, canCorrect, correctDialog,
}: TableContext) {
  const ctx = { state, brs, choose, decide, decideMany, openBlockModal, readOnlyReasonFor, propositionsMark, canCorrect, correctDialog };
  const drawTable = (rows: DeckBlock[], all: DeckBlock[], group: TableGroup) => tableOf(ctx, rows, all, group);
  return { drawTable };
}
