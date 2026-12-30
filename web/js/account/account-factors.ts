import { api, clear, errorBox, h, when } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { credentialJson, factorLine, browserMessage, creationOptions } from '../admin/passkeys-pure.ts';
import { codeField } from './account-code-field.ts';
import { codeChangeState } from './account-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export async function loadMeans(zone: HTMLElement, onCodeChanged: () => void, notice?: string) {
  let d;
  try {
    d = await api('GET', '/api/v3/ui/auth-factors');
  } catch (e) {
    if (errorStatus(e) !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const reload = () => loadMeans(zone, onCodeChanged);
  const say = (e: unknown) => { if (errorStatus(e) !== 401) clear(msg).appendChild(errorBox(e)); };
  const factors = ((d.items || []) as import('../admin/passkeys-pure.ts').PasskeyFactor[]);
  const passkeys = factors.filter((f) => f.kind === 'passkey').length;
  const changed = () => {
    loadMeans(zone, onCodeChanged, tp('admin.code_changed'));
    onCodeChanged();
  };
  const lines = factors.map((f) => (f.kind === 'code' ? codeLine(f, changed) : passkeyLine(f, reload, say)));
  const knows = d.passkeys_available && window.PublicKeyCredential && navigator.credentials;
  clear(zone).appendChild(h('div', { class: 'card cx-means-card' },
    h('div', { class: 'pp-title' }, tp('admin.my_signins'),
      h('span', { class: 'faint', text: passkeys ? tp('admin.my_signins_hint') : '' })),
    lines,
    knows ? addForm(reload, say)
      : h('p', { class: 'faint hint', text: tp('admin.passkey_https_hint', { domain: d.domain }) }),
    msg));
}

function passkeyLine(f: import('../admin/passkeys-pure.ts').PasskeyFactor, reload: () => void, say: (e: unknown) => void): HTMLElement {
  const x = factorLine(f, when);
  const strip = h('div', { class: 'pp-full cx-strip', hidden: true });
  const open = (content: Node) => { clear(strip).appendChild(content); strip.hidden = false; };
  const rename = () => {
    const name = h('input', { type: 'text', maxlength: '60', value: f.label || '', 'aria-label': tp('admin.new_name') });
    const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('admin.rename'),
      onclick: async () => {
        ok.disabled = true;
        try {
          await ((
            api('PATCH', `/api/v3/ui/passkeys/${f.id}`, { label: name.value })) as Promise<Reply<'PATCH /api/v3/ui/passkeys/{factor_id}'>>);
          reload();
        }
        catch (e) { ok.disabled = false; say(e); }
      } });
    open(h('div', { class: 'pp-form' }, h('div', { class: 'field pp-field' }, name), ok,
      h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: () => { strip.hidden = true; } })));
    name.focus();
  };
  const withdraw = () => {
    const code = codeField(`cx-ret-${f.id}`);
    const ok = h('button', { class: 'btn small danger', type: 'button', text: tp('admin.remove_passkey'),
      onclick: async () => {
        if (!code.value) { code.focus(); return; }
        ok.disabled = true;
        try {
          await ((
            api('POST', `/api/v3/ui/passkeys/${f.id}/withdraw`, { code: code.value })) as Promise<Reply<'POST /api/v3/ui/passkeys/{factor_id}/withdraw'>>);
          reload();
        }
        catch (e) { ok.disabled = false; code.value = ''; say(e); }
      } });
    open(h('div', { class: 'pp-form' },
      h('div', { class: 'field pp-field' }, h('label', { for: code.id, text: tp('admin.your_code_to_confirm') }), code), ok,
      h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'), onclick: () => { strip.hidden = true; } })));
    code.focus();
  };
  return h('div', { class: 'pp-line' },
    h('div', { class: 'pp-who' }, h('b', { text: x.title }), h('span', { class: 'faint', text: x.detail })),
    h('button', { class: 'btn small', type: 'button', text: tp('admin.rename'), onclick: rename }),
    h('button', { class: 'btn small danger', type: 'button', text: tp('admin.retire_dots'), onclick: withdraw }),
    strip);
}

function codeLine(f: import('../admin/passkeys-pure.ts').PasskeyFactor, changed: () => void): HTMLElement {
  const x = factorLine(f, when);
  const strip = h('div', { class: 'pp-full cx-strip', hidden: true });
  const open = () => {
    const field = (id: string, label: string, autocomplete: string) => {
      const input = h('input', { id, type: 'password', autocomplete, autocapitalize: 'none', spellcheck: 'false' });
      return { input, el: h('div', { class: 'field pp-field' }, h('label', { for: id, text: label }), input) };
    };
    const current = field('cx-code-current', tp('admin.code_current'), 'current-password');
    const next = field('cx-code-new', tp('admin.code_new'), 'new-password');
    const confirm = field('cx-code-confirm', tp('admin.code_confirm'), 'new-password');
    const state = h('span', { class: 'faint', role: 'status' });
    const ok = h('button', { class: 'btn small primary', type: 'submit', text: tp('admin.save_code') });
    const inputs = [current.input, next.input, confirm.input];
    const read = () => codeChangeState(current.input.value, next.input.value, confirm.input.value);
    const show = () => {
      const s = read();
      ok.disabled = s !== 'ready';
      state.textContent = s === 'ready' ? '' : tp(`admin.code_state_${s}`);
    };
    const empty = () => inputs.forEach((input) => { input.value = ''; });
    inputs.forEach((input) => input.addEventListener('input', show));
    const form = h('form', { class: 'pp-form' },
      h('p', { class: 'pp-full faint hint', text: tp('admin.change_code_warning') }),
      current.el, next.el, confirm.el, ok,
      h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'),
        onclick: () => { empty(); strip.hidden = true; } }),
      state);
    form.addEventListener('submit', async (ev: Event) => {
      ev.preventDefault();
      if (read() !== 'ready') return;
      const body = { current_code: current.input.value, new_code: next.input.value };
      empty();
      ok.disabled = true;
      state.textContent = tp('admin.checking_code');
      try {
        await api('POST', '/api/v3/ui/account/code', body);
        changed();
      } catch (e) {
        show();
        if ((e as {status?: number}).status !== 401) clear(state).appendChild(errorBox(e));
        current.input.focus();
      }
    });
    show();
    clear(strip).appendChild(form);
    strip.hidden = false;
    current.input.focus();
  };
  return h('div', { class: 'pp-line' },
    h('div', { class: 'pp-who' }, h('b', { text: x.title }), h('span', { class: 'faint', text: x.detail })),
    h('button', { class: 'btn small', type: 'button', text: tp('admin.change_code'), onclick: open }),
    strip);
}

function addForm(reload: () => void, say: (e: unknown) => void): HTMLElement {
  const name = h('input', { id: 'cx-pk-nom', type: 'text', maxlength: '60', autocomplete: 'off',
    placeholder: tp('admin.passkey_name_ph') });
  const code = codeField('cx-pk-code');
  const state = h('span', { class: 'faint', role: 'status' });
  const go = h('button', { class: 'btn small primary', type: 'button', text: tp('admin.add_passkey') });
  go.onclick = async () => {
    if (!code.value) { code.focus(); return; }
    go.disabled = true;
    state.textContent = tp('admin.checking_code');
    try {
      const o = await api('POST', '/api/v3/ui/passkeys/options', { code: code.value, label: name.value.trim() || null });
      code.value = '';
      state.textContent = tp('admin.follow_browser');
      const PKC = window.PublicKeyCredential;
      const publicKey = ((
        typeof PKC.parseCreationOptionsFromJSON === 'function'
          ? PKC.parseCreationOptionsFromJSON((o.options as PublicKeyCredentialCreationOptionsJSON))
          : creationOptions((o.options as import('../admin/passkeys-pure.ts').PasskeyOptionsJson))
      ) as PublicKeyCredentialCreationOptions);
      const cred = ((
        await navigator.credentials.create({ publicKey })
      ) as PublicKeyCredential & { toJSON?: () => unknown });
      const json = typeof cred.toJSON === 'function' ? cred.toJSON()
        : credentialJson((((cred as unknown)) as import('../admin/passkeys-pure.ts').PasskeyCredential));
      await api('POST', '/api/v3/ui/passkeys/register', { ceremony: o.ceremony, credential: json });
      reload();
    } catch (e) {
      go.disabled = false;
      code.value = '';
      if (errorStatus(e)) { state.textContent = ''; say(e); }
      else state.textContent = browserMessage(e) || tp('admin.cancelled');
    }
  };
  return h('div', { class: 'pp-form cx-ajout' },
    h('div', { class: 'field pp-field' }, h('label', { for: name.id, text: tp('admin.passkey_name') }), name),
    h('div', { class: 'field pp-field' }, h('label', { for: code.id, text: tp('admin.your_code_to_confirm') }), code),
    go, state);
}
