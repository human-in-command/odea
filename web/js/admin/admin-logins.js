/*
 * Odea v2 — admin-logins.js:
 * Connection log (`loadLogins`) and signed-in user sign-in methods / passkey management
 * (`loadMeans`, passkey registration, rename, and code-confirmed withdrawal).
 *
 * Native ES module, no build tool; leaf module re-exported by `admin.js`.
 */

import { $, api, clear, errorBox, h, tag, when } from '../core/core.js';
import { stamp } from '../shell/state.js';
import { codeChangeState, loginLine } from './logins-pure.js';
import { credentialJson, factorLine, browserMessage, creationOptions } from './passkeys-pure.js';
import { missedTick } from '../core/core-pure.js';

/** @typedef {import('../core/core-pure.js').ReadOptions} ReadOptions */
/** @typedef {{status?: number}} RequestError the failure of a call: its HTTP status, if any */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
import { tn, tp } from '../i18n/i18n-pure.js';

// -- connection log -----------------------------------------------------------------------

/**
 * Connections to the interface, most recent first: time, successful or not, account, real
 * IP, origin (local network or Internet), browser. `opts`: the options of `api` (`{delayMs}`).
 */
/** @param {ReadOptions} [opts] */
export async function loadLogins(opts) {
  const view = $('#view-connexions');
  let means = $('.cx-moyens', view);
  let el = $('.cx-journal-zone', view);
  if (!means || !el) {
    clear(view);
    means = view.appendChild(h('div', { class: 'cx-moyens' }));
    el = view.appendChild(h('div', { class: 'cx-journal-zone' }));
  }
  if (!opts || !means.childNodes.length) loadMeans(means);
  let data;
  try {
    data = await api('GET', '/api/v3/ui/logins?limit=200', undefined, opts);
  } catch (e) {
    if (missedTick(e)) return;
    if (e.status !== 401) clear(el).appendChild(errorBox(e));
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

// -- my sign-in methods -------------------------------------------------------------------

/** @param {HTMLElement} zone @param {string} [notice] */
async function loadMeans(zone, notice) {
  let d;
  try {
    d = await api('GET', '/api/v3/ui/auth-factors');
  } catch (e) {
    if (e.status !== 401) clear(zone).appendChild(errorBox(e));
    return;
  }
  const msg = h('div', { class: 'pp-msg', role: 'status', text: notice || '' });
  const reload = () => loadMeans(zone);
  /** @param {RequestError} e */
  const say = (e) => { if (e.status !== 401) clear(msg).appendChild(errorBox(e)); };
  // The no-database fallback item {kind: 'code'} has no created_at, which factorLine reads as it always
  // did (a discrepancy noted in thread #6448, not corrected here): the list is typed as the factor view.
  const factors = /** @type {import('./passkeys-pure.js').PasskeyFactor[]} */ (d.items || []);
  const passkeys = factors.filter((f) => f.kind === 'passkey').length;
  const changed = () => loadMeans(zone, tp('admin.code_changed'));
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

/** @param {string} id @returns {HTMLInputElement} */
function codeField(id) {
  return h('input', { id, type: 'password', autocomplete: 'current-password', autocapitalize: 'none',
    spellcheck: 'false', placeholder: tp('admin.your_code') });
}

/**
 * @param {import('./passkeys-pure.js').PasskeyFactor} f
 * @param {() => void} reload
 * @param {(e: RequestError) => void} say
 * @returns {HTMLElement}
 */
function averageLine(f, reload, say) {
  const x = factorLine(f, when);
  const strip = h('div', { class: 'pp-full cx-strip', hidden: true });
  /** @param {Node} content */
  const open = (content) => { clear(strip).appendChild(content); strip.hidden = false; };
  const rename = () => {
    const name = h('input', { type: 'text', maxlength: '60', value: f.label || '', 'aria-label': tp('admin.new_name') });
    const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('admin.rename'),
      onclick: async () => {
        ok.disabled = true;
        try {
          // The path holds the passkey id, so api() has no route key for it: the answer type is named here.
          await /** @type {Promise<Reply<'PATCH /api/v3/ui/passkeys/{factor_id}'>>} */ (
            api('PATCH', `/api/v3/ui/passkeys/${f.id}`, { label: name.value }));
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
          // The path holds the passkey id, so api() has no route key for it: the answer type is named here.
          await /** @type {Promise<Reply<'POST /api/v3/ui/passkeys/{factor_id}/withdraw'>>} */ (
            api('POST', `/api/v3/ui/passkeys/${f.id}/withdraw`, { code: code.value }));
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

/**
 * The personal code line and the form that changes it.
 * @param {import('./passkeys-pure.js').PasskeyFactor} f
 * @param {() => void} changed
 * @returns {HTMLElement}
 */
function codeLine(f, changed) {
  const x = factorLine(f, when);
  const strip = h('div', { class: 'pp-full cx-strip', hidden: true });
  const open = () => {
    /** @param {string} id @param {string} label @param {string} autocomplete */
    const field = (id, label, autocomplete) => {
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
    form.addEventListener('submit', async (/** @type {Event} */ ev) => {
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
        // Under the form that was refused; the next keystroke replaces it with the form's state.
        if (/** @type {{status?: number}} */ (e).status !== 401) clear(state).appendChild(errorBox(e));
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

/** @param {() => void} reload @param {(e: RequestError) => void} say @returns {HTMLElement} */
function addForm(reload, say) {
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
      // The server's options carry the WebAuthn JSON shape (the contract types residentKey as a string and
      // excludeCredentials as nullable): the two helpers each take that shape, named at their call.
      const publicKey = /** @type {PublicKeyCredentialCreationOptions} */ (
        typeof PKC.parseCreationOptionsFromJSON === 'function'
          ? PKC.parseCreationOptionsFromJSON(/** @type {PublicKeyCredentialCreationOptionsJSON} */ (o.options))
          : creationOptions(/** @type {import('./passkeys-pure.js').PasskeyOptionsJson} */ (o.options))
      );
      const cred = /** @type {PublicKeyCredential & { toJSON?: () => unknown }} */ (
        await navigator.credentials.create({ publicKey })
      );
      const json = typeof cred.toJSON === 'function' ? cred.toJSON()
        : credentialJson(/** @type {import('./passkeys-pure.js').PasskeyCredential} */ (/** @type {unknown} */ (cred)));
      await api('POST', '/api/v3/ui/passkeys/register', { ceremony: o.ceremony, credential: json });
      reload();
    } catch (e) {
      go.disabled = false;
      code.value = '';
      if (e.status) { state.textContent = ''; say(e); }
      else state.textContent = browserMessage(e) || tp('admin.cancelled');
    }
  };
  return h('div', { class: 'pp-form cx-ajout' },
    h('div', { class: 'field pp-field' }, h('label', { for: name.id, text: tp('admin.passkey_name') }), name),
    h('div', { class: 'field pp-field' }, h('label', { for: code.id, text: tp('admin.your_code_to_confirm') }), code),
    go, state);
}
