import { api, errorBox, h, when } from '../core/core.ts';
import { errorInfo, errorStatus } from '../core/core-pure.ts';
import { getAccountKind, getCurrentUser } from '../shell/state.ts';
import { admT, accessLinkAction, accessLinkRefusalText, canWithdrawAdministrator } from './admin-console-pure.ts';
import type { AdmUser, AccessLinkRow } from './admin-console-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

let links: AccessLinkRow[]|null = null;
// The account whose link waits for the administrator's code.
let asking: number|null = null;
let withdrawing: number|null = null;
// The link just created: its address is only ever known here.
let shown: { userId: number, url: string }|null = null;
let failure: { userId: number, error: Parameters<typeof errorBox>[0] }|null = null;

export async function loadAccessLinks(): Promise<void> {
  try {
    const reply = await (api('GET', '/api/v3/admin/access-links') as Promise<Reply<'GET /api/v3/admin/access-links'>>);
    links = reply.items || [];
  } catch (error) {
    return;
  }
}

async function act(userId: number, redraw: () => void, button: HTMLButtonElement, run: () => Promise<void>) {
  button.disabled = true;
  failure = null;
  try {
    await run();
    await loadAccessLinks();
  } catch (error) {
    if (errorStatus(error) === 401) return;
    failure = { userId, error: error as Parameters<typeof errorBox>[0] };
  }
  redraw();
}

export function createdStrip(login: string, url: string, done: () => void) {
  const field = h('input', { type: 'text', class: 'adm-search', readonly: true, value: url,
    'aria-label': admT('adm.access_url'), onfocus: (ev: Event) => (ev.currentTarget as HTMLInputElement).select() }) as HTMLInputElement;
  const copy = h('button', { class: 'btn small primary', type: 'button', text: admT('adm.access_copy'),
    onclick: async () => {
      try {
        await navigator.clipboard.writeText(url);
        copy.textContent = admT('adm.access_copied');
      } catch (error) {
        field.focus();
      }
    } });
  return h('div', { class: 'adm-access-shown' },
    h('div', { class: 'faint', text: admT('adm.access_once', { login }) }),
    field, copy,
    h('button', { class: 'btn small', type: 'button', text: admT('adm.access_done'),
      onclick: done }));
}

function codeStrip(text: string, label: string, run: (code: string, button: HTMLButtonElement) => void, cancel: () => void) {
  const code = h('input', { type: 'password', class: 'adm-search', autocomplete: 'current-password',
    placeholder: admT('adm.access_code'), 'aria-label': admT('adm.access_code') }) as HTMLInputElement;
  const submit = h('button', { class: 'btn small primary', type: 'submit', text: label }) as HTMLButtonElement;
  return h('form', { class: 'confirm adm-access-confirm', onsubmit: (ev: Event) => {
    ev.preventDefault();
    run(code.value, submit);
  } },
  h('div', { class: 'faint', text }),
  h('div', { class: 'actions' }, code, submit,
    h('button', { class: 'btn small', type: 'button', text: admT('adm.access_cancel'), onclick: cancel })));
}

function linkStrip(user: AdmUser, redraw: () => void) {
  return codeStrip(admT('adm.access_confirm', { login: user.login || '' }), admT('adm.access_do'), (code, button) => {
    void act(user.id, redraw, button, async () => {
      const created = await (api('POST', `/api/v3/admin/users/${user.id}/access-link`,
        { current_code: code }) as Promise<Reply<'POST /api/v3/admin/users/{user_id}/access-link'>>);
      asking = null;
      shown = { userId: user.id, url: created.url };
    });
  }, () => { asking = null; failure = null; redraw(); });
}

export function administratorControls(user: AdmUser, redraw: () => void, reload: () => void) {
  if (!canWithdrawAdministrator(user, getAccountKind())) return [];
  const error = failure?.userId === user.id && withdrawing === user.id ? refusalLine(failure.error) : null;
  if (withdrawing !== user.id) {
    return [h('button', { class: 'btn small danger', type: 'button', text: admT('adm.withdraw_admin'),
      onclick: () => { withdrawing = user.id; asking = null; failure = null; redraw(); } })];
  }
  return [codeStrip(admT('adm.withdraw_confirm', { login: user.login || '' }), admT('adm.withdraw_admin'), (code, button) => {
    void act(user.id, redraw, button, async () => {
      await api('POST', `/api/v3/admin/users/${user.id}/administrator/withdraw`, { current_code: code });
      withdrawing = null;
      reload();
    });
  }, () => { withdrawing = null; failure = null; redraw(); }), error];
}

export function refusalLine(error: Parameters<typeof errorBox>[0]): HTMLElement {
  const { body } = errorInfo(error);
  const text = accessLinkRefusalText(body?.error, body?.retry_after_s);
  return text ? h('div', { class: 'error-line', role: 'alert', text }) : errorBox(error);
}

export function accessLinkControls(user: AdmUser, redraw: () => void) {
  const action = accessLinkAction(user, getCurrentUser()?.login ?? null, links);
  const error = failure?.userId === user.id && withdrawing !== user.id ? refusalLine(failure.error) : null;
  const strip = shown?.userId === user.id ? createdStrip(user.login || '', shown.url, () => { shown = null; redraw(); }) : null;
  if (action.kind === 'none') return [strip, error];
  if (action.kind === 'create') {
    if (strip) return [strip, error];
    if (asking === user.id) return [linkStrip(user, redraw), error];
    return [h('button', { class: 'btn small', type: 'button', text: admT('adm.access_create'),
      onclick: () => { asking = user.id; withdrawing = null; failure = null; redraw(); } }), error];
  }
  return [
    h('span', { class: 'faint adm-own', text: admT('adm.access_pending', { when: when(action.expiresAt) }) }),
    h('button', { class: 'btn small danger', type: 'button', text: admT('adm.access_revoke'),
      onclick: (ev: Event) => {
        void act(user.id, redraw, ev.currentTarget as HTMLButtonElement, async () => {
          await api('POST', `/api/v3/admin/access-links/${action.linkId}/revoke`);
          if (shown?.userId === user.id) shown = null;
        });
      } }),
    strip,
    error,
  ];
}
