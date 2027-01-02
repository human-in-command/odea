import { clear, errorBox, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { lengthWarning } from '../composer/composer.ts';
import { SYSTEM_REASON_MAX } from './for-you-system-kinds-pure.ts';

export type Option = {
  id: string;
  label: string;
  detail?: string;
  reason?: {field: string, placeholder: string, required?: boolean, always?: boolean};
};

/** The lettered answers of a question, then "Send". */
export function choiceBlock<T extends Option>(options: T[], { held, send }: {held: {id: string|null, reason: string}, send: (option: T, reason: string) => Promise<void>}) {
  const stat = h('div', { class: 'pt-qstat' });
  const button = h('button', { class: 'btn primary', type: 'button', text: tp('pt.send') });
  const reason = h('textarea', { class: 'pt-permission-reason', rows: '2', hidden: true });
  const warning = lengthWarning(reason, SYSTEM_REASON_MAX);
  let inFlight = false;
  const chosen = () => options.find((o) => o.id === held.id);
  const lacksReason = () => !!chosen()?.reason?.required && !reason.value.trim();
  const buttons = options.map((option, i) => h('button', { class: 'pt-copt', type: 'button', 'aria-pressed': 'false' },
    h('span', { class: 'pt-k', text: String.fromCharCode(65 + i) }),
    h('span', { class: 'pt-copt-t' }, h('span', { class: 'pt-copt-l', text: option.label }),
      option.detail ? h('span', { class: 'pt-copt-d', text: option.detail }) : null)));
  const paint = () => {
    buttons.forEach((b, i) => {
      const on = options[i].id === held.id;
      b.classList.toggle('chosen', on);
      b.setAttribute('aria-pressed', String(on));
      b.disabled = inFlight;
    });
    const wanted = chosen()?.reason || options.find((o) => o.reason?.always)?.reason;
    reason.hidden = !wanted;
    reason.placeholder = wanted?.placeholder || '';
    reason.setAttribute('aria-label', wanted?.placeholder || '');
    reason.disabled = inFlight;
    warning.hidden = !wanted;
    warning.refresh();
    button.disabled = inFlight || !chosen() || lacksReason();
  };
  const submit = async () => {
    const option = chosen();
    if (!option || inFlight || lacksReason()) return;
    inFlight = true;
    clear(stat);
    paint();
    try {
      await send(option, option.reason ? reason.value.trim() : '');
    } catch (e) {
      if (errorStatus(e) !== 401) stat.appendChild(errorBox(e));
    }
    inFlight = false;
    paint();
  };
  buttons.forEach((b, i) => b.addEventListener('click', () => {
    held.id = held.id === options[i].id ? null : options[i].id;
    paint();
  }));
  reason.value = held.reason;
  reason.addEventListener('input', () => { held.reason = reason.value; paint(); });
  reason.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey) && !ev.repeat) {
      ev.preventDefault();
      submit();
    }
  });
  button.addEventListener('click', submit);
  paint();
  return {
    answers: h('div', { class: 'pt-copts' }, buttons),
    side: h('div', { class: 'pt-free' }, reason, h('div', { class: 'pt-reply' }, button), warning, stat),
    chosen: () => buttons[options.findIndex((o) => o.id === held.id)] || null,
  };
}
