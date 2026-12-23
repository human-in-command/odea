/*
 * Odea v2 — the user's interface, admin.js:
 * Machine administration & enrollment cards (`readEnrollments`, `enrollCard`,
 * `freshAnnouncement`, `readAdminMachines`, `removedBlock`, `machineAdmin`), plus re-export
 * of the connection log & passkey manager (`admin-logins.js`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { ago, all, api, byRepo, clear, errorBox, h, hasRepo, ident,
  ageS, machineLabel, repoHead, span, tag, when } from '../core/core.js';
import { returnControl } from '../machines/machine-connect.js';
import { mergeCandidates, mergeSummary, reasonCounter, refusalLabel,
  withdrawalCause, withdrawalSummary } from '../machines/machines-pure.js';
import { UNREAD_LABELS, unreadAt, unreadParts } from '../machines/machines-view-pure.js';
import { enrollmentReminder } from '../for-you/for-you-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';

export { loadLogins } from './admin-logins.js';

/**
 * The machine administration as the console reads it: the rows of `GET /api/v3/admin/machines`
 * and of the enrollment codes (`GET /api/v3/admin/enrollments`), the fields the cards show.
 * @typedef {object} AdminToken
 * @property {string} issued_at
 * @property {string} issued_via
 * @property {string|null} [rotated_at]
 * @property {string|null} [last_used_at]
 * @property {number} uses_count
 *
 * @typedef {object} AdminIdentity
 * @property {string} name
 * @property {string|null} [repo]
 * @property {number} sessions_listening
 * @property {number} sessions_open
 * @property {string|null} last_seen_at
 *
 * @typedef {object} AdminMachine
 * @property {number} id
 * @property {string} name
 * @property {string} [kind]
 * @property {string} [merged_into]
 * @property {string} [retired_at]
 * @property {boolean} [is_operator]
 * @property {boolean} [mine]
 * @property {AdminToken|null} [active_token]
 * @property {AdminIdentity[]} identities
 *
 * @typedef {object} AdminEnrollment
 * @property {string} user_code
 * @property {string} machine
 * @property {string} [kind]
 * @property {string|null} [account]
 * @property {string|null} [requested_ip]
 * @property {string} requested_at
 * @property {number} expires_in_s
 * @property {number} polls_count
 * @property {boolean} [replace]
 * @property {string|null} [machine_active]
 *
 * @typedef {{text: string, jusqua: number}} Announcement
 */

// -- enrollments --------------------------------------------------------------------------

/**
 * The codes waiting for a decision and the last ones decided. `opts`: the options of
 * `api` (`{delayMs}`, the timeout of a poll).
 * @param {import('../core/core-pure.js').ReadOptions} [opts]
 */
export async function readEnrollments(opts) {
  const [pending, recent] = await Promise.all([all('/api/v3/admin/enrollments', opts),
    api('GET', '/api/v3/admin/enrollments?state=all&limit=15', undefined, opts)]);
  return { pending, recent };
}

/**
 * The card of one pending enrollment code: its machine name (editable), "Approve", "Deny"
 * with a required reason, and "Replace the token" when the machine is already active.
 */
/** @param {AdminEnrollment} e @param {() => void} reload @returns {HTMLElement} */
export function enrollCard(e, reload) {
  const msg = h('div', { role: 'status' });
  const name = h('input', { id: `m-${e.user_code}`, type: 'text', value: e.machine, autocomplete: 'off',
    autocapitalize: 'none', spellcheck: 'false', maxlength: '63' });
  const reason = h('input', { id: `r-${e.user_code}`, type: 'text', autocomplete: 'off', maxlength: '300',
    placeholder: tp('admin.why_required') });
  const denyBox = h('div', { class: 'confirm', hidden: true, dataset: { key: `enroll-deny|${e.user_code}`, keepHidden: '' } },
    h('div', { class: 'field' }, h('label', { for: `r-${e.user_code}`, text: tp('admin.deny_reason') }), reason),
    h('div', { class: 'actions' },
      h('button', { class: 'btn danger', type: 'button', text: tp('admin.confirm_deny'), onclick: deny }),
      h('button', { class: 'btn', type: 'button', text: tp('common.cancel'),
        onclick: () => { denyBox.hidden = true; clear(msg); } })));
  const replaceBox = h('div', { class: 'confirm', hidden: true });
  /** @type {HTMLButtonElement[]} */
  const buttons = [];

  /** @param {boolean} v */
  function lockButtons(v) { buttons.forEach((b) => { b.disabled = v; }); }

  /** @param {boolean} replace */
  async function approve(replace) {
    lockButtons(true);
    clear(msg);
    try {
      // The path holds the enrollment code, so api() has no route key for it: the answer type is named here.
      // `replace` is read from the answer as the console always did; the contract has no such field
      // (a discrepancy noted in thread #6448, not corrected here).
      const r = await /** @type {Promise<Reply<'POST /api/v3/admin/enrollments/{user_code}/approve'> & {replace?: boolean}>} */ (
        api('POST', `/api/v3/admin/enrollments/${encodeURIComponent(e.user_code)}/approve`,
          { machine: name.value.trim(), replace: !!replace }));
      replaceBox.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line',
        text: tp('admin.approved_msg', { machine: r.machine, note: r.replace ? tp('admin.approved_replace_note') : '' }) }));
      setTimeout(reload, 2500);
    } catch (err) {
      lockButtons(false);
      if (err.status === 401) return;
      if (err.body.error === 'machine_active') {
        clear(replaceBox).append(
          h('div', { class: 'error-line', text: err.body.why }),
          h('div', { class: 'faint', text: tp('admin.replace_tip') }),
          h('div', { class: 'actions' },
            h('button', { class: 'btn primary', type: 'button', text: tp('admin.replace_token'), onclick: () => approve(true) }),
            h('button', { class: 'btn', type: 'button', text: tp('common.cancel'), onclick: () => { replaceBox.hidden = true; } })));
        replaceBox.hidden = false;
      } else {
        msg.appendChild(errorBox(err));
      }
    }
  }

  async function deny() {
    if (!reason.value.trim()) { reason.focus(); return; }
    lockButtons(true);
    clear(msg);
    try {
      // The path holds the enrollment code, so api() has no route key for it: the answer type is named here.
      await /** @type {Promise<Reply<'POST /api/v3/admin/enrollments/{user_code}/deny'>>} */ (
        api('POST', `/api/v3/admin/enrollments/${encodeURIComponent(e.user_code)}/deny`,
          { reason: reason.value.trim() }));
      denyBox.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line', text: tp('admin.denied') }));
      setTimeout(reload, 1500);
    } catch (err) {
      lockButtons(false);
      if (err.status !== 401) msg.appendChild(errorBox(err));
    }
  }

  const remplace = () => !!e.machine_active && name.value.trim() === e.machine;
  const approveBtn = h('button', { class: 'btn primary', type: 'button', text: tp('admin.approve'),
    onclick: () => approve(remplace()) });
  const remplaceNote = h('div', { class: 'error-line', hidden: true,
    text: tp('admin.has_active_token', { machine: e.machine, depuis: e.machine_active ? tp('admin.since', { quand: when(e.machine_active) }) : '' }) });
  const updateApprove = () => {
    approveBtn.textContent = remplace() ? tp('admin.replace_machine', { machine: e.machine }) : tp('admin.approve');
    approveBtn.classList.toggle('danger', remplace());
    remplaceNote.hidden = !remplace();
  };
  name.addEventListener('input', updateApprove);
  updateApprove();
  const denyBtn = h('button', { class: 'btn danger', type: 'button', text: tp('admin.deny'),
    onclick: () => { denyBox.hidden = false; replaceBox.hidden = true; reason.focus(); } });
  buttons.push(approveBtn, denyBtn);

  return h('div', { class: 'card enr-card' },
    h('div', { class: 'row' }, h('span', { class: 'code-big', text: e.user_code }),
      e.kind !== 'machine' ? tag(e.kind) : null,
      e.replace ? tag(tp('admin.replacement'), 'warn') : null),
    h('dl', { class: 'kv enroll-kv' },
      h('dt', { text: tp('admin.dt_machine') }), h('dd', { class: 'mono', text: e.machine }),
      h('dt', { text: tp('admin.dt_account') }), h('dd', { class: 'mono', text: e.account || tp('admin.old_client') }),
      h('dt', { text: tp('admin.dt_address') }), h('dd', { class: 'mono', text: e.requested_ip || '—' }),
      h('dt', { text: tp('admin.dt_requested') }), h('dd', { text: `${when(e.requested_at)} (${ago(e.requested_at)})` }),
      h('dt', { text: tp('admin.dt_expires') }), h('dd', { text: tp('machines.due_in', { duree: span(e.expires_in_s) }) }),
      h('dt', { text: tp('admin.dt_polls') }), h('dd', { text: String(e.polls_count) })),
    h('p', { class: 'faint hint', text: `${enrollmentReminder()} ${tp('admin.check_address')}` }),
    h('div', { class: 'field' }, h('label', { for: `m-${e.user_code}`, text: tp('admin.machine_name') }), name),
    remplaceNote,
    h('div', { class: 'actions' }, approveBtn, denyBtn),
    replaceBox, denyBox, msg);
}

// -- administering each machine -----------------------------------------------------------

/** @type {Announcement|null} */
let announcement = null;

/** The success line of the last removal or merge, for 12 s; null before and after. */
export function freshAnnouncement() {
  if (!announcement) return null;
  if (Date.now() > announcement.jusqua) { announcement = null; return null; }
  return announcement.text;
}

/** @typedef {import('../../../tests/front/types/api.generated.js').MachinesMachineRecordJSON} MachineRecord */
// The casts of the calls below name the generated answer of their route (the Reply of the route's key) where
// the path holds an id or a built query, which api() has no route key for. Where the console reads a field the
// contract does not send (approve's replace, merge's source and target), the cast adds that field and the
// call's comment says so: a discrepancy noted in thread #6448, not corrected here.
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

/**
 * @param {import('../core/core-pure.js').ReadOptions} [opts]
 * @returns {Promise<{actives: MachineRecord[], withRetired: MachineRecord[], unread: string[]}>}
 */
export async function readAdminMachines(opts) {
  const [actives, withRetired] = await Promise.all([pageMachines(false, opts), pageMachines(true, opts)]);
  // cast: `AdminMachine` is the part of the served row that this file reads
  return { actives: /** @type {MachineRecord[]} */ (/** @type {unknown} */ (actives.items)),
    withRetired: /** @type {MachineRecord[]} */ (/** @type {unknown} */ (withRetired.items)),
    unread: unreadParts(actives.unread, withRetired.unread) };
}

/** @param {boolean} retired @param {import('../core/core-pure.js').ReadOptions} [opts] */
async function pageMachines(retired, opts) {
  /** @type {AdminMachine[]} */
  const items = [];
  /** @type {string[]} */
  let unread = [];
  /** @type {string | null} */
  let cursor = null;
  for (let i = 0; i < 10; i++) {
    // The page after the cursor, if any: one template, so the read's path is a literal of its route.
    const after = cursor ? `&after=${encodeURIComponent(cursor)}` : '';
    // The query is built here, so api() has no route key for it: the answer type is named here.
    const page = await /** @type {Promise<Reply<'GET /api/v3/admin/machines'>>} */ (
      api('GET', `/api/v3/admin/machines?kind=machine&retired=${retired ? 'true' : 'false'}&limit=200${after}`, undefined, opts));
    // The rows are read as the console's machine view (AdminMachine), as they always were: the contract's
    // nullable fields (identities, merged_into, retired_at) are a discrepancy noted in thread #6448.
    items.push(...(/** @type {AdminMachine[]} */ (page.items || [])));
    unread = unreadParts(unread, page.unread);
    if (!page.has_more || !page.next_cursor) break;
    cursor = page.next_cursor;
  }
  return { items, unread };
}

/** "Could not be read" in place of a part of the administration.
 * @param {keyof typeof UNREAD_LABELS} place */
function unreadText(place) {
  return tp('machines.unread_in', { part: tp(UNREAD_LABELS[place]) });
}

/** @param {string} v @returns {string} */
function tokenOrigin(v) {
  return v === 'enrollment' || v === 'bootstrap' ? tp(`admin.via_${v}`) : String(v);
}

/** @param {AdminMachine} m @param {AdminMachine[]} activeMachines @param {() => void} reload */
function mergeControl(m, activeMachines, reload) {
  /** @type {AdminMachine[]} */
  const candidates = mergeCandidates(m, activeMachines);
  if (!candidates.length) return { button: null, form: null };
  const msg = h('div', { role: 'status' });
  const selId = `mg-to-${m.id}`;
  const sel = h('select', { id: selId },
    candidates.map((t) => h('option', { value: t.id, text: t.name })));
  const reasonId = `mg-rs-${m.id}`;
  const reason = h('input', { id: reasonId, type: 'text', autocomplete: 'off', maxlength: '300',
    placeholder: tp('admin.merge_reason_placeholder') });
  const confirmBtn = h('button', { class: 'btn danger', type: 'button', text: tp('admin.merge_confirm'),
    onclick: submitMerge });
  const form = h('div', { class: 'confirm mmerge', hidden: true, id: `mgf-${m.id}`,
    dataset: { key: `merge|${m.id}`, keepHidden: '' } },
    h('p', { text: tp('admin.merge_hint') }),
    h('div', { class: 'field' },
      h('label', { for: selId, text: tp('admin.merge_into_label') }),
      sel),
    h('div', { class: 'field' },
      h('label', { for: reasonId, text: tp('admin.reason') }),
      reason),
    h('div', { class: 'actions' }, confirmBtn,
      h('button', { class: 'btn', type: 'button', text: tp('common.cancel'), onclick: () => {
        form.hidden = true;
        openBtn.setAttribute('aria-expanded', 'false');
        reason.value = '';
        clear(msg);
      } })),
    msg);
  const openBtn = h('button', { class: 'btn mmerge-btn', type: 'button', text: tp('admin.merge_dots'),
    'aria-expanded': 'false', 'aria-controls': form.id,
    onclick: () => {
      form.hidden = false;
      openBtn.setAttribute('aria-expanded', 'true');
      sel.focus();
    } });

  async function submitMerge() {
    const target = candidates.find((t) => String(t.id) === sel.value);
    if (!target) return;
    confirmBtn.disabled = true;
    clear(msg);
    try {
      // The path holds the machine id, so api() has no route key for it: the answer type is named here.
      // `source` and `target` are read from the answer as the console always did; the contract sends
      // `machine` and `merged_into` instead (a discrepancy noted in thread #6448, not corrected here).
      const r = await /** @type {Promise<Reply<'POST /api/v3/admin/machines/{id}/merge'> & {source?: string, target?: string}>} */ (
        api('POST', `/api/v3/admin/machines/${m.id}/merge`,
          { into_id: target.id, reason: reason.value.trim() }));
      announcement = {
        text: mergeSummary(r.source || m.name, r.target || target.name, r),
        jusqua: Date.now() + 12000,
      };
      await reload();
    } catch (err) {
      confirmBtn.disabled = false;
      if (err.status !== 401) msg.appendChild(errorBox(err));
    }
  }
  return { button: openBtn, form };
}

/**
 * @param {MachineRecord[]} items
 * @param {MachineRecord[]} activeMachines
 * @param {() => void} reload
 * @param {Parameters<typeof returnControl>[1]} connectView
 * @param {string[]} [unread]
 */
export function removedBlock(items, activeMachines, reload, connectView, unread = []) {
  // cast: see `machineAdmin`
  const rows = /** @type {AdminMachine[]} */ (/** @type {unknown} */ (items));
  const active = /** @type {AdminMachine[]} */ (/** @type {unknown} */ (activeMachines));
  if (!items.length) return null;
  const body = h('div', { class: 'mretirees-corps' });
  rows.forEach((m) => {
    const mc = mergeControl(m, active, reload);
    const back = returnControl(m, connectView);
    body.appendChild(h('div', { class: 'mwithdrawn' },
      machineLabel(m.name),
      m.kind && m.kind !== 'machine' ? tag(m.kind) : null,
      m.merged_into ? tag(tp('admin.merged_into', { target: m.merged_into }), 'faint') : null,
      h('span', { class: 'when', text: tp('admin.retired_on', { quand: when(m.retired_at) }) }),
      back.button,
      mc.button,
      mc.form,
      back.panel));
  });
  return h('details', { class: 'mwithdrawn-list', dataset: { key: 'removed-list' } },
    h('summary', { text: tp('admin.retired_n', { n: items.length }) }),
    unreadAt('merged', unread) ? h('div', { class: 'agent-meta', text: unreadText('merged') }) : null,
    body);
}

/** @param {{body?: {error?: string, why?: string, what_to_do?: string}}|null|undefined} err @returns {HTMLElement} */
function refusalBox(err) {
  const body = (err && err.body) || {};
  const lib = refusalLabel(body.error);
  const why = body.why && body.why !== lib ? body.why : null;
  return h('div', { class: 'error-line', role: 'alert' },
    lib,
    why ? h('div', { class: 'faint', text: why }) : null,
    body.what_to_do ? h('div', { class: 'faint', text: body.what_to_do }) : null);
}

/** @param {AdminMachine} m @returns {HTMLElement|null} */
function identityBlock(m) {
  if (!m.identities.length) return null;
  const groups = byRepo(m.identities);
  /** @param {AdminIdentity} i */
  const isActive = (i) => i.sessions_listening > 0 || ((ageS(i.last_seen_at) ?? 1e9) < 3600);
  const vivid = groups.filter((g) => g.agents.some(isActive));
  const quiet = groups.filter((g) => !g.agents.some(isActive));
  /** @param {{repo: string|null, agents: AdminIdentity[]}} g */
  const blockRepo = (g) => h('div', { class: 'repo-group' },
    repoHead(g.repo, tn('admin.n_tools', g.agents.length)),
    g.agents.map((i) => h('div', { class: 'agent-row' },
      ident({ ...i, machine: m.name, handle: `${i.name}@${m.name}` }, { omit: ['repo', 'machine'],
        meta: i.sessions_listening
          ? h('span', { class: 'fact ecoute', text: tn('admin.n_listening', i.sessions_listening) })
          : h('span', { class: 'fact', text: i.sessions_open ? tn('admin.n_not_receiving', i.sessions_open) : tp('machines.no_session_short') }) }),
      h('span', { class: 'agent-meta right', text: tp('admin.sign_of_life', { ago: ago(i.last_seen_at) }) }))));
  return h('details', { class: 'mquiet mc-identites', dataset: { key: `identities|${m.id}` } },
    h('summary', { text: `${tp('admin.identities')} — ${tn('admin.n_repos', groups.length)} · ${tn('admin.n_agents', m.identities.length)}` }),
    vivid.length ? h('div', { class: 'idents' }, vivid.map(blockRepo)) : null,
    quiet.length ? h('details', { class: 'mquiet', dataset: { key: `identities-idle|${m.id}` } },
      h('summary', { text: `${tn('admin.n_idle_repos', quiet.length)} — ${quiet.map((g) => hasRepo(g.repo) ? g.repo : tp('machines.no_depot')).join(', ')}` }),
      h('div', { class: 'idents' }, quiet.map(blockRepo))) : null);
}

/**
 * @param {MachineRecord} served
 * @param {MachineRecord[]|undefined} activeMachines
 * @param {() => void} reload
 * @param {string[]} [unread]
 * @returns {HTMLElement}
 */
export function machineAdmin(served, activeMachines, reload, unread = []) {
  // cast: `AdminMachine` is the part of the served row that this file reads
  const m = /** @type {AdminMachine} */ (/** @type {unknown} */ (served));
  const active = /** @type {AdminMachine[]} */ (/** @type {unknown} */ (activeMachines ?? []));
  const tok = m.active_token;
  const msg = h('div', { role: 'status' });
  const reason = h('input', { id: `rv-${m.id}`, type: 'text', autocomplete: 'off', maxlength: '300',
    placeholder: tp('admin.why_required') });
  const confirmBtn = h('button', { class: 'btn danger', type: 'button', text: tp('admin.revoke_machine', { machine: m.name }), onclick: revoke });
  const box = h('div', { class: 'confirm', hidden: true, dataset: { key: `revoke|${m.id}`, keepHidden: '' } },
    h('div', { class: 'faint', text: tp('admin.revoke_hint', { button: tp('reconnect.button') }) }),
    h('div', { class: 'field' }, h('label', { for: `rv-${m.id}`, text: tp('admin.reason') }), reason),
    h('div', { class: 'actions' }, confirmBtn,
      h('button', { class: 'btn', type: 'button', text: tp('common.cancel'), onclick: () => { box.hidden = true; clear(msg); } })));

  async function revoke() {
    if (!reason.value.trim()) { reason.focus(); return; }
    confirmBtn.disabled = true;
    clear(msg);
    try {
      const r = await /** @type {Promise<Reply<'POST /api/v3/admin/machines/{id}/revoke'>>} */ (api('POST', `/api/v3/admin/machines/${m.id}/revoke`,
        { reason: reason.value.trim() }));
      box.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line',
        text: tp('admin.revoked_msg', { quand: when(r.revoked_at), fin: tn('machines.retire_sessions', r.sessions_ended) }) }));
      setTimeout(reload, 2500);
    } catch (err) {
      confirmBtn.disabled = false;
      if (err.status !== 401) msg.appendChild(errorBox(err));
    }
  }

  const causeId = `rt-${m.id}`;
  const withdrawalMsg = h('div', { role: 'status' });
  const cause = h('input', { id: causeId, type: 'text', autocomplete: 'off', maxlength: '300',
    'aria-describedby': `rtc-${m.id}`, placeholder: tp('admin.why_required') });
  const counter = h('span', { class: 'mcounter', id: `rtc-${m.id}`, text: reasonCounter('') });
  const withdrawBtn = h('button', { class: 'btn danger', type: 'button', text: tp('admin.retire'), disabled: true, onclick: withdraw });
  const withdrawalForm = h('div', { class: 'confirm mwithdrawal', hidden: true,
    dataset: { key: `withdraw|${m.id}`, keepHidden: '' } },
    h('p', { text: tp('admin.retire_hint') }),
    h('div', { class: 'field' },
      h('label', { for: causeId, text: tp('admin.reason') }),
      cause,
      counter),
    h('div', { class: 'actions' }, withdrawBtn,
      h('button', { class: 'btn', type: 'button', text: tp('common.cancel'), onclick: () => {
        withdrawalForm.hidden = true;
        openWithdrawal.setAttribute('aria-expanded', 'false');
        cause.value = '';
        updateCounter();
        clear(withdrawalMsg);
      } })),
    withdrawalMsg);
  function updateCounter() {
    const v = withdrawalCause(cause.value);
    counter.textContent = reasonCounter(cause.value);
    counter.classList.toggle('full', v.longueur >= 300);
    withdrawBtn.disabled = !v.ok;
  }
  cause.addEventListener('input', updateCounter);
  const openWithdrawal = h('button', { class: 'btn danger mwithdrawal-btn', type: 'button', text: tp('admin.retire_dots'),
    'aria-expanded': 'false', 'aria-controls': `rtf-${m.id}`,
    onclick: () => {
      withdrawalForm.hidden = false;
      openWithdrawal.setAttribute('aria-expanded', 'true');
      cause.focus();
    } });
  withdrawalForm.id = `rtf-${m.id}`;

  async function withdraw() {
    const v = withdrawalCause(cause.value);
    if (!v.ok) { cause.focus(); return; }
    withdrawBtn.disabled = true;
    clear(withdrawalMsg);
    try {
      const r = await /** @type {Promise<Reply<'POST /api/v3/admin/machines/{id}/withdraw'>>} */ (api('POST', `/api/v3/admin/machines/${m.id}/withdraw`,
        { reason: v.texte }));
      announcement = { text: withdrawalSummary(r.machine || m.name, r.sessions_ended), jusqua: Date.now() + 12000 };
      await reload();
    } catch (err) {
      updateCounter();
      if (err.status !== 401) withdrawalMsg.appendChild(refusalBox(err));
    }
  }

  const manageable = !m.is_operator && m.mine !== false;
  const mc = m.is_operator ? { button: null, form: null } : mergeControl(m, active, reload);
  const groups = byRepo(m.identities);
  const nSess = m.identities.reduce((/** @type {number} */ n, i) => n + (i.sessions_listening || 0), 0);

  return h('div', { class: 'mc-admin' },
    h('div', { class: 'mc-admin-bar' },
      h('div', { class: 'mc-admin-state' },
        unreadAt('token', unread) ? tag(unreadText('token'), 'warn')
          : tag(tok ? tp('admin.token_active') : tp('admin.no_token'), tok ? 'op' : 'faint'),
        m.identities.length
          ? [h('span', null, h('b', { text: String(groups.length) }), tn('admin.n_repos_suffix', groups.length)),
            h('span', null, h('b', { text: String(m.identities.length) }), tn('admin.n_agents_suffix', m.identities.length)),
            h('span', { class: nSess ? 'on' : '' }, h('b', { text: String(nSess) }), tn('admin.listening_suffix', nSess))]
          : null,
        tok ? h('span', { class: 'faint', text: tp('admin.sign_of_life', { ago: ago(tok.last_used_at) }) }) : null),
      h('div', { class: 'mc-admin-actions' }, mc.button,
        manageable ? openWithdrawal : null)),
    mc.form,
    manageable ? withdrawalForm : null,
    tok ? h('details', { class: 'mtoken', dataset: { key: `token|${m.id}` } },
      h('summary', { text: tp('admin.token_and_revoke') }),
      h('div', { class: 'agent-meta' },
        tp('admin.token_detail', { quand: when(tok.issued_at), via: tokenOrigin(tok.issued_via),
          renouvele: tok.rotated_at ? tp('admin.rotated_on', { quand: when(tok.rotated_at) }) : '',
          ago: ago(tok.last_used_at), usages: tn('admin.n_uses', tok.uses_count) })),
      m.mine === false ? null : h('div', { class: 'actions' }, h('button', { class: 'btn small danger mrevoke-btn', type: 'button', text: tp('admin.revoke_dots'),
        onclick: () => { box.hidden = false; reason.focus(); } })),
      box)
      : unreadAt('token', unread) ? null : h('div', { class: 'agent-meta', text: tp('admin.no_active_token_hint') }),
    m.identities.length ? identityBlock(m)
      : h('div', { class: 'agent-meta', text: unreadAt('identities', unread) ? unreadText('identities') : tp('admin.no_identity') }),
    msg);
}
