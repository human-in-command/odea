import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { choice } from './structure-fields.ts';
import {
  authorName, canPauseCrew, canResumeCrew, canSwitchMode, crewLines, crewResumeKey, followedBy, isWaitingRemoval, newestFirst, writtenAt,
} from './structure-lists-pure.ts';
import type { Crew, VersionEntry } from './structure-lists-pure.ts';
import { buildInstallInput, CREW_NAME_MAX, hasEmptySeat, sortedRepositories } from './structure-fill-pure.ts';
import { fillOutcomeNode } from './structure-fill.ts';
import type { FillOutcome, FillResults, InstallCrew } from './structure-fill.ts';
import { crewDocumentKeys, documentsBlock, replaceBlock, type CrewExtraActions } from './structure-crew-actions.ts';
import { field, head } from './structure-panel.ts';
import type { Documents, Plan } from './structure-model-pure.ts';
import { dissolveBlock } from './structure-removal.ts';
import type { CrewRemovalActions } from './structure-removal.ts';
import { source, type Loaded } from './structure-source.ts';
import { ceilingLine, held, shapeLine, teamCeiling } from './structure-totals-pure.ts';
import { waitingLines } from './structure-waiting-pure.ts';

const chip = (text: string, strong: boolean): HTMLElement => h('span', { class: strong ? 'st-chip-state st-strong' : 'st-chip-state', text }) as HTMLElement;
const title = (text: string, mark: HTMLElement): HTMLElement => h('div', { class: 'st-card-head' }, h('strong', { text }), mark) as HTMLElement;
const meta = (text: string): HTMLElement | null => (text ? h('p', { class: 'st-meta', text }) as HTMLElement : null);

export type ApplyWaiting = (crew: number) => Promise<string>;
export type FillCrew = (crew: number) => Promise<void>;
export interface CrewControls {
  switchMode(crew: number, mode: 'observe' | 'block'): Promise<string>;
  pause(crew: number): Promise<string>;
  resume(crew: number, liftAbsence: boolean): Promise<string>;
}

export function crewControls(onLoaded: (view: Loaded) => void): CrewControls {
  const run = async (call: () => Promise<Loaded>): Promise<string> => {
    try {
      onLoaded(await call());
      return '';
    } catch (error) {
      return flawOf(error).why;
    }
  };
  return {
    switchMode: (crew, mode) => run(() => source.switchMode(crew, mode)),
    pause: (crew) => run(() => source.pauseCrew(crew)),
    resume: (crew, liftAbsence) => run(() => source.resumeCrew(crew, liftAbsence)),
  };
}

function crewBadges(crew: Crew): HTMLElement {
  const modeChip = chip(tp(`structures.mode_${crew.mode}`), crew.mode === 'block');
  if (!crew.paused || isWaitingRemoval(crew)) return modeChip;
  return h('span', { class: 'st-card-badges' },
    h('span', { class: 'st-chip-state st-paused', text: tp('structures.paused_badge') }),
    modeChip) as HTMLElement;
}

function crewControlsBlock(crew: Crew, controls: CrewControls | null): HTMLElement | null {
  if (!controls || !canSwitchMode(crew, true)) return null;
  const error = h('p', { class: 'st-note st-crew-error', role: 'status', hidden: true }) as HTMLElement;
  const buttons: HTMLButtonElement[] = [];
  const run = (action: () => Promise<string>): void => {
    for (const btn of buttons) btn.disabled = true;
    error.textContent = '';
    error.hidden = true;
    void action().then((why) => {
      if (!why) return;
      error.textContent = why;
      error.hidden = false;
      for (const btn of buttons) btn.disabled = false;
    });
  };
  const modeBtn = (mode: 'observe' | 'block', labelKey: string): HTMLButtonElement => {
    const btn = h('button', {
      type: 'button',
      class: crew.mode === mode ? 'on' : '',
      'aria-pressed': String(crew.mode === mode),
      dataset: { act: 'crew-mode', crew: crew.id, mode },
      text: tp(labelKey),
      onclick: () => { if (crew.mode !== mode) run(() => controls.switchMode(crew.id, mode)); },
    }) as HTMLButtonElement;
    buttons.push(btn);
    return btn;
  };
  let stateBtn: HTMLButtonElement | null = null;
  if (canPauseCrew(crew, true)) {
    stateBtn = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'crew-pause', crew: crew.id },
      text: tp('structures.pause_crew'), onclick: () => run(() => controls.pause(crew.id)),
    }) as HTMLButtonElement;
  } else if (canResumeCrew(crew, true)) {
    const liftAbsence = Boolean(crew.pausing_seats?.length);
    stateBtn = h('button', {
      type: 'button', class: 'btn small primary', dataset: { act: 'crew-resume', crew: crew.id },
      text: tp(crewResumeKey(crew)), onclick: () => run(() => controls.resume(crew.id, liftAbsence)),
    }) as HTMLButtonElement;
  }
  if (stateBtn) buttons.push(stateBtn);
  return h('div', { class: 'st-field' },
    h('div', { class: 'st-crew-controls' },
      h('div', { class: 'seg', role: 'group', 'aria-label': tp('structures.crew_mode_aria') },
        modeBtn('observe', 'structures.mode_label_observe'),
        modeBtn('block', 'structures.mode_label_block')),
      stateBtn),
    error) as HTMLElement;
}

function fillBlock(crew: Crew, fill: FillCrew | null, outcome: FillOutcome | undefined): HTMLElement | null {
  const showButton = Boolean(fill && hasEmptySeat(crew) && !isWaitingRemoval(crew));
  const report = fillOutcomeNode(outcome);
  if (!showButton && !report) return null;
  let button: HTMLButtonElement | null = null;
  let pausedNote: HTMLElement | null = null;
  if (showButton && fill) {
    const paused = Boolean(crew.paused);
    button = h('button', {
      type: 'button',
      class: 'btn small primary',
      dataset: { act: 'fill-crew', crew: crew.id },
      disabled: paused,
      text: tp('structures.fill_empty_seats'),
      onclick: () => {
        if (!button) return;
        button.disabled = true;
        report?.remove();
        void fill(crew.id);
      },
    }) as HTMLButtonElement;
    if (paused) pausedNote = h('p', { class: 'st-note', text: tp('structures.fill_paused') }) as HTMLElement;
  }
  return h('div', { class: 'st-fill-actions' }, button, pausedNote, report) as HTMLElement;
}

function applyNow(crew: Crew, apply: ApplyWaiting, cancelWaiting: CrewRemovalActions['cancelWaiting'] | null): HTMLElement {
  const failed = h('p', { class: 'st-note st-fill-error', role: 'status' }) as HTMLElement;
  let applyButton: HTMLButtonElement;
  let cancelButton: HTMLButtonElement | null = null;
  const run = (action: () => Promise<string>): void => {
    applyButton.disabled = true;
    if (cancelButton) cancelButton.disabled = true;
    failed.textContent = '';
    void action().then((why) => {
      failed.textContent = why;
      applyButton.disabled = false;
      if (cancelButton) cancelButton.disabled = false;
    });
  };
  applyButton = h('button', {
    type: 'button', class: 'btn small', dataset: { act: 'apply-now', crew: crew.id },
    text: tp('structures.apply_now'), onclick: () => run(() => apply(crew.id)),
  }) as HTMLButtonElement;
  cancelButton = isWaitingRemoval(crew) && cancelWaiting
    ? h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'cancel-waiting', crew: crew.id },
      text: tp('structures.dissolve_cancel_waiting'), onclick: () => run(() => cancelWaiting(crew.id)),
    }) as HTMLButtonElement
    : null;
  const row = cancelButton ? h('div', { class: 'st-card-acts' }, applyButton, cancelButton) : applyButton;
  return h('div', { class: 'st-field' }, row, failed) as HTMLElement;
}

function installBlock(repositories: Readonly<Record<number, string>>, install: InstallCrew | null): HTMLElement | null {
  if (!install) return null;
  const box = h('div', { class: 'st-field st-install-crew' }) as HTMLElement;
  const closed = (): void => {
    clear(box);
    box.appendChild(h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'install-open' }, text: tp('structures.install_crew'), onclick: opened,
    }));
  };
  const opened = (): void => {
    let mode: 'observe' | 'block' = 'observe';
    const name = h('input', {
      class: 'st-entry st-grow', type: 'text', maxlength: String(CREW_NAME_MAX), required: true,
      dataset: { field: 'install:name' }, placeholder: tp('structures.install_name_example'), 'aria-label': tp('structures.install_name'),
    }) as HTMLInputElement;
    const repo = h('select', {
      class: 'st-entry st-grow', dataset: { field: 'install:repository' }, 'aria-label': tp('structures.install_repository'),
    }, h('option', { value: '', text: tp('structures.install_no_repository') }),
    sortedRepositories(repositories).map((item) => h('option', { value: String(item.id), text: item.name }))) as HTMLSelectElement;
    repo.value = '';
    const modeBox = h('div', {}) as HTMLElement;
    const paintMode = (): void => {
      clear(modeBox).appendChild(choice('install:mode', [
        [tp('structures.mode_observe'), 'observe'],
        [tp('structures.mode_block'), 'block'],
      ] as const, mode, (picked) => {
        mode = picked;
        paintMode();
      }));
    };
    paintMode();
    const error = h('p', { class: 'st-note st-fill-error', role: 'status', hidden: true }) as HTMLElement;
    const submitButton = h('button', {
      type: 'button', class: 'btn small primary', dataset: { act: 'install-submit' }, text: tp('structures.install_confirm'),
      onclick: () => void send(),
    }) as HTMLButtonElement;
    const cancelButton = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'install-cancel' }, text: tp('common.cancel'), onclick: closed,
    }) as HTMLButtonElement;
    const send = async (): Promise<void> => {
      const input = buildInstallInput(name.value, mode, repo.value);
      if (!input) {
        error.textContent = tp('structures.problem_crew_name');
        error.hidden = false;
        name.focus();
        return;
      }
      submitButton.disabled = true;
      cancelButton.disabled = true;
      error.textContent = '';
      error.hidden = true;
      const why = await install(input);
      if (!why) return;
      error.textContent = why;
      error.hidden = false;
      submitButton.disabled = false;
      cancelButton.disabled = false;
    };
    name.addEventListener('keydown', (event: KeyboardEvent) => {
      if (event.key === 'Enter') {
        event.preventDefault();
        void send();
      }
    });
    clear(box).appendChild(h('div', { class: 'st-card st-install-form' },
      field(tp('structures.install_name'), name),
      field(tp('structures.install_repository'), repo),
      field(tp('structures.req_mode_label'), modeBox),
      h('div', { class: 'st-card-acts' }, submitButton, cancelButton),
      error));
    name.focus();
  };
  closed();
  return box;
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
  planVersion: number | null, apply: ApplyWaiting | null,
  fill: FillCrew | null = null, fills: FillResults = new Map(), install: InstallCrew | null = null,
  remove: CrewRemovalActions | null = null, controls: CrewControls | null = null,
  structureId = 0, planDocs: Documents = {}, extra: CrewExtraActions | null = null): void {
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
      title(crew.name, crewBadges(crew)),
      crewLines(crew, repositories).map((line, index) => meta(index ? held(line, most, crew.version, planVersion) : line)),
      crew.waiting_change ? waitingLines(crew.waiting_change, new Date()).map(meta) : null),
      crewControlsBlock(crew, controls),
      crew.waiting_change && apply ? applyNow(crew, apply, remove?.cancelWaiting || null) : null,
      fillBlock(crew, fill, fills.get(crew.id)),
      replaceBlock(crew, structureId, extra),
      crewDocumentKeys(plan, planDocs, crew).length ? documentsBlock(crew, plan, planDocs, extra) : null,
      dissolveBlock(crew, remove)))),
    installBlock(repositories, install),
    crews.length > 1 ? h('p', { class: 'st-note', text: tp('structures.crews_note') }) : null,
  ]);
}
