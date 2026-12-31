import { api, clear, h, when } from '../core/core.ts';
import { apiKeyProviders, toolDisplayName } from '../core/tools.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { action } from '../machines/machines.ts';
import { entrustMachines, entrustProgress, entrustStops, keyProblem, keySectionId, keyView, machineChoice, newSubscriptionProblem } from './managed-key-pure.ts';
import type { KeyView } from './managed-key-pure.ts';
import type { AccessAccount, AccessRow } from './machine-access-pure.ts';

type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
type KeyAccount = AccessAccount & {id: number};

let addBlock: {id: string, node: HTMLElement}|null = null;
let drawerBlock: {id: string, node: HTMLElement}|null = null;

function keyInput(): HTMLInputElement {
  return h('input', {
    class: 'wh-input', type: 'password', name: 'odea-api-key', autocomplete: 'new-password', spellcheck: 'false',
    autocapitalize: 'off', maxlength: '4096',
  });
}

function field(label: string, control: HTMLElement): HTMLElement {
  return h('label', { class: 'wh-field' }, h('span', { class: 'wh-field-lbl', text: label }), control);
}

function showProblem(msg: HTMLElement, problem: string): void {
  clear(msg).appendChild(h('div', { class: 'error-line', text: problem }));
}

function keyForm(c: KeyAccount, view: KeyView, msg: HTMLElement, onReload: () => Promise<void>): HTMLElement {
  const input = keyInput();
  const submit = h('button', { class: 'btn small', type: 'submit', text: view.submitText });
  const form = h('form', { class: 'wh-form' },
    field(tp('abonnements.key_field'), input),
    h('p', { class: 'wh-hint', text: tp('abonnements.key_never_shown') }),
    h('div', { class: 'wh-actions' }, submit));
  form.addEventListener('submit', (ev: Event) => {
    ev.preventDefault();
    const problem = keyProblem(input.value);
    if (problem) {
      showProblem(msg, problem);
      return;
    }
    const key = input.value.trim();
    input.value = '';
    action([submit, input], msg, async () => {
      await (api('PUT', `/api/v3/ui/tool-accounts/${c.id}/credential`, { api_key: key }) as Promise<Reply<'PUT /api/v3/ui/tool-accounts/{account_id}/credential'>>);
      drawerBlock = null;
    }, onReload);
  });
  return form;
}

function removeRow(c: KeyAccount, msg: HTMLElement, onReload: () => Promise<void>): HTMLElement {
  const row = h('div', { class: 'cp-end-row' });
  const showIdle = () => {
    clear(row).appendChild(h('button', { class: 'btn small', type: 'button', text: tp('abonnements.key_remove'), onclick: showConfirm }));
  };
  const showConfirm = () => {
    const yes = h('button', { class: 'btn small danger', type: 'button', text: tp('abonnements.key_remove_confirm') });
    const no = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: showIdle });
    yes.addEventListener('click', () => action([yes, no], msg, async () => {
      await (api('DELETE', `/api/v3/ui/tool-accounts/${c.id}/credential`) as Promise<Reply<'DELETE /api/v3/ui/tool-accounts/{account_id}/credential'>>);
      drawerBlock = null;
    }, onReload));
    clear(row).append(h('p', { class: 'faint', text: tp('abonnements.key_remove_notice') }), yes, ' ', no);
  };
  showIdle();
  return row;
}

function managedSection(c: KeyAccount, view: KeyView, onReload: () => Promise<void>): HTMLElement {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  return h('div', { class: 'sp-dr-sec' },
    h('div', { class: 'sp-dr-sec-h' }, h('span', { text: tp('abonnements.key_title') })),
    view.stored ? null : h('p', { class: 'warn-line', text: tp('abonnements.key_none') }),
    view.storedAt ? h('p', { class: 'faint', text: tp('abonnements.key_stored', { when: when(view.storedAt) }) }) : null,
    view.fingerprint ? h('p', { class: 'faint', text: tp('abonnements.key_fingerprint', { fingerprint: view.fingerprint }) }) : null,
    keyForm(c, view, msg, onReload),
    view.removable ? removeRow(c, msg, onReload) : null,
    msg);
}

function foundKeyRow(c: KeyAccount, machine: string, msg: HTMLElement, onReload: () => Promise<void>): HTMLElement {
  const row = h('div', { class: 'cp-end-row' });
  const showIdle = () => {
    clear(row).appendChild(h('button', {
      class: 'btn small', type: 'button', text: tp('abonnements.key_use_found', { machine }), onclick: showConfirm,
    }));
  };
  const showConfirm = () => {
    const yes = h('button', { class: 'btn small primary', type: 'button', text: tp('abonnements.key_entrust') });
    const no = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: showIdle });
    yes.addEventListener('click', () => action([yes, no], msg, async () => {
      await (api('POST', '/api/v3/ui/key-entrustments', { account_id: c.id, machine, confirm: true }) as
        Promise<Reply<'POST /api/v3/ui/key-entrustments'>>);
      drawerBlock = null;
    }, onReload));
    clear(row).append(h('p', { class: 'faint', text: tp('abonnements.key_use_found_notice', { machine }) }), yes, ' ', no);
  };
  showIdle();
  return row;
}

function entrustSection(c: KeyAccount, view: KeyView, onReload: () => Promise<void>): HTMLElement {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const stops = entrustStops(c);
  const progress = entrustProgress(c);
  return h('details', { class: 'sp-dr-sec wh-fallback', open: !!progress },
    h('summary', { class: 'wh-fallback-sum', text: tp('abonnements.key_entrust') }),
    h('p', { class: 'faint', text: tp('abonnements.key_entrust_notice') }),
    stops.length ? h('p', { class: 'warn-line', text: tp('abonnements.key_entrust_stops', { tools: stops.map(toolDisplayName).join(', ') }) }) : null,
    progress ? h('p', { class: progress.underWay ? 'faint' : 'warn-line', text: progress.text }) : null,
    progress?.underWay ? null : entrustMachines(c).map((machine) => foundKeyRow(c, machine, msg, onReload)),
    keyForm(c, view, msg, onReload),
    msg);
}

export function keyDrawerSection(c: KeyAccount, onReload: () => Promise<void>): HTMLElement|null {
  const view = keyView(c);
  if (!view) return null;
  const id = keySectionId(c, currentAppLanguage());
  if (drawerBlock?.id !== id) {
    drawerBlock = { id, node: (view.mode === 'managed' ? managedSection : entrustSection)(c, view, onReload) };
  }
  return drawerBlock.node;
}

export function machineChoiceButton(c: KeyAccount, row: AccessRow, onReload: () => Promise<void>): HTMLElement|null {
  const choice = machineChoice(c, row);
  if (!choice) return null;
  const msg = h('span', { class: 'inv-msg', role: 'status' });
  const button = h('button', { class: 'btn small', type: 'button', text: choice.text, 'aria-label': `${choice.text} · ${row.machine}` });
  button.addEventListener('click', () => action([button], msg, () => api('POST', '/api/v3/ui/machines/choices', {
    machine_id: row.machineId, kind: 'tool_account', tool_account_id: c.id, state: choice.state,
  }), onReload));
  return h('span', { class: 'sp-key-choice' }, button, msg);
}

function buildAddBlock(providers: ReturnType<typeof apiKeyProviders>, onCreated: (id: number) => Promise<void>): HTMLElement {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const provider = h('select', { class: 'wh-input' }, providers.map((p) => h('option', { value: p.id, text: p.name })));
  const name = h('input', { class: 'wh-input', type: 'text', maxlength: '100', autocomplete: 'off' });
  const key = keyInput();
  const submit = h('button', { class: 'btn small', type: 'submit', text: tp('abonnements.key_add_submit') });
  const form = h('form', { class: 'wh-form' },
    h('div', { class: 'wh-grid' },
      field(tp('abonnements.key_add_provider'), provider),
      field(tp('abonnements.key_add_name'), name)),
    field(tp('abonnements.key_field'), key),
    h('p', { class: 'wh-hint', text: `${tp('abonnements.key_never_shown')} ${tp('abonnements.key_add_notice')}` }),
    h('div', { class: 'wh-actions' }, submit),
    msg);
  form.addEventListener('submit', (ev: Event) => {
    ev.preventDefault();
    const problem = newSubscriptionProblem(name.value, key.value);
    if (problem) {
      showProblem(msg, problem);
      return;
    }
    const secret = key.value.trim();
    key.value = '';
    let createdId = 0;
    action([submit, key], msg, async () => {
      const created = await (api('POST', '/api/v3/ui/tool-accounts', {
        provider: provider.value, label: name.value.trim(), api_key: secret,
      }) as Promise<Reply<'POST /api/v3/ui/tool-accounts'>>);
      createdId = created.account_id;
      addBlock = null;
    }, () => onCreated(createdId));
  });
  return h('details', { class: 'card sp-settings-block sp-key-add' },
    h('summary', { text: tp('abonnements.key_add_title') }), form);
}

/** Kept between two draws of the screen, so that a refresh erases nothing being typed (#3296). */
export function addKeyBlock(onCreated: (id: number) => Promise<void>): HTMLElement|null {
  const providers = apiKeyProviders();
  if (!providers.length) return null;
  const id = [currentAppLanguage(), ...providers.map((p) => p.id)].join('|');
  if (addBlock?.id !== id) addBlock = { id, node: buildAddBlock(providers, onCreated) };
  return addBlock.node;
}
