/*
 * Odea v2 — interface, people-ui.js:
 * shared form/confirmation helpers, invitation code card, platform admin block, and the
 * guest arrival screen (#invitation=<code>) split out of people.js.
 *
 * Native ES module, no build tool; imported lazily through people.js and people-members.js.
 */

import { $, api, call, clear, errorBox, h, tag, when } from '../core/core.js';
import { codeMatches } from '../admin/logins-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiPeopleOrgAdmin} OtherOrg */
/** @typedef {import('./people.js').PeopleCtx} PeopleCtx */
/** @typedef {{org: string, code: string, link: string, role: string, label: string | null, email: string | null, expires_at: string, autoCopied: boolean}} ShownCode */

const roleLabel = (/** @type {string} */ r) => t('people.role_' + r) || r;
/** @type {Record<string, string>} */
export const ROLE = new Proxy({}, { get: (_, k) => roleLabel(String(k)) });
/** @type {Record<string, string>} */
export const STATE = new Proxy({}, { get: (_, k) => t('people.state_' + String(k)) || String(k) });
export const isSyntheticEmail = (/** @type {string | null | undefined} */ e) => typeof e === 'string' && e.endsWith('@odea.local');

/** A status message (success or error) under an action. */
export function state() {
  return h('div', { class: 'pp-msg', role: 'status' });
}

/**
 * The address field of a guest (the server judges the form).
 * @param {string | null} id
 * @param {string} [label]
 */
export function emailField(id, label) {
  return h('input', {
    ...(id ? { id } : { 'aria-label': label }),
    type: 'email',
    maxlength: '254',
    autocomplete: 'off',
    autocapitalize: 'none',
    spellcheck: 'false',
    placeholder: tp('people.email_ph'),
    class: 'pp-champ-email',
  });
}

/**
 * @param {HTMLElement} msg
 * @param {any} e an error, or the text of a success; `any` because a thrown value has no type, and
 *   an API error is told apart by its `body`
 */
export function say(msg, e) {
  clear(msg).appendChild(e instanceof Error || (e && e.body) ? errorBox(e) : h('div', { class: 'ok-line', text: e }));
}

/** An inline confirmation: returns { button, strip, msg, open }.
 * @param {string} label
 * @param {string} text
 * @param {() => unknown} action
 * @param {() => unknown} reload
 */
export function confirm(label, text, action, reload) {
  const msg = state();
  const strip = h('div', { class: 'confirm', hidden: true },
    h('div', { class: 'faint', text }),
    h('div', { class: 'actions' },
      h('button', {
        class: 'btn small danger',
        type: 'button',
        text: tp('people.confirm'),
        onclick: async (/** @type {{target: HTMLButtonElement}} */ ev) => {
          ev.target.disabled = true;
          try { await action(); strip.hidden = true; reload(); }
          catch (e) {
            ev.target.disabled = false;
            if (e.status !== 401) say(msg, e);
          }
        },
      }),
      h('button', {
        class: 'btn small',
        type: 'button',
        text: tp('people.cancel'),
        onclick: () => { strip.hidden = true; clear(msg); },
      })));
  const open = () => { strip.hidden = false; };
  const button = h('button', { class: 'btn small danger', type: 'button', text: label, onclick: open });
  return { button, strip, msg, open };
}

/**
 * @param {string} text
 * @param {HTMLElement | null} status
 */
export async function copy(text, status) {
  // Both callers build the status line next to their copy button.
  const line = /** @type {HTMLElement} */ (status);
  try { await navigator.clipboard.writeText(text); line.textContent = tp('people.copied'); }
  catch (e) { line.textContent = tp('people.copy_manually'); }
}

/**
 * @param {ShownCode} c
 * @param {() => void} onDismiss
 */
export function codeCard(c, onDismiss) {
  const status = h('span', { class: 'faint', role: 'status', text: c.autoCopied ? tp('people.link_copied_auto') : '' });
  return h('div', { class: 'card pp-code', role: 'region', 'aria-label': tp('people.code_aria') },
    h('div', { class: 'pp-title' }, tp('people.invitation_in', { org: c.org }),
      h('span', {
        class: 'faint',
        text: ` · ${ROLE[c.role] || c.role}${c.email ? ' · ' + c.email : ''}${c.label ? tp('people.code_for', { label: c.label }) : ''}`,
      })),
    h('div', { class: 'code-big pp-code-val', text: c.code }),
    h('p', { class: 'faint hint', text: tp('people.code_once', { quand: when(c.expires_at) }) }),
    h('div', { class: 'actions' },
      h('button', { class: 'btn small', type: 'button', text: tp('people.copy_link'), onclick: () => copy(c.link, status) }),
      h('button', { class: 'btn small', type: 'button', text: tp('people.copy_code'), onclick: () => copy(c.code, status) }),
      status),
    h('div', { class: 'actions' },
      h('button', {
        class: 'btn small primary',
        type: 'button',
        text: tp('people.code_noted'),
        onclick: onDismiss,
      })));
}

// -- the platform (its admin only) -------------------------------------------------------

/**
 * @param {OtherOrg[]} others
 * @param {PeopleCtx} ctx
 */
export function platformView(others, ctx) {
  const msg = state();
  const name = h('input', {
    type: 'text',
    maxlength: '100',
    autocomplete: 'off',
    placeholder: tp('people.org_name'),
    'aria-label': tp('people.org_name_aria'),
  });
  const go = async () => {
    if (!name.value.trim()) { name.focus(); return; }
    try {
      await api('POST', '/api/v3/ui/organizations', { name: name.value.trim() });
      name.value = name.defaultValue;
      ctx.loadPeople();
    } catch (e) { if (e.status !== 401) say(msg, e); }
  };
  name.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => { if (ev.key === 'Enter') { ev.preventDefault(); go(); } });
  const lines = others.map((o) => {
    const m = state();
    const email = emailField(null, tp('people.owner_email_aria', { org: o.name }));
    const button = h('button', {
      class: 'btn small',
      type: 'button',
      text: tp('people.invite_owner'),
      onclick: () => {
        if (!email.value.trim()) { say(m, new Error(tp('people.need_owner_email'))); email.focus(); return; }
        ctx.invite(o, { role: 'owner', team_id: null, label: null, email: email.value.trim() }, button, m,
          () => { email.value = email.defaultValue; });
      },
    });
    return h('div', { class: 'pp-line pp-platform-line' },
      h('div', { class: 'pp-who' }, h('b', { text: o.name }),
        h('span', { class: 'faint', text: `${tn('people.members', o.member_count)} · ${tn('people.teams', o.team_count)}` }),
        o.state !== 'active' ? tag(tp('people.suspended'), 'warn') : null),
      h('div', { class: 'pp-platform-actions' },
        h('div', { class: 'field pp-field' }, email), button),
      h('div', { class: 'pp-full' }, m));
  });
  return h('div', { class: 'pp-platform' },
    h('div', { class: 'section-title' }, h('span', { text: tp('people.platform') })),
    h('div', { class: 'card' },
      h('div', { class: 'pp-title', text: tp('people.other_orgs') }),
      h('p', { class: 'faint hint', text: tp('people.other_orgs_hint') }),
      lines.length ? lines : h('div', { class: 'faint', text: tp('people.other_none') }),
      h('div', { class: 'pp-form' },
        h('div', { class: 'field pp-field' }, name),
        h('button', { class: 'btn small', type: 'button', text: tp('people.org_create'), onclick: go }), msg)));
}

// -- the arrival of a guest --------------------------------------------------------------

/** The code of a `#invitation=<code>` link, removed from the address right away. */
export function linkCode() {
  const m = /^#invitation(?:=([^&]*))?$/.exec(location.hash || '');
  if (!m) return null;
  history.replaceState(null, '', location.pathname + location.search);
  return decodeURIComponent(m[1] || '');
}

/**
 * A labelled field of the arrival screen.
 * @param {string} id
 * @param {string} label
 * @param {Record<string, string>} attrs
 */
function arrivalField(id, label, attrs) {
  const input = h('input', { id, ...attrs });
  return { input, el: h('div', { class: 'field' }, h('label', { for: id, text: label }), input) };
}

/**
 * The fields of the arrival screen: the code, the address it names, and the new account.
 * @param {string | null | undefined} code
 */
function arrivalFields(code) {
  const c = arrivalField('inv-code', tp('arrive.code_label'), {
    type: 'text',
    autocomplete: 'off',
    autocapitalize: 'characters',
    spellcheck: 'false',
    maxlength: '40',
    placeholder: 'XXXX-XXXX-XXXX-XXXX',
    class: 'mono',
  });
  c.input.value = code || '';
  const address = h('div', { class: 'field pp-address', hidden: true },
    h('span', { class: 'faint', text: tp('arrive.login_label') }),
    h('b', { class: 'mono' }),
    h('input', { type: 'email', name: 'username', autocomplete: 'username', hidden: true, tabindex: '-1' }));
  const name = arrivalField('inv-nom', tp('arrive.name'), { type: 'text', autocomplete: 'name', maxlength: '100' });
  const p1 = arrivalField('inv-p1', tp('arrive.p1'), {
    type: 'password',
    autocomplete: 'new-password',
    autocapitalize: 'none',
    spellcheck: 'false',
  });
  const p2 = arrivalField('inv-p2', tp('arrive.p2'), {
    type: 'password',
    autocomplete: 'new-password',
    autocapitalize: 'none',
    spellcheck: 'false',
  });
  const created = h('div', { class: 'pp-creation' }, address, name.el, p1.el, p2.el);
  return { c, address, name, p1, p2, created };
}

/**
 * Reads the organization and the address behind a complete code, once per code.
 * @param {ReturnType<typeof arrivalFields>} fields
 * @param {HTMLElement} title
 * @param {HTMLElement} msg
 * @param {(text: string) => void} error
 */
function previewReader({ c, address, name }, title, msg, error) {
  /** @type {string | null} */
  let preview = null;
  return async function readPreview() {
    const raw = c.input.value.replace(/[\s-]/g, '');
    if (raw.length !== 16 || raw === preview) return;
    preview = raw;
    try {
      const a = await /** @type {Promise<Reply<'POST /api/v3/ui/invitations/preview'>>} */ (call('POST', '/api/v3/ui/invitations/preview', { code: c.input.value }));
      if (preview !== raw) return;
      title.textContent = tp('people.invitation_in', { org: a.organization });
      if (a.email) {
        address.hidden = false;
        // `arrivalFields` puts both in the block.
        /** @type {HTMLElement} */ (address.querySelector('b')).textContent = a.email;
        /** @type {HTMLInputElement} */ (address.querySelector('input')).value = a.email;
      }
      if (a.display_name && !name.input.value.trim()) name.input.value = a.display_name;
      msg.classList.remove('err');
      msg.textContent = '';
    } catch (e) {
      if (preview !== raw) return;
      const b = e.body || {};
      error(b.why ? `${b.why} ${b.what_to_do || ''}`.trim() : e.message);
    }
  };
}

/**
 * The arrival screen. `connected`: the user of the open session, if any (they can join
 * with their account). `done(created)`: what comes next.
 * @param {string | null | undefined} code
 * @param {{login?: string} | null | undefined} connected
 * @param {(created: Reply<'POST /api/v3/ui/invitations/accept'>) => void} done
 * @param {() => void} cancel
 */
export function openInvitation(code, connected, done, cancel) {
  const screen = $('#invitation') || document.body.appendChild(h('div', { class: 'lock', id: 'invitation' }));
  screen.hidden = false;
  const msg = h('p', { class: 'lock-msg', role: 'status', 'aria-live': 'polite' });
  const fields = arrivalFields(code);
  const { c, name, p1, p2, created } = fields;
  let withAccount = !!connected;
  const title = h('p', { class: 'lock-title', text: tp('arrive.title') });

  const readPreview = previewReader(fields, title, msg, (text) => error(text));
  c.input.addEventListener('input', readPreview);

  const error = (/** @type {string} */ text) => { msg.textContent = text; msg.classList.add('err'); };
  async function doSend(/** @type {Event} */ ev) {
    ev.preventDefault();
    msg.classList.remove('err');
    /** @type {{code: string, as_current_user?: boolean, display_name?: string | null, personal_code?: string}} */
    let body;
    if (withAccount) body = { code: c.input.value, as_current_user: true };
    else {
      if (!codeMatches(p1.input.value)) { error(tp('arrive.p_length')); p1.input.focus(); return; }
      if (p1.input.value !== p2.input.value) { error(tp('arrive.p_differ')); p2.input.focus(); return; }
      body = { code: c.input.value, display_name: name.input.value.trim() || null, personal_code: p1.input.value };
    }
    send.disabled = true;
    msg.textContent = tp('arrive.checking');
    try {
      const r = await /** @type {Promise<Reply<'POST /api/v3/ui/invitations/accept'>>} */ (
        call('POST', '/api/v3/ui/invitations/accept', body));
      p1.input.value = '';
      p2.input.value = '';
      if (r.new_user) {
        const loginHint = r.user.email && !isSyntheticEmail(r.user.email) ? r.user.email : r.user.login;
        try { localStorage.setItem('odea.login', loginHint); } catch (e) { /* storage refused */ }
      }
      screen.hidden = true;
      clear(screen);
      done(r);
    } catch (e) {
      send.disabled = false;
      const b = e.body || {};
      error(b.why ? `${b.why} ${b.what_to_do || ''}`.trim() : e.message);
    }
  }

  const send = h('button', { class: 'btn primary', type: 'submit' });
  const toggle = h('button', { class: 'link pp-toggle', type: 'button' });
  function adjust() {
    created.hidden = withAccount;
    send.textContent = withAccount ? tp('arrive.join_as', { login: connected ? connected.login : '' }) : tp('arrive.create');
    toggle.hidden = !connected;
    toggle.textContent = withAccount ? tp('arrive.other') : tp('arrive.use_mine', { login: connected ? connected.login : '' });
  }
  toggle.addEventListener('click', () => { withAccount = !withAccount; adjust(); msg.textContent = ''; });
  adjust();

  clear(screen).appendChild(h('form', { class: 'lock-box pp-arrival', onsubmit: doSend, autocomplete: 'on' },
    h('div', { class: 'wordmark' },
      h('img', { class: 'mark', src: '/static/icons/constellation.svg', alt: '', width: 28, height: 28 }),
      h('span', { class: 'mot', text: 'Odea' })),
    title,
    c.el, created, msg,
    h('div', { class: 'actions pp-actions' }, send,
      h('button', {
        class: 'btn',
        type: 'button',
        text: tp('people.cancel'),
        onclick: () => { screen.hidden = true; clear(screen); cancel(); },
      })),
    toggle));
  (code ? (withAccount ? send : name.input) : c.input).focus();
  if (code) readPreview();
}
