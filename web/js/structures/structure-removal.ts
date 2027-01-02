import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import type { Crew } from './structure-lists-pure.ts';
import {
  buildRemoveBody, isWaitingRemoval, REMOVAL_REASON_MAX, removalPreviewModel,
} from './structure-removal-pure.ts';
import type { CrewRemovalPreview, RemoveCrewBody } from './structure-removal-pure.ts';
import { source } from './structure-source.ts';

export interface CrewRemovalActions {
  preview(crew: number): Promise<CrewRemovalPreview>;
  remove(crew: number, body: RemoveCrewBody): Promise<string>;
  cancelWaiting(crew: number): Promise<string>;
}

export function crewRemovalActions(reload: () => Promise<void>, repaint: () => void): CrewRemovalActions {
  return {
    preview: (crew) => source.removalPreview(crew),
    remove: async (crew, body) => {
      try {
        await source.removeCrew(crew, body);
      } catch (error) {
        return flawOf(error).why;
      }
      await reload();
      repaint();
      return '';
    },
    cancelWaiting: async (crew) => {
      try {
        await source.cancelWaiting(crew);
      } catch (error) {
        return flawOf(error).why;
      }
      await reload();
      repaint();
      return '';
    },
  };
}

export function removalPreviewNode(preview: CrewRemovalPreview): HTMLElement {
  const model = removalPreviewModel(preview);
  return h('div', { class: 'st-removal-preview' },
    model.emptyNote ? h('p', { class: 'st-note', text: model.emptyNote }) : null,
    ...model.sections.map((section) => h('div', { class: `st-removal-sec st-removal-${section.kind}` },
      h('b', { class: 'st-removal-head', text: section.heading }),
      h('ul', { class: 'st-removal-list' }, section.items.map((item) => h('li', {
        class: item.warn ? 'st-removal-item st-removal-warn' : 'st-removal-item',
      },
      h('strong', { text: item.title }),
      item.detail ? h('span', { class: 'st-removal-detail', text: item.detail }) : null))))),
    model.counters.length ? h('p', { class: 'st-removal-counters', text: model.counters.join(' · ') }) : null,
    model.offlineNote ? h('p', { class: 'st-note st-removal-warn-note', text: model.offlineNote }) : null,
    h('p', { class: 'st-note st-removal-files-note', text: model.localFilesNote })) as HTMLElement;
}

export function dissolveBlock(crew: Crew, actions: CrewRemovalActions | null): HTMLElement | null {
  if (!actions || isWaitingRemoval(crew)) return null;
  const box = h('div', { class: 'st-field st-dissolve' }) as HTMLElement;
  let token = 0;

  const closed = (): void => {
    token += 1;
    clear(box);
    box.appendChild(h('button', {
      type: 'button',
      class: 'btn small',
      dataset: { act: 'dissolve-open', crew: crew.id },
      text: tp('structures.dissolve'),
      onclick: () => void opened(),
    }));
  };

  const paintPreview = (preview: CrewRemovalPreview): void => {
    const reason = h('input', {
      class: 'st-entry st-grow',
      type: 'text',
      maxlength: String(REMOVAL_REASON_MAX),
      dataset: { field: 'dissolve:reason' },
      placeholder: tp('structures.dissolve_reason_example'),
      'aria-label': tp('structures.dissolve_reason'),
    }) as HTMLInputElement;
    const error = h('p', { class: 'st-note st-fill-error', role: 'status', hidden: true }) as HTMLElement;
    const graceful = h('button', {
      type: 'button',
      class: 'btn small primary',
      dataset: { act: 'dissolve-graceful', crew: crew.id },
      text: tp('structures.dissolve_graceful'),
      onclick: () => void send(false),
    }) as HTMLButtonElement;
    const now = h('button', {
      type: 'button',
      class: 'btn small danger',
      dataset: { act: 'dissolve-now', crew: crew.id },
      text: tp('structures.dissolve_now'),
      onclick: () => void send(true),
    }) as HTMLButtonElement;
    const cancel = h('button', {
      type: 'button',
      class: 'btn small',
      dataset: { act: 'dissolve-cancel', crew: crew.id },
      text: tp('common.cancel'),
      onclick: closed,
    }) as HTMLButtonElement;

    const send = async (applyNow: boolean): Promise<void> => {
      graceful.disabled = true;
      now.disabled = true;
      cancel.disabled = true;
      error.textContent = '';
      error.hidden = true;
      const why = await actions.remove(crew.id, buildRemoveBody(reason.value, applyNow));
      if (!why) return;
      error.textContent = why;
      error.hidden = false;
      graceful.disabled = false;
      now.disabled = false;
      cancel.disabled = false;
    };

    clear(box).appendChild(h('div', { class: 'st-card st-dissolve-panel' },
      removalPreviewNode(preview),
      reason,
      h('div', { class: 'st-card-acts' }, graceful, now, cancel),
      error));
    reason.focus();
  };

  const opened = async (): Promise<void> => {
    const current = ++token;
    const cancel = h('button', {
      type: 'button',
      class: 'btn small',
      dataset: { act: 'dissolve-cancel', crew: crew.id },
      text: tp('common.cancel'),
      onclick: closed,
    }) as HTMLButtonElement;
    clear(box).appendChild(h('div', { class: 'st-card st-dissolve-panel' },
      h('p', { class: 'st-note', role: 'status', text: tp('structures.removal_loading') }),
      h('div', { class: 'st-card-acts' }, cancel)));
    cancel.focus();
    try {
      const preview = await actions.preview(crew.id);
      if (token !== current) return;
      paintPreview(preview);
    } catch (error) {
      if (token !== current) return;
      const retry = h('button', {
        type: 'button',
        class: 'btn small',
        dataset: { act: 'dissolve-retry', crew: crew.id },
        text: tp('structures.removal_retry'),
        onclick: () => void opened(),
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
