import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { type Attention, type AttentionLine, attentionLines, type AttentionSource } from './structure-attention-pure.ts';
import { structureLines } from './structure-catalog-pure.ts';
import { choice } from './structure-fields.ts';
import type { Seat } from './structure-model-pure.ts';
import { head } from './structure-panel.ts';
import { type Loaded, source } from './structure-source.ts';

let all = false;
const plans = new Map<string, readonly Seat[]>();

const attentionOf = (held: object): readonly Attention[] => (held as { attention?: Attention[] }).attention || [];

const elsewhere = (view: Loaded) => structureLines().filter((line) => line.id !== view.id && attentionOf(line).length);

export function paintAttentionButton(button: HTMLElement, view: Loaded): void {
  const here = view.attention?.length || 0;
  button.hidden = !here && !elsewhere(view).length;
  button.textContent = here ? `${tp('structures.attention')} · ${here}` : tp('structures.attention');
}

function sources(view: Loaded, repaint: () => void): AttentionSource[] {
  const own = { structure: view.id, name: view.structure.name, attention: view.attention || [], seats: view.structure.plan.seats };
  if (!all) return [own];
  return [own, ...elsewhere(view).map((line) => {
    const key = `${line.id}:${line.version}`;
    if (!plans.has(key)) {
      plans.set(key, []);
      void source.version(line.id, line.version).then(({ structure }) => {
        plans.set(key, structure.plan.seats);
        repaint();
      }).catch(() => { plans.delete(key); });
    }
    return { structure: line.id, name: line.name, attention: attentionOf(line), seats: plans.get(key) || [] };
  })];
}

function attentionCard(line: AttentionLine, settle: (line: AttentionLine) => void, reload: () => Promise<void>): HTMLElement {
  const isLift = Boolean(line.act && 'lift_pause' in line.act.target);
  const status = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
  const primary = line.act ? h('button', {
    type: 'button',
    class: line.secondary || isLift ? 'btn small primary' : 'btn small',
    dataset: { act: 'settle' },
    text: line.act.label,
    onclick: () => {
      if (!line.act) return;
      if (!('lift_pause' in line.act.target)) { settle(line); return; }
      if (primary) primary.disabled = true;
      status.textContent = '';
      void source.resumeCrew(line.act.target.crew, true).then(() => reload()).catch((error: unknown) => {
        status.textContent = flawOf(error).why;
        if (primary) primary.disabled = false;
      });
    },
  }) as HTMLButtonElement : null;
  const secondary = line.secondary ? h('button', {
    type: 'button',
    class: 'btn small',
    dataset: { act: 'settle-secondary' },
    text: line.secondary.label,
    onclick: () => { if (line.secondary) settle({ ...line, act: line.secondary }); },
  }) as HTMLButtonElement : null;
  const actions = secondary ? h('div', { class: 'st-card-acts' }, primary, secondary) : primary;
  return h('li', { class: 'st-card' },
    h('strong', { text: line.title }),
    h('p', { class: 'st-meta', text: line.where }),
    actions,
    isLift ? status : null) as HTMLElement;
}

export function paintAttention(panel: HTMLElement, view: Loaded, editable: boolean, onClose: () => void, repaint: () => void,
  settle: (line: AttentionLine) => void, reload: () => Promise<void> = async () => {}): void {
  const lines = attentionLines(sources(view, repaint), new Date(), editable, all);
  clear(panel);
  appendAll(panel, [
    head(tp('structures.attention'), onClose),
    choice('attention', [[tp('structures.attention_here'), false], [tp('structures.attention_all'), true]] as const, all, (value) => {
      all = value;
      repaint();
    }),
    h('ul', { class: 'st-list' }, lines.map((line) => attentionCard(line, settle, reload))),
  ]);
}
