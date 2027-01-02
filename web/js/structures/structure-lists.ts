import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { authorName, crewLines, followedBy, newestFirst, writtenAt } from './structure-lists-pure.ts';
import type { Crew, VersionEntry } from './structure-lists-pure.ts';
import { head } from './structure-panel.ts';
import type { Plan } from './structure-model-pure.ts';
import { ceilingLine, held, shapeLine, teamCeiling } from './structure-totals-pure.ts';
import { waitingLines } from './structure-waiting-pure.ts';

const chip = (text: string, strong: boolean): HTMLElement => h('span', { class: strong ? 'st-chip-state st-strong' : 'st-chip-state', text }) as HTMLElement;
const title = (text: string, mark: HTMLElement): HTMLElement => h('div', { class: 'st-card-head' }, h('strong', { text }), mark) as HTMLElement;
const meta = (text: string): HTMLElement | null => (text ? h('p', { class: 'st-meta', text }) as HTMLElement : null);

export type ApplyWaiting = (crew: number) => Promise<string>;

function applyNow(crew: Crew, apply: ApplyWaiting): HTMLElement {
  const failed = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
  const button = h('button', { type: 'button', class: 'btn small', dataset: { act: 'apply-now', crew: crew.id }, text: tp('structures.apply_now'), onclick: () => {
    button.disabled = true;
    failed.textContent = '';
    void apply(crew.id).then((why) => {
      failed.textContent = why;
      button.disabled = false;
    });
  } }) as HTMLButtonElement;
  return h('div', { class: 'st-field' }, button, failed) as HTMLElement;
}

export function paintVersions(panel: HTMLElement, versions: readonly VersionEntry[] | null, crews: readonly Crew[], shown: number,
  failed: boolean, onClose: () => void): void {
  clear(panel);
  appendAll(panel, [
    head(tp('structures.versions'), onClose),
    failed ? h('p', { class: 'st-note', text: tp('structures.problem_failed') }) : null,
    versions ? h('ul', { class: 'st-list' }, newestFirst(versions).map((entry) => h('li', { class: entry.number === shown ? 'st-card st-current' : 'st-card' },
      title(tp('structures.version_name', { number: entry.number }), chip(tp(`structures.status_${entry.state}`), entry.state === 'validated')),
      meta(`${writtenAt(entry.created_at, new Date())} · ${authorName(entry)}`),
      meta(followedBy(entry.number, crews)),
      entry.reason ? h('p', { class: 'st-reason', text: entry.reason }) : null))) : null,
  ]);
}

export function paintCrews(panel: HTMLElement, crews: readonly Crew[], chosen: number | undefined, repositories: Readonly<Record<number, string>>,
  onChoose: (id: number) => void, onClose: () => void, plan: Plan,
  planVersion: number | null, apply: ApplyWaiting | null): void {
  const most = teamCeiling(plan);
  clear(panel);
  appendAll(panel, [
    head(tp('structures.crews'), onClose),
    h('div', { class: 'st-totals' }, h('b', { text: tp('structures.totals') }),
      h('p', { text: ceilingLine(most, crews.length) }), h('p', { text: shapeLine(plan) })),
    crews.length ? null : h('p', { class: 'st-note', text: tp('structures.no_crew') }),
    h('ul', { class: 'st-list' }, crews.map((crew) => h('li', {},
      h('button', {
        type: 'button', class: crew.id === chosen ? 'st-card st-current' : 'st-card', dataset: { crew: crew.id },
        'aria-pressed': String(crew.id === chosen), onclick: () => onChoose(crew.id),
      },
      title(crew.name, chip(tp(`structures.mode_${crew.mode}`), crew.mode === 'block')),
      crewLines(crew, repositories).map((line, index) => meta(index ? held(line, most, crew.version, planVersion) : line)),
      crew.waiting_change ? waitingLines(crew.waiting_change, new Date()).map(meta) : null),
      crew.waiting_change && apply ? applyNow(crew, apply) : null))),
    crews.length > 1 ? h('p', { class: 'st-note', text: tp('structures.crews_note') }) : null,
  ]);
}
