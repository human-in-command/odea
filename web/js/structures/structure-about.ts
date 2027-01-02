import { appendAll, clear, copyText, h } from '../core/core-dom.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { listed } from './structure-lists-pure.ts';
import type { Crew } from './structure-lists-pure.ts';
import type { Plan } from './structure-model-pure.ts';
import { field, head } from './structure-panel.ts';
import { parsePlanJson } from './structure-plan-pure.ts';
import { archiveMode, buildRemoveBody } from './structure-removal-pure.ts';
import type { CrewRemovalPreview } from './structure-removal-pure.ts';
import { removalPreviewNode } from './structure-removal.ts';
import { forgetReason } from './structure-shelf.ts';
import { source } from './structure-source.ts';

export interface About { name: string; purpose: string }
export type AboutField = keyof About;

const NAME_MAX = 100;
const PURPOSE_MAX = 300;
const REASON_MAX = 500;

const archiveNotices = new Map<number, string>();

export interface Archiving {
  id: number;
  crews: readonly Pick<Crew, 'id' | 'name'>[];
  unsaved: boolean;
  send(reason: string, dissolveOnlyCrew?: boolean): Promise<string>;
  preview(crew: number): Promise<CrewRemovalPreview>;
  graceful(crew: Pick<Crew, 'id' | 'name'>, reason: string): Promise<string>;
}

export function archiveHost(
  id: number,
  crews: readonly Pick<Crew, 'id' | 'name'>[],
  unsaved: boolean,
  afterArchive: () => Promise<void>,
  reload: () => Promise<void> = async () => {},
): Archiving {
  if (crews.length === 0) archiveNotices.delete(id);
  return {
    id,
    crews,
    unsaved,
    send: async (reason, dissolveOnlyCrew) => {
      try {
        await source.archive(id, reason, dissolveOnlyCrew);
      } catch (error) {
        return flawOf(error).why;
      }
      archiveNotices.delete(id);
      forgetReason(id);
      await afterArchive();
      return '';
    },
    preview: (crew) => source.removalPreview(crew),
    graceful: async (crew, reason) => {
      try {
        await source.removeCrew(crew.id, buildRemoveBody(reason, false));
      } catch (error) {
        return flawOf(error).why;
      }
      archiveNotices.set(id, tp('structures.archive_waiting_note', { crew: crew.name }));
      await reload();
      return '';
    },
  };
}

function archiving(on: Archiving): HTMLElement {
  const box = h('div', { class: 'st-field' }) as HTMLElement;
  const mode = archiveMode(on.crews);
  const blocked = on.unsaved ? tp('structures.catalog_save_first')
    : mode === 'blocked' ? tn('structures.archive_followed', on.crews.length, { names: listed(on.crews.map((crew) => crew.name)) }) : '';
  const button = (act: string, text: string, onclick: () => void, disabled = false, tone = ''): HTMLButtonElement =>
    h('button', { type: 'button', class: tone ? `btn ${tone}` : 'btn', dataset: { act }, text: tp(text), disabled, onclick }) as HTMLButtonElement;
  let token = 0;

  const closed = (): void => {
    token += 1;
    const note = archiveNotices.get(on.id) || '';
    clear(box);
    appendAll(box, [
      button('archive-open', mode === 'with_only_crew' ? 'structures.archive_with_crew' : 'structures.archive',
        mode === 'with_only_crew' ? () => void askedWithCrew() : askedDirect, !!blocked),
      blocked ? h('p', { class: 'st-note', text: blocked }) : null,
      !blocked && note ? h('p', { class: 'st-note', role: 'status', text: note }) : null,
    ]);
  };

  const askedDirect = (): void => {
    const reason = h('input', { class: 'st-entry st-grow', type: 'text', maxlength: String(REASON_MAX), dataset: { field: 'about:archive' },
      placeholder: tp('structures.archive_example'), 'aria-label': tp('structures.archive_why') }) as HTMLInputElement;
    const failed = h('p', { class: 'st-note st-fill-error', role: 'status' }) as HTMLElement;
    const confirm = button('archive', 'structures.archive_confirm', () => {
      confirm.disabled = true;
      failed.textContent = '';
      void on.send(reason.value.trim()).then((why) => {
        failed.textContent = why;
        confirm.disabled = false;
      });
    });
    clear(box);
    appendAll(box, [h('b', { text: tp('structures.archive') }), reason,
      h('div', { class: 'st-card-acts' }, confirm, button('archive-cancel', 'common.cancel', closed)), failed]);
    reason.focus();
  };

  const paintCrewArchive = (onlyCrew: Pick<Crew, 'id' | 'name'>, preview: CrewRemovalPreview): void => {
    const reason = h('input', { class: 'st-entry st-grow', type: 'text', maxlength: String(REASON_MAX), dataset: { field: 'about:archive' },
      placeholder: tp('structures.archive_example'), 'aria-label': tp('structures.archive_why') }) as HTMLInputElement;
    const failed = h('p', { class: 'st-note st-fill-error', role: 'status' }) as HTMLElement;
    const graceful = button('archive-graceful', 'structures.dissolve_graceful', () => void run('graceful'), false, 'small primary');
    const dissolve = button('archive-dissolve', 'structures.archive_dissolve_now', () => void run('dissolve'), false, 'small danger');
    const cancel = button('archive-cancel', 'common.cancel', closed, false, 'small');
    const run = async (which: 'graceful' | 'dissolve'): Promise<void> => {
      graceful.disabled = true;
      dissolve.disabled = true;
      cancel.disabled = true;
      failed.textContent = '';
      const why = which === 'graceful'
        ? await on.graceful(onlyCrew, reason.value.trim())
        : await on.send(reason.value.trim(), true);
      if (!why) {
        if (which === 'graceful') closed();
        return;
      }
      failed.textContent = why;
      graceful.disabled = false;
      dissolve.disabled = false;
      cancel.disabled = false;
    };
    clear(box);
    appendAll(box, [
      h('b', { text: tp('structures.archive') }),
      removalPreviewNode(preview),
      reason,
      h('div', { class: 'st-card-acts' }, graceful, dissolve, cancel),
      failed,
    ]);
    reason.focus();
  };

  const askedWithCrew = async (): Promise<void> => {
    const onlyCrew = on.crews[0];
    if (!onlyCrew) return;
    archiveNotices.delete(on.id);
    const current = ++token;
    const cancel = button('archive-cancel', 'common.cancel', closed, false, 'small');
    clear(box);
    appendAll(box, [
      h('b', { text: tp('structures.archive') }),
      h('p', { class: 'st-note', role: 'status', text: tp('structures.removal_loading') }),
      h('div', { class: 'st-card-acts' }, cancel),
    ]);
    cancel.focus();
    try {
      const preview = await on.preview(onlyCrew.id);
      if (token !== current) return;
      paintCrewArchive(onlyCrew, preview);
    } catch (error) {
      if (token !== current) return;
      const retry = button('archive-retry', 'structures.removal_retry', () => void askedWithCrew(), false, 'small');
      clear(box);
      appendAll(box, [
        h('b', { text: tp('structures.archive') }),
        h('p', { class: 'st-note st-fill-error', role: 'status', text: flawOf(error).why }),
        h('div', { class: 'st-card-acts' }, retry, cancel),
      ]);
      retry.focus();
    }
  };

  closed();
  return box;
}

function planJsonSection(plan: Plan, onApply: (next: Plan) => void): HTMLElement {
  const box = h('div', { class: 'st-field' }) as HTMLElement;
  let current = plan;
  const copy = (): void => {
    const status = h('p', { class: 'st-note', role: 'status', hidden: true }) as HTMLElement;
    const copyBtn = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'plan-json-copy' },
      text: tp('structures.plan_json_copy'),
      onclick: () => {
        void copyText(JSON.stringify(current, null, 2)).then((ok) => {
          if (!ok) return;
          status.textContent = tp('structures.plan_json_copied');
          status.hidden = false;
        });
      },
    }) as HTMLButtonElement;
    const pasteBtn = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'plan-json-open' },
      text: tp('structures.plan_json_paste'), onclick: paste,
    }) as HTMLButtonElement;
    clear(box);
    appendAll(box, [h('b', { text: tp('structures.plan_json_title') }), h('div', { class: 'st-card-acts' }, copyBtn, pasteBtn), status]);
  };
  const paste = (): void => {
    const textarea = h('textarea', {
      class: 'st-entry', rows: '6', dataset: { field: 'about:plan-json' },
      placeholder: tp('structures.plan_json_placeholder'), 'aria-label': tp('structures.plan_json_paste'),
    }) as HTMLTextAreaElement;
    const error = h('p', { class: 'st-note st-fill-error', role: 'status', hidden: true }) as HTMLElement;
    const apply = h('button', {
      type: 'button', class: 'btn small primary', dataset: { act: 'plan-json-apply' },
      text: tp('structures.plan_json_apply'),
      onclick: () => {
        const parsed = parsePlanJson(textarea.value);
        if (parsed.error) {
          error.textContent = tp(`structures.plan_json_${parsed.error}`);
          error.hidden = false;
          textarea.focus();
          return;
        }
        current = parsed.plan;
        onApply(parsed.plan);
        copy();
      },
    }) as HTMLButtonElement;
    const cancel = h('button', {
      type: 'button', class: 'btn small', dataset: { act: 'plan-json-cancel' },
      text: tp('common.cancel'), onclick: copy,
    }) as HTMLButtonElement;
    clear(box);
    appendAll(box, [h('b', { text: tp('structures.plan_json_title') }), textarea, h('div', { class: 'st-card-acts' }, apply, cancel), error]);
    textarea.focus();
  };
  copy();
  return box;
}

export function paintAbout(panel: HTMLElement, about: About, editable: boolean, change: (next: About) => void, onClose: () => void,
  archive: Archiving | null, plan?: Plan, onPlanJson?: (next: Plan) => void): void {
  clear(panel);
  const held = { ...about };
  const name = h('input', { class: 'st-entry st-grow', type: 'text', maxlength: String(NAME_MAX), value: about.name,
    dataset: { field: 'about:name' }, 'aria-label': tp('structures.about_name') }) as HTMLInputElement;
  const purpose = h('textarea', { class: 'st-entry', rows: '3', maxlength: String(PURPOSE_MAX), dataset: { field: 'about:purpose' },
    placeholder: tp('structures.purpose_example'), 'aria-label': tp('structures.purpose') }) as HTMLTextAreaElement;
  name.value = about.name;
  purpose.value = about.purpose;
  name.addEventListener('change', () => {
    const typed = name.value.trim().slice(0, NAME_MAX);
    if (!typed) { name.value = held.name; return; }
    held.name = typed;
    change({ ...held });
  });
  purpose.addEventListener('change', () => {
    held.purpose = purpose.value.trim().slice(0, PURPOSE_MAX);
    change({ ...held });
  });
  const shown = (text: string): HTMLElement => h('p', { class: 'st-brief-full', text: text || '—' }) as HTMLElement;
  appendAll(panel, [
    head(tp('structures.about_title'), onClose),
    field(tp('structures.about_name'), editable ? name : shown(about.name)),
    field(tp('structures.purpose'), ...(editable ? [purpose, h('p', { class: 'st-note', text: tp('structures.purpose_note') })] : [shown(about.purpose)])),
    ...(editable && plan && onPlanJson ? [h('hr'), planJsonSection(plan, onPlanJson)] : []),
    ...(archive ? [h('hr'), archiving(archive)] : []),
  ]);
}
