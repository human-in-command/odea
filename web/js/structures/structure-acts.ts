import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { listed } from './structure-lists-pure.ts';
import { problemText } from './structure-problem-pure.ts';
import type { Flaw, Loaded } from './structure-source.ts';

export interface Acts {
  bar: HTMLElement;
  notice: HTMLElement;
  paint(view: Loaded, dirty: boolean, refusal: Flaw | null, editable: boolean): void;
}

export function flawNode(flaw: Flaw | undefined | null): string | null {
  const code = flaw?.plan_problem?.code;
  if (code === 'structure_name' || code === 'structure_purpose') return `about:${code === 'structure_name' ? 'name' : 'purpose'}`;
  return flaw?.id && (flaw.resource === 'seat' || flaw.resource === 'thread') ? `${flaw.resource}:${flaw.id}` : null;
}

export function flawOf(error: unknown): Flaw {
  const body = (error as { body?: Partial<Flaw> })?.body;
  const { error: code, details } = (body || {}) as { error?: string; details?: Pick<Flaw, 'plan_problem'> };
  const problem = details?.plan_problem;
  return { why: body?.why || String((error as Error)?.message || error), what_to_do: body?.what_to_do || '', ...(code ? { code } : {}), ...(problem ? { plan_problem: problem } : {}),
    ...(body?.resource ? { resource: body.resource } : {}), ...(body?.id ? { id: body.id } : {}) };
}

export function acts(on: { save(): void; validate(): void; reload(): void; show(node: string): void }): Acts {
  const save = h('button', { type: 'button', class: 'btn small st-save', dataset: { act: 'save' }, text: tp('structures.save'), onclick: on.save }) as HTMLButtonElement;
  const validate = h('button', { type: 'button', class: 'btn small primary', dataset: { act: 'validate' }, text: tp('structures.validate'), onclick: on.validate }) as HTMLButtonElement;
  const notice = h('div', { class: 'st-notice', role: 'status', hidden: true }) as HTMLElement;
  const bar = h('div', { class: 'st-acts' }, save, validate) as HTMLElement;
  return {
    bar,
    notice,
    paint: (view, dirty, refusal, editable) => {
      if (Boolean(validate.parentNode) !== editable) {
        if (editable) bar.appendChild(validate);
        else validate.remove();
      }
      save.disabled = !dirty;
      validate.disabled = dirty || view.state !== 'draft' || !!view.missing || view.request?.state === 'pending';
      const flaw = refusal || (dirty ? null : view.missing);
      const reason = view.request?.reason;
      const pending = view.request?.state === 'pending';
      const waiting = view.crews.filter((crew) => crew.waiting_change).map((crew) => crew.name);
      notice.hidden = !flaw && !reason && !pending && !waiting.length;
      clear(notice);
      if (pending) appendAll(notice, [h('span', { text: tp('structures.request_answer') })]);
      if (reason) appendAll(notice, [h('span', { text: tp('structures.request_reason', { reason }) })]);
      if (waiting.length) appendAll(notice, [h('span', { text: tp('structures.waiting_crews', { names: listed(waiting) }) })]);
      if (!flaw) return;
      const node = flawNode(flaw);
      appendAll(notice, [
        refusal ? null : h('b', { text: tp('structures.missing_lead') }),
        h('span', { text: problemText(flaw, view.structure.plan) }),
        node ? h('button', { type: 'button', class: 'btn small', dataset: { act: 'show' }, text: tp('structures.show_block'), onclick: () => on.show(node) }) : null,
        refusal?.code === 'stale_version' ? h('button', { type: 'button', class: 'btn small', dataset: { act: 'reload' }, text: tp('structures.reload'), onclick: on.reload }) : null,
      ]);
    },
  };
}
