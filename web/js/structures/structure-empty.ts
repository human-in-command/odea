import { h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';

const STEPS = ['seats', 'lines', 'validate'] as const;

const waiting = (key: string, extra: string): HTMLElement =>
  h('button', { type: 'button', class: `btn ${extra}`.trim(), disabled: true, text: tp(key) });

function adding(onAdd: () => Promise<void>): unknown[] {
  const failed = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
  let sending = false;
  const button = h('button', { type: 'button', class: 'btn primary', text: tp('structures.add_seat'), onclick: () => {
    if (sending) return;
    sending = true;
    button.disabled = true;
    failed.textContent = '';
    onAdd().catch(() => {
      sending = false;
      button.disabled = false;
      failed.textContent = tp('structures.problem_failed');
    });
  } }) as HTMLButtonElement;
  return [button, failed];
}

export function emptySheet(onAdd: (() => Promise<void>) | null, shelf: readonly unknown[] = []): HTMLElement {
  const archived = shelf.length ? h('div', { class: 'st-shelved' }, ...shelf) : null;
  const title = h('div', { class: 'st-title' }, h('h1', { text: tp('structures.new_name') }),
    h('span', { class: 'st-status', text: tp('structures.status_draft') }));
  if (!onAdd) return h('div', { class: 'st-blank' }, title, h('p', { class: 'st-note', text: tp('structures.desktop_only') }), archived);
  return h('div', { class: 'st-blank' }, title,
    h('div', { class: 'st-acts' }, waiting('structures.save', 'small'), waiting('structures.validate', 'small')),
    h('div', { class: 'st-start' },
      h('span', { class: 'st-start-you', text: tp('structures.party_owner') }),
      h('span', { class: 'st-start-thread', text: tp('structures.first_thread') }),
      h('div', { class: 'st-start-seat' },
        h('h2', { text: tp('structures.first_seat') }),
        h('p', { text: tp('structures.first_seat_note') }),
        adding(onAdd))),
    h('ol', { class: 'st-steps' }, STEPS.map((step, index) => h('li', {},
      h('b', { 'aria-hidden': 'true', text: String(index + 1) }),
      h('span', {}, h('strong', { text: tp(`structures.step_${step}`) }), ` ${tp(`structures.step_${step}_text`)}`)))),
    waiting('structures.paste_plan', 'st-paste'), archived);
}
