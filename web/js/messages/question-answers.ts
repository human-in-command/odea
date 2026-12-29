import { h } from '../core/core.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  buildEachAnswerView,
  type EachAnswerEntryView,
  type EachPersonView,
  type QuestionAnswerState,
} from './question-answers-pure.ts';

export type EachAnswerVariant = 'active' | 'thread' | 'past';

export interface EachAnswerRenderOptions {
  variant: EachAnswerVariant;
  optionTexts?: unknown;
  formatTime: (iso: string) => string;
  renderOptionText?: (text: string) => Node | Node[] | string;
}

function answerEntryEl(entry: EachAnswerEntryView, opts: EachAnswerRenderOptions): HTMLElement {
  const timeText = entry.answeredAt ? opts.formatTime(entry.answeredAt) : '';
  const optionsRow = entry.options.length
    ? h('div', { class: 'qa-each-opts' },
      entry.options.map((opt) => h('span', { class: 'qa-each-opt' },
        h('span', { class: 'qa-each-opt-k', text: opt.letter }),
        opt.label
          ? h('span', { class: 'qa-each-opt-l' }, opts.renderOptionText ? opts.renderOptionText(opt.label) : opt.label)
          : null)))
    : null;
  return h('li', { class: 'qa-each-item' },
    h('div', { class: 'qa-each-item-head' },
      h('strong', { class: 'qa-each-who', text: entry.name }),
      entry.automatic ? h('span', { class: 'qa-each-auto', text: tp('qa.automatic') }) : null,
      timeText ? h('time', { class: 'qa-each-time', datetime: entry.answeredAt, text: timeText }) : null),
    optionsRow,
    entry.text ? h('div', { class: 'qa-each-text', text: entry.text }) : null);
}

function peopleGroupEl(cls: string, labelKey: string, people: readonly EachPersonView[]): HTMLElement | null {
  if (!people.length) return null;
  const names = people.map((p) => p.name).filter(Boolean).join(', ');
  if (!names) return null;
  return h('div', { class: `qa-each-group ${cls}` },
    h('span', { class: 'qa-each-label', text: tn(labelKey, people.length) }),
    ' ',
    h('span', { class: 'qa-each-people', text: names }));
}

export function eachAnswerStateEl(
  state: QuestionAnswerState | null | undefined,
  opts: EachAnswerRenderOptions,
): HTMLElement | null {
  const view = buildEachAnswerView(state, opts.optionTexts);
  if (!view) return null;

  const progress = view.expectedCount > 0
    ? h('span', { class: 'qa-each-count', text: tp('qa.progress', { answered: view.answeredCount, expected: view.expectedCount }) })
    : null;

  const head = h('div', { class: 'qa-each-head' },
    h('span', { class: 'qa-each-title', text: tp('qa.each_title') }),
    progress,
    h('span', {
      class: 'qa-each-badge' + (view.settled ? ' is-settled' : ''),
      text: tp(view.settled ? 'qa.status_settled' : 'qa.status_waiting'),
    }));

  const answersList = view.answers.length
    ? h('ul', { class: 'qa-each-list' }, view.answers.map((entry) => answerEntryEl(entry, opts)))
    : (view.settled ? h('p', { class: 'qa-each-empty', text: tp('qa.no_answers') }) : null);

  const metaRows = [
    view.settled ? null : peopleGroupEl('qa-each-missing', 'qa.missing_label', view.missing),
    peopleGroupEl('qa-each-closed', 'qa.closed_label', view.closed),
    peopleGroupEl('qa-each-left', 'qa.left_label', view.left),
  ].filter(Boolean);

  return h('div', {
    class: `qa-each qa-each--${opts.variant}` + (view.settled ? ' is-settled' : ''),
    role: 'region',
    'aria-label': tp('qa.each_aria'),
  },
  head,
  answersList,
  metaRows.length ? h('div', { class: 'qa-each-meta' }, ...metaRows) : null);
}
