
import { $, api, clear, errorBox, h, tag, when } from '../core/core.ts';
import { stamp } from '../shell/state.ts';
import { loadBrowsers } from './admin-browsers.ts';
import { codeChangeState, loginLine, profileBody, profileChangeState } from './logins-pure.ts';
import type { ProfileFields, ProfileForm } from './logins-pure.ts';
import { credentialJson, factorLine, browserMessage, creationOptions } from './passkeys-pure.ts';
import { errorStatus, missedTick } from '../core/core-pure.ts';

export type ReadOptions = import('../core/core-pure.ts').ReadOptions;
export type RequestError = {status?: number};
import type { Reply } from '../../../tests/front/types/api.generated.js';
import { tn, tp } from '../i18n/i18n-pure.ts';

export async function loadLogins(opts?: ReadOptions) {
  const view = $('#view-connexions');
  let profile = $('.cx-profil', view);
  let means = $('.cx-moyens', view);
  let browsers = $('.cx-navigateurs', view);
  let el = $('.cx-journal-zone', view);
  if (!profile || !means || !browsers || !el) {
    clear(view);
    profile = view.appendChild(h('div', { class: 'cx-profil' }));
    means = view.appendChild(h('div', { class: 'cx-moyens' }));
    browsers = view.appendChild(h('div', { class: 'cx-navigateurs' }));
    el = view.appendChild(h('div', { class: 'cx-journal-zone' }));
  }
  if (!opts || !profile.childNodes.length) loadProfile(profile);
  if (!opts || !means.childNodes.length) loadMeans(means);
  if (!opts || !browsers.childNodes.length) loadBrowsers(browsers);
  let data;
  try {
    data = await api('GET', '/api/v3/ui/logins?limit=200', undefined, opts);
  } catch (e) {
    if (missedTick(e)) return;
    if (errorStatus(e) !== 401) clear(el).appendChild(errorBox(e));
    return;
  }
  clear(el);
  const items = data.items || [];
  const ko = items.filter((l) => !l.ok).length;
  el.appendChild(h('div', { class: 'section-title' },
    h('span', { text: tp('admin.connexions_title', { n: tn('admin.n_attempts', items.length), echecs: ko ? tp('admin.connexions_failed', { n: tn('admin.n_failures', ko) }) : '' }) }),
    h('span', { class: 'sub', text: stamp() })));
  el.appendChild(h('div', { class: 'faint cx-note', text: tp(data.all ? 'admin.connexions_note_all' : 'admin.connexions_note_mine') }));
  if (!items.length) {
    el.appendChild(h('div', { class: 'empty', text: tp('admin.no_connexion') }));
    return;
  }
  const box = h('div', { class: 'card cx-journal' });
  items.forEach((l) => {
    const x = loginLine(l);
    box.appendChild(h('div', { class: `decision cx-line${x.ko ? ' ko' : ''}` },
      h('div', { class: 'row' },
        h('span', { class: 'mono cx-time', text: when(l.at) }),
        tag(x.status, x.ko ? 'warn' : 'frais'),
        h('span', { class: 'cx-who', text: x.qui }),
        tag(x.origine, l.origin === 'public' ? 'equipe' : 'hors'),
        l.method === 'passkey' ? tag('passkey', 'hors') : null,
        x.newAddress ? tag(tp('admin.new_address'), 'tour') : null),
      h('div', { class: 'meta' },
        h('span', { text: x.ip }),
        h('span', { text: x.navigateur, title: l.browser || '' }))));
  });
  el.appendChild(box);
}

async function loadProfile(zone: HTMLElement, notice?: string) {
  let me;
  try {
    me = await (api('GET', '/api/v3/ui/me') as Promise<Reply<'GET /api/v3/ui/me'>>);
  } catch (e) {
    if (errorStatus(e) !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const initial: ProfileFields = { displayName: me.user.display_name, email: me.user.email };
  const nameInput = h('input', { id: 'cx-profil-nom', type: 'text', maxlength: '100', autocomplete: 'name', value: initial.displayName });
  const emailInput = h('input', { id: 'cx-profil-mail', type: 'email', maxlength: '254', autocomplete: 'email', autocapitalize: 'none', spellcheck: 'false', value: initial.email });
  const codeInput = codeField('cx-profil-code');
  const state = h('span', { class: 'faint', role: 'status' });
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const save = h('button', { class: 'btn small primary', type: 'submit', text: tp('admin.save_profile') });
  const read = (): ProfileForm => ({ displayName: nameInput.value, email: emailInput.value, currentCode: codeInput.value });
  const show = () => {
    const s = profileChangeState(initial, read());
    save.disabled = s !== 'ready';
    state.textContent = s === 'ready' ? '' : tp(`admin.profile_state_${s}`);
  };
  [nameInput, emailInput, codeInput].forEach((input) => input.addEventListener('input', show));
  const form = h('form', { class: 'pp-form' },
    h('div', { class: 'field pp-field' }, h('label', { for: nameInput.id, text: tp('admin.display_name') }), nameInput),
    h('div', { class: 'field pp-field' }, h('label', { for: emailInput.id, text: tp('admin.email_address') }), emailInput),
    h('div', { class: 'field pp-field' }, h('label', { for: codeInput.id, text: tp('admin.code_for_email') }), codeInput),
    h('p', { class: 'pp-full faint hint', text: tp('admin.profile_login_hint', { login: me.user.login }) }),
    save, state);
  form.addEventListener('submit', async (ev: Event) => {
    ev.preventDefault();
    if (profileChangeState(initial, read()) !== 'ready') return;
    const body = profileBody(initial, read());
    save.disabled = true;
    state.textContent = tp('admin.saving_profile');
    try {
      await (api('PATCH', '/api/v3/ui/account', body) as Promise<Reply<'PATCH /api/v3/ui/account'>>);
      loadProfile(zone, tp('admin.profile_saved'));
    } catch (e) {
      codeInput.value = '';
      show();
      if (errorStatus(e) !== 401) clear(msg).appendChild(errorBox(e));
    }
  });
  show();
  clear(zone).appendChild(h('div', { class: 'card cx-means-card' },
    h('div', { class: 'pp-title' }, tp('admin.profile_title')), form, msg));
}

async function loadMeans(zone: HTMLElement, notice?: string) {
  let d;
  try {
    d = await api('GET', '/api/v3/ui/auth-factors');
  } catch (e) {
    if (errorStatus(e) !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const reload = () => loadMeans(zone);
  const say = (e: unknown) => { if (errorStatus(e) !== 401) clear(msg).appendChild(errorBox(e)); };
  // No-DB fallback {kind: 'code'} lacks created_at: keep cast as factor view.
  const factors = ((d.items || []) as import('./passkeys-pure.ts').PasskeyFactor[]);
  const passkeys = factors.filter((f) => f.kind === 'passkey').length;
  const changed = () => {
    loadMeans(zone, tp('admin.code_changed'));
    loadBrowsers($('.cx-navigateurs', $('#view-connexions')));
  };
  const lines = factors.map((f) => (f.kind === 'code' ? codeLine(f, changed) : averageLine(f, reload, say)));
  const knows = d.passkeys_available && window.PublicKeyCredential && navigator.credentials;
  clear(zone).appendChild(h('div', { class: 'card cx-means-card' },
    h('div', { class: 'pp-title' }, tp('admin.my_signins'),
      h('span', { class: 'faint', text: passkeys ? tp('admin.my_signins_hint') : '' })),
    lines,
    knows ? addForm(reload, say)
      : h('p', { class: 'faint hint', text: tp('admin.passkey_https_hint', { domaine: d.domain }) }),
    msg));
}

function codeField(id: string): HTMLInputElement {
  return h('input', { id, type: 'password', autocomplete: 'current-password', autocapitalize: 'none',
    spellcheck: 'false', placeholder: tp('admin.your_code') });
}

function averageLine(f: import('./passkeys-pure.ts').PasskeyFactor, reload: () => void, say: (e: unknown) => void): HTMLElement {
  const x = factorLine(f, when);
  const strip = h('div', { class: 'pp-full cx-strip', hidden: true });
  const open = (content: Node) => { clear(strip).appendChild(content); strip.hidden = false; };
  const rename = () => {
    const name = h('input', { type: 'text', maxlength: '60', value: f.label || '', 'aria-label': tp('admin.new_name') });
    const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('admin.rename'),
      onclick: async () => {
        ok.disabled = true;
        try {
          // Path holds passkey id so api() has no literal route key.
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
          // Path holds passkey id so api() has no literal route key.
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

function codeLine(f: import('./passkeys-pure.ts').PasskeyFactor, changed: () => void): HTMLElement {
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
        // Cleared on the next input event by show().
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
      // Contract types residentKey as string and excludeCredentials as nullable; cast for WebAuthn helpers.
      const publicKey = ((
        typeof PKC.parseCreationOptionsFromJSON === 'function'
          ? PKC.parseCreationOptionsFromJSON((o.options as PublicKeyCredentialCreationOptionsJSON))
          : creationOptions((o.options as import('./passkeys-pure.ts').PasskeyOptionsJson))
      ) as PublicKeyCredentialCreationOptions);
      const cred = ((
        await navigator.credentials.create({ publicKey })
      ) as PublicKeyCredential & { toJSON?: () => unknown });
      const json = typeof cred.toJSON === 'function' ? cred.toJSON()
        : credentialJson((((cred as unknown)) as import('./passkeys-pure.ts').PasskeyCredential));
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
