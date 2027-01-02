import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { choice } from './structure-fields.ts';
import { figureCards, seatLoadMap } from './structure-figures-pure.ts';
import type { FigureCard, FiguresDays, StructureFigures } from './structure-figures-pure.ts';
import type { Plan } from './structure-model-pure.ts';
import { head } from './structure-panel.ts';
import type { Sheet } from './structure-sheet.ts';
import { source } from './structure-source.ts';
import type { Loaded } from './structure-source.ts';

export interface FiguresPanel {
  load(view: Loaded): Promise<void>;
  paint(panel: HTMLElement, view: Loaded, onClose: () => void): void;
  sync(sheet: Sheet, view: Loaded, open: boolean): void;
}

function cardElement(card: FigureCard): HTMLElement {
  return h('div', { class: 'st-card', ...(card.key ? { dataset: { seat: card.key } } : {}) },
    h('div', { class: 'st-card-head' },
      h('strong', { text: card.title }),
      h('span', { class: card.badge.strong ? 'st-chip-state st-strong' : 'st-chip-state', text: card.badge.text })),
    h('ul', { class: 'st-fig-rows' }, card.rows.map((row) => h('li', { dataset: { metric: row.id } },
      h('span', { text: row.label }),
      h('strong', { text: row.value }),
      h('small', { text: row.delta }))))) as HTMLElement;
}

export function paintFiguresPanel(panel: HTMLElement, figures: StructureFigures | null, plan: Plan, days: FiguresDays,
  failed: boolean, onDays: (next: FiguresDays) => void, onClose: () => void): void {
  clear(panel);
  const cards = figures ? figureCards(figures, plan) : null;
  appendAll(panel, [
    head(tp('structures.figures'), onClose),
    choice('figures_days', [[tp('structures.figures_days_7'), 7], [tp('structures.figures_days_30'), 30]] as const, days, onDays),
    h('p', { class: 'st-meta', text: tp(days === 30 ? 'structures.figures_compared_30' : 'structures.figures_compared_7') }),
    failed ? h('p', { class: 'st-note', text: tp('structures.problem_failed') }) : null,
    cards ? cardElement(cards.whole) : null,
    cards && cards.seats.length ? h('hr') : null,
    cards && cards.seats.length ? h('ul', { class: 'st-list' }, cards.seats.map((card) => h('li', {}, cardElement(card)))) : null,
  ]);
}

export function createFigures(onChanged: () => void): FiguresPanel {
  let days: FiguresDays = 7;
  let data: StructureFigures | null = null;
  let structureId = 0;
  let failed = false;
  let seq = 0;

  async function load(view: Loaded): Promise<void> {
    const ticket = ++seq;
    const requested = days;
    failed = false;
    if (structureId !== view.id) data = null;
    try {
      const answer = await source.figures(view.id, requested);
      if (ticket !== seq) return;
      structureId = view.id;
      data = answer;
      failed = false;
    } catch {
      if (ticket !== seq) return;
      failed = true;
    }
    onChanged();
  }

  return {
    load,
    paint(panel, view, onClose) {
      const shown = structureId === view.id ? data : null;
      paintFiguresPanel(panel, shown, view.structure.plan, days, failed, (next) => {
        if (next === days) return;
        days = next;
        data = null;
        failed = false;
        onChanged();
        void load(view);
      }, onClose);
    },
    sync(sheet, view, open) {
      const shown = open && structureId === view.id ? data : null;
      sheet.setLoads(shown ? seatLoadMap(shown, view.structure.plan) : null);
    },
  };
}
