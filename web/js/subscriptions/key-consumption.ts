import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { consumptionView } from '../plans/key-consumption-pure.ts';
import type { ConsumptionView, KeyConsumption } from '../plans/key-consumption-pure.ts';

type Account = {consumption?: KeyConsumption|null};

function body(view: ConsumptionView) {
  return [
    view.lines.map((line) => h('span', { class: 'sp-consumption-line' },
      h('span', { text: line.label }), h('b', { text: line.value }))),
    view.unpriced ? h('span', { class: 'sp-consumption-note', text: view.unpriced }) : null,
    view.note ? h('span', { class: 'sp-consumption-note', text: view.note }) : null,
  ];
}

export function consumptionCardBlock(c: Account): HTMLElement|null {
  const view = consumptionView(c.consumption);
  if (!view) return null;
  return h('div', { class: 'sp-consumption' },
    h('span', { class: 'sp-consumption-title', text: tp('abonnements.consumption_title') }),
    body(view));
}

export function consumptionDrawerSection(c: Account): HTMLElement|null {
  const view = consumptionView(c.consumption);
  if (!view) return null;
  return h('div', { class: 'sp-dr-sec sp-consumption' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.consumption_title') })),
    body(view));
}
