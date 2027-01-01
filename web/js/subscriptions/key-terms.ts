import { api, clear, h } from '../core/core.ts';
import { formatPercent } from '../core/formats-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { action } from '../machines/machines.ts';
import { refreshPlans } from '../plans/plans.ts';
import { subscriptionShortName } from '../plans/subscription-models-pure.ts';
import { creditChange, creditStatus } from './key-credit-pure.ts';
import type { CreditChange } from './key-credit-pure.ts';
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

let creditBlock: {id: string, form: HTMLElement, controls: Array<HTMLButtonElement|HTMLInputElement>}|null = null;

async function saveTerms(c: SubAccount, change: CreditChange & {unused_credit?: string|null, at_zero?: string|null}): Promise<void> {
  const body = {unused_credit: c.unused_credit ?? null, at_zero: c.at_zero ?? null, ...change};
  await (api('POST', `/api/v3/ui/tool-accounts/${c.id}/key-terms`, body) as Promise<Reply<'POST /api/v3/ui/tool-accounts/{account_id}/key-terms'>>);
  refreshPlans();
}

function choiceRow(field: Field, c: SubAccount, name: string, all: Array<HTMLButtonElement|HTMLInputElement>, msg: HTMLElement, onReload: () => Promise<void>): HTMLElement {
  const {label, options} = CHOICES[field];
  const current = c[field] ?? null;
  const buttons: HTMLButtonElement[] = options.map(([value, key]) => {
    const on = current === value;
    const button = h('button', {
      type: 'button', class: on ? 'on' : null, 'data-value': value ?? '', 'aria-pressed': String(on), text: tp(key),
    });
    button.addEventListener('click', () => on || action(all, msg, async () => {
      await saveTerms(c, {[field]: value});
    }, onReload));
    return button;
  });
  all.push(...buttons);
  return h('div', { class: 'sp-tier sp-terms' },
    h('span', { class: 'sp-h', text: tp(label) }),
    h('div', { class: 'sp-seg', role: 'group', 'aria-label': tp('abonnements.terms_aria', {choice: tp(label), account: name}) }, buttons));
}

function creditForm(c: SubAccount, name: string, all: Array<HTMLButtonElement|HTMLInputElement>, onReload: () => Promise<void>): HTMLElement {
  const id = [c.id, c.unused_credit, c.at_zero, c.credit_per_month_usd, c.credit_renews_on, currentAppLanguage()].join('|');
  if (creditBlock?.id !== id) {
    const msg = h('span', { class: 'inv-msg', role: 'status' });
    const aria = (label: string) => tp('abonnements.terms_aria', {choice: tp(label), account: name});
    const amount = h('input', {
      class: 'wh-input', type: 'number', inputmode: 'decimal', min: '0.01', step: 'any', name: 'credit_per_month_usd',
      value: String(c.credit_per_month_usd ?? ''), 'aria-label': aria('abonnements.credit_per_month'),
    });
    const date = h('input', {
      class: 'wh-input', type: 'date', name: 'credit_renews_on',
      value: c.credit_renews_on ?? '', 'aria-label': aria('abonnements.credit_renews_on'),
    });
    const save = h('button', { class: 'btn small', type: 'submit', text: tp('common.save') });
    const controls = [amount, date, save];
    const row = (label: string, input: HTMLElement) => h('div', { class: 'sp-terms' },
      h('span', { class: 'sp-h', text: tp(label) }), input);
    const form = h('form', { class: 'sp-terms' },
      row('abonnements.credit_per_month', amount),
      row('abonnements.credit_renews_on', date),
      h('div', { class: 'wh-actions' }, save, msg));
    form.addEventListener('submit', (ev: Event) => {
      ev.preventDefault();
      const change = creditChange(c, amount.value, date.value);
      if (!change) {
        clear(msg);
        return;
      }
      action(all, msg, async () => {
        await saveTerms(c, change);
        creditBlock = null;
      }, onReload);
    });
    creditBlock = {id, form, controls};
  }
  all.push(...creditBlock.controls);
  return creditBlock.form;
}

function creditLine(c: SubAccount): HTMLElement {
  const {key, percent} = creditStatus(c);
  return h('p', { class: 'faint sp-credit', role: 'note', 'data-credit': '', text: tp(key, {pct: percent == null ? '' : formatPercent(percent, 0)}) });
}

export function keyTermsSection(c: SubAccount, all: SubAccount[], msg: HTMLElement, onReload: () => Promise<void>): HTMLElement|null {
  if (c.type !== 'api') return null;
  const name = subscriptionShortName(c, all);
  const buttons: Array<HTMLButtonElement|HTMLInputElement> = [];
  const lost = c.unused_credit === 'lost';
  return h('div', { class: 'sp-dr-sec sp-dr-terms' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.drawer_terms') })),
    choiceRow('unused_credit', c, name, buttons, msg, onReload),
    choiceRow('at_zero', c, name, buttons, msg, onReload),
    lost ? [creditForm(c, name, buttons, onReload), creditLine(c)] : null,
    c.at_zero === 'bills' ? h('p', { class: 'faint', role: 'note', text: tp('abonnements.at_zero_bills_note') }) : null);
}
