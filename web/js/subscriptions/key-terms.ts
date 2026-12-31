import { api, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { action } from '../machines/machines.ts';
import { refreshPlans } from '../plans/plans.ts';
import { subscriptionShortName } from '../plans/subscription-models-pure.ts';
import type { Reply, SubAccount } from './subscriptions-drawer.ts';

type Field = 'unused_credit' | 'at_zero';

const CHOICES: Record<Field, {label: string, options: Array<[string|null, string]>}> = {
  unused_credit: {
    label: 'abonnements.unused_credit',
    options: [[null, 'abonnements.terms_not_said'], ['lost', 'abonnements.unused_credit_lost'], ['kept', 'abonnements.unused_credit_kept']],
  },
  at_zero: {
    label: 'abonnements.at_zero',
    options: [[null, 'abonnements.terms_not_said'], ['stops', 'abonnements.at_zero_stops'], ['bills', 'abonnements.at_zero_bills']],
  },
};

function choiceRow(field: Field, c: SubAccount, name: string, all: HTMLButtonElement[], msg: HTMLElement, onReload: () => Promise<void>): HTMLElement {
  const {label, options} = CHOICES[field];
  const current = c[field] ?? null;
  const buttons: HTMLButtonElement[] = options.map(([value, key]) => {
    const on = current === value;
    const button = h('button', {
      type: 'button', class: on ? 'on' : null, 'data-value': value ?? '', 'aria-pressed': String(on), text: tp(key),
    });
    button.addEventListener('click', () => on || action(all, msg, async () => {
      const body = {unused_credit: c.unused_credit ?? null, at_zero: c.at_zero ?? null, [field]: value};
      await (api('POST', `/api/v3/ui/tool-accounts/${c.id}/key-terms`, body) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/key-terms'>>);
      refreshPlans();
    }, onReload));
    return button;
  });
  all.push(...buttons);
  return h('div', { class: 'sp-tier sp-terms' },
    h('span', { class: 'sp-h', text: tp(label) }),
    h('div', { class: 'sp-seg', role: 'group', 'aria-label': tp('abonnements.terms_aria', {choice: tp(label), account: name}) }, buttons));
}

export function keyTermsSection(c: SubAccount, all: SubAccount[], msg: HTMLElement, onReload: () => Promise<void>): HTMLElement|null {
  if (c.type !== 'api') return null;
  const name = subscriptionShortName(c, all);
  const buttons: HTMLButtonElement[] = [];
  return h('div', { class: 'sp-dr-sec sp-dr-terms' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_terms') })),
    choiceRow('unused_credit', c, name, buttons, msg, onReload),
    choiceRow('at_zero', c, name, buttons, msg, onReload),
    c.at_zero === 'bills' ? h('p', { class: 'faint', role: 'note', text: tp('abonnements.at_zero_bills_note') }) : null);
}
