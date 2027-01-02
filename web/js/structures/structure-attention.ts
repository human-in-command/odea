import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { type Attention, type AttentionLine, attentionLines, type AttentionSource } from './structure-attention-pure.ts';
import { structureLines } from './structure-catalog-pure.ts';
import { choice } from './structure-fields.ts';
import { fillOutcomeNode, runFillCrew } from './structure-fill.ts';
import type { FillOutcome, FillResults } from './structure-fill.ts';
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
  const pausedCrews = new Set(view.crews.filter((crew) => crew.paused).map((crew) => crew.id));
  const own: AttentionSource = { structure: view.id, name: view.structure.name, attention: view.attention || [], seats: view.structure.plan.seats, pausedCrews };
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

function attentionCard(
  line: AttentionLine,
  settle: (line: AttentionLine) => void,
  reload: () => Promise<void>,
  fillOutcome: FillOutcome | undefined,
  onFill: (crew: number) => Promise<void>,
): HTMLElement {
  const isLift = Boolean(line.act && 'lift_pause' in line.act.target);
  const fillTarget = line.secondary && 'fill_crew' in line.secondary.target ? line.secondary.target : null;
  const status = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
  const report = fillOutcomeNode(fillOutcome);
  const primary = line.act ? h('button', {
    type: 'button',
    class: (line.secondary && !fillTarget) || isLift ? 'btn small primary' : 'btn small',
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
    class: fillTarget ? 'btn small primary' : 'btn small',
    dataset: fillTarget ? { act: 'fill-crew', crew: fillTarget.crew } : { act: 'settle-secondary' },
    text: line.secondary.label,
    onclick: () => {
      if (fillTarget) {
        if (secondary) secondary.disabled = true;
        report?.remove();
        void onFill(fillTarget.crew);
        return;
      }
      if (line.secondary) settle({ ...line, act: line.secondary });
    },
  }) as HTMLButtonElement : null;
  const actions = secondary
    ? h('div', { class: 'st-card-acts' }, ...(fillTarget ? [secondary, primary] : [primary, secondary]))
    : primary;
  return h('li', { class: 'st-card' },
    h('strong', { text: line.title }),
    h('p', { class: 'st-meta', text: line.where }),
    actions,
    isLift ? status : null,
    report) as HTMLElement;
}

export function paintAttention(panel: HTMLElement, view: Loaded, editable: boolean, onClose: () => void, repaint: () => void,
  settle: (line: AttentionLine) => void, reload: () => Promise<void> = async () => {},
  fills: FillResults = new Map(), onFill: ((crew: number) => Promise<void>) | null = null): void {
  const lines = attentionLines(sources(view, repaint), new Date(), editable, all);
  const runFill = onFill || ((crew: number) => runFillCrew(crew, fills, reload).finally(repaint));
  const shownFills = new Set<number>();
  const cards = lines.map((line) => {
    const crewId = line.secondary && 'fill_crew' in line.secondary.target ? line.secondary.target.crew : null;
    const outcome = crewId !== null && !shownFills.has(crewId) ? fills.get(crewId) : undefined;
    if (crewId !== null && outcome) shownFills.add(crewId);
    return attentionCard(line, settle, reload, outcome, runFill);
  });
  for (const [crewId, outcome] of fills) {
    if (shownFills.has(crewId)) continue;
    const crewName = view.crews.find((crew) => crew.id === crewId)?.name;
    cards.unshift(h('li', { class: 'st-card' }, crewName ? h('strong', { text: crewName }) : null, fillOutcomeNode(outcome)) as HTMLElement);
  }
  clear(panel);
  appendAll(panel, [
    head(tp('structures.attention'), onClose),
    choice('attention', [[tp('structures.attention_here'), false], [tp('structures.attention_all'), true]] as const, all, (value) => {
      all = value;
      repaint();
    }),
    h('ul', { class: 'st-list' }, cards),
  ]);
}
