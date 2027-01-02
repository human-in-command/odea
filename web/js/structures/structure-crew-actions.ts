import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import type { StructureLine } from './structure-catalog-pure.ts';
import { isWaitingRemoval, newestFirst } from './structure-lists-pure.ts';
import type { Crew, VersionEntry } from './structure-lists-pure.ts';
import type { Documents, Plan } from './structure-model-pure.ts';
import { field } from './structure-panel.ts';
import { allThreads } from './structure-plan-pure.ts';
import { source, type Loaded, type ReplaceCrewBody } from './structure-source.ts';

const REASON_MAX = 500;

export interface CrewExtraActions {
  listStructures(): Promise<StructureLine[]>;
  versionsOf(id: number): Promise<VersionEntry[]>;
  replace(crew: number, body: ReplaceCrewBody): Promise<string>;
  setDocuments(crew: number, documents: Record<string, number>): Promise<string>;
}

export function crewExtraActions(onLoaded: (loaded: Loaded) => void): CrewExtraActions {
  const run = async (call: () => Promise<Loaded>): Promise<string> => {
    try {
      onLoaded(await call());
      return '';
    } catch (error) {
      return flawOf(error).why;
    }
  };
  return {
    listStructures: () => source.list(),
    versionsOf: (id) => source.versions(id),
    replace: (crew, body) => run(() => source.replaceCrew(crew, body)),
    setDocuments: (crew, documents) => run(() => source.setCrewDocuments(crew, documents)),
  };
}

function preferredVersion(versions: readonly VersionEntry[]): number | undefined {
  const sorted = newestFirst(versions);
  return (sorted.find((entry) => entry.state === 'validated') || sorted[0])?.number;
}

export function crewDocumentKeys(plan: Plan, planDocs: Documents, crew: Crew): string[] {
  const keys = new Set<string>([
    ...Object.keys(planDocs),
    ...allThreads(plan).flatMap((thread) => thread.documents || []),
    ...Object.keys(crew.documents || {}),
  ]);
  return [...keys].sort();
}

function paintReplaceForm(
  box: HTMLElement,
  crew: Crew,
  currentStructureId: number,
  structures: readonly StructureLine[],
  actions: CrewExtraActions,
  isCurrent: () => boolean,
  closed: () => void,
): void {
  const structureSelect = h('select', {
    class: 'st-entry st-grow', dataset: { field: 'replace:structure', crew: crew.id },
    'aria-label': tp('structures.replace_structure'),
  }, structures.map((line) => h('option', { value: String(line.id), text: line.name }))) as HTMLSelectElement;
  structureSelect.value = String(structures.some((line) => line.id === currentStructureId) ? currentStructureId : (structures[0]?.id ?? ''));
  const versionSelect = h('select', {
    class: 'st-entry st-grow', dataset: { field: 'replace:version', crew: crew.id },
    'aria-label': tp('structures.replace_version'),
  }) as HTMLSelectElement;
  const reason = h('input', {
    class: 'st-entry st-grow', type: 'text', maxlength: String(REASON_MAX),
    dataset: { field: 'replace:reason', crew: crew.id },
    placeholder: tp('structures.replace_reason_example'), 'aria-label': tp('structures.replace_reason'),
  }) as HTMLInputElement;
  const error = h('p', { class: 'st-note st-fill-error', role: 'status', hidden: true }) as HTMLElement;
  const graceful = h('button', {
    type: 'button', class: 'btn small primary', dataset: { act: 'replace-graceful', crew: crew.id },
    text: tp('structures.replace_graceful'), onclick: () => void send(false),
  }) as HTMLButtonElement;
  const now = h('button', {
    type: 'button', class: 'btn small danger', dataset: { act: 'replace-now', crew: crew.id },
    text: tp('structures.replace_now'), onclick: () => void send(true),
  }) as HTMLButtonElement;
  const cancel = h('button', {
    type: 'button', class: 'btn small', dataset: { act: 'replace-cancel', crew: crew.id },
    text: tp('common.cancel'), onclick: closed,
  }) as HTMLButtonElement;

  let versionToken = 0;
  const setBusy = (busy: boolean): void => {
    structureSelect.disabled = busy;
    versionSelect.disabled = busy || !versionSelect.children.length;
    reason.disabled = busy;
    graceful.disabled = busy || !versionSelect.value;
    now.disabled = busy || !versionSelect.value;
    cancel.disabled = busy;
  };

  const loadVersions = async (): Promise<void> => {
    const myVersionToken = ++versionToken;
    const targetId = Number(structureSelect.value);
    clear(versionSelect);
    setBusy(false);
    error.textContent = '';
    error.hidden = true;
    if (!targetId) return;
    try {
      const versions = await actions.versionsOf(targetId);
      if (!isCurrent() || versionToken !== myVersionToken) return;
      const sorted = newestFirst(versions);
      for (const entry of sorted) {
        const label = `${tp('structures.version_name', { number: entry.number })} (${tp(`structures.status_${entry.state}`)})`;
        versionSelect.appendChild(h('option', { value: String(entry.number), text: label }));
      }
      const picked = preferredVersion(sorted);
      if (picked !== undefined) versionSelect.value = String(picked);
      else {
        error.textContent = tp('structures.replace_no_version');
        error.hidden = false;
      }
      setBusy(false);
    } catch (err) {
      if (!isCurrent() || versionToken !== myVersionToken) return;
      error.textContent = flawOf(err).why;
      error.hidden = false;
      setBusy(false);
    }
  };

  const send = async (applyNow: boolean): Promise<void> => {
    const structureId = Number(structureSelect.value);
    const version = Number(versionSelect.value);
    if (!structureId || !version) return;
    setBusy(true);
    error.textContent = '';
    error.hidden = true;
    const trimmed = reason.value.trim();
    const body: ReplaceCrewBody = { structure_id: structureId, version, apply_now: applyNow, ...(trimmed ? { reason: trimmed } : {}) };
    const why = await actions.replace(crew.id, body);
    if (!why) return;
    error.textContent = why;
    error.hidden = false;
    setBusy(false);
  };

  structureSelect.addEventListener('change', () => void loadVersions());
  clear(box).appendChild(h('div', { class: 'st-card st-dissolve-panel' },
    field(tp('structures.replace_structure'), structureSelect),
    field(tp('structures.replace_version'), versionSelect),
    field(tp('structures.replace_reason'), reason),
    h('div', { class: 'st-card-acts' }, graceful, now, cancel),
    error));
  void loadVersions();
  structureSelect.focus();
}

export function replaceBlock(crew: Crew, currentStructureId: number, actions: CrewExtraActions | null): HTMLElement | null {
  if (!actions || isWaitingRemoval(crew)) return null;
  const box = h('div', { class: 'st-field st-dissolve' }) as HTMLElement;
  let token = 0;

  const closed = (): void => {
    token += 1;
    clear(box).appendChild(h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'replace-open', crew: crew.id },
      text: tp('structures.replace_open'), onclick: () => void opened(),
    }));
  };

  const opened = async (): Promise<void> => {
    const current = ++token;
    const cancel = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'replace-cancel', crew: crew.id },
      text: tp('common.cancel'), onclick: closed,
    }) as HTMLButtonElement;
    clear(box).appendChild(h('div', { class: 'st-card st-dissolve-panel' },
      h('p', { class: 'st-note', role: 'status', text: tp('structures.replace_loading') }),
      h('div', { class: 'st-card-acts' }, cancel)));
    cancel.focus();
    try {
      const structures = await actions.listStructures();
      if (token !== current) return;
      paintReplaceForm(box, crew, currentStructureId, structures, actions, () => token === current, closed);
    } catch (error) {
      if (token !== current) return;
      const retry = h('button', {
        type: 'button', class: 'btn small', dataset: { act: 'replace-retry', crew: crew.id },
        text: tp('structures.removal_retry'), onclick: () => void opened(),
      }) as HTMLButtonElement;
      const panel = h('div', { class: 'st-card st-dissolve-panel' }) as HTMLElement;
      appendAll(panel, [
        h('p', { class: 'st-note st-fill-error', role: 'status', text: flawOf(error).why }),
        h('div', { class: 'st-card-acts' }, retry, cancel),
      ]);
      clear(box).appendChild(panel);
      retry.focus();
    }
  };

  closed();
  return box;
}

export function documentsBlock(crew: Crew, plan: Plan, planDocs: Documents, actions: CrewExtraActions | null): HTMLElement | null {
  const keys = crewDocumentKeys(plan, planDocs, crew);
  if (!actions || isWaitingRemoval(crew) || !keys.length) return null;
  const box = h('div', { class: 'st-field st-dissolve' }) as HTMLElement;

  const closed = (): void => {
    clear(box).appendChild(h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'crew-docs-open', crew: crew.id },
      text: tp('structures.crew_docs_open'), onclick: opened,
    }));
  };

  const opened = (): void => {
    const inputs = new Map<string, HTMLInputElement>();
    for (const key of keys) {
      const value = crew.documents?.[key]?.id ?? planDocs[key]?.id;
      const input = h('input', {
        class: 'st-entry st-grow', type: 'number', min: '1', step: '1',
        dataset: { field: `crew-doc:${key}`, crew: crew.id },
        'aria-label': key,
      }) as HTMLInputElement;
      input.value = value !== undefined ? String(value) : '';
      inputs.set(key, input);
    }
    const error = h('p', { class: 'st-note st-fill-error', role: 'status', hidden: true }) as HTMLElement;
    const save = h('button', {
      type: 'button', class: 'btn small primary', dataset: { act: 'crew-docs-save', crew: crew.id },
      text: tp('structures.save'), onclick: () => void submit(false),
    }) as HTMLButtonElement;
    const defaults = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'crew-docs-default', crew: crew.id },
      text: tp('structures.crew_docs_default'), onclick: () => void submit(true),
    }) as HTMLButtonElement;
    const cancel = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'crew-docs-cancel', crew: crew.id },
      text: tp('common.cancel'), onclick: closed,
    }) as HTMLButtonElement;

    const setBusy = (busy: boolean): void => {
      for (const input of inputs.values()) input.disabled = busy;
      save.disabled = busy;
      defaults.disabled = busy;
      cancel.disabled = busy;
    };

    const submit = async (reset: boolean): Promise<void> => {
      const docs: Record<string, number> = {};
      if (!reset) {
        for (const [key, input] of inputs) {
          const raw = input.value.trim();
          if (!raw) continue;
          const parsed = Number(raw);
          if (!Number.isInteger(parsed) || parsed <= 0) {
            error.textContent = tp('structures.crew_docs_invalid');
            error.hidden = false;
            input.focus();
            return;
          }
          docs[key] = parsed;
        }
      }
      setBusy(true);
      error.textContent = '';
      error.hidden = true;
      const why = await actions.setDocuments(crew.id, docs);
      if (!why) return;
      error.textContent = why;
      error.hidden = false;
      setBusy(false);
    };

    clear(box).appendChild(h('div', { class: 'st-card st-dissolve-panel' },
      ...keys.map((key) => field(key, inputs.get(key))),
      h('div', { class: 'st-card-acts' }, save, defaults, cancel),
      error));
    inputs.get(keys[0]!)?.focus();
  };

  closed();
  return box;
}
