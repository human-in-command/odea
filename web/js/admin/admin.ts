
import { ago, all, api, byRepo, clear, errorBox, h, hasRepo, ident,
  ageS, machineLabel, repoHead, span, tag, when } from '../core/core.ts';
import { errorInfo, errorStatus } from '../core/core-pure.ts';
import { returnControl } from '../machines/machine-connect.ts';
import { mergeCandidates, mergeSummary, reasonCounter, refusalLabel,
  withdrawalCause, withdrawalSummary } from '../machines/machines-pure.ts';
import { UNREAD_LABELS, unreadAt, unreadParts } from '../machines/machines-view-pure.ts';
import { enrollmentReminder } from '../for-you/for-you-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { consoleMachine, mergeNames } from '../machines/machines-withdraw-pure.ts';

export type AdminToken = {
  issued_at: string;
  issued_via: string;
  rotated_at?: string|null;
  last_used_at?: string|null;
  uses_count: number;
};
export type AdminIdentity = {
  name: string;
  repo?: string|null;
  sessions_listening: number;
  sessions_open: number;
  last_seen_at: string|null;
};
export type AdminMachine = {
  id: number;
  name: string;
  kind?: string;
  merged_into?: string;
  retired_at?: string;
  is_operator?: boolean;
  mine?: boolean;
  active_token?: AdminToken|null;
  identities: AdminIdentity[];
};
export type AdminEnrollment = {
  user_code: string;
  machine: string;
  kind?: string;
  account?: string|null;
  requested_ip?: string|null;
  requested_at: string;
  expires_in_s: number;
  polls_count: number;
  replace?: boolean;
  machine_active?: string|null;
};
export type Announcement = {text: string, jusqua: number};

export async function readEnrollments(opts?: import('../core/core-pure.ts').ReadOptions) {
  const [pending, recent] = await Promise.all([all('/api/v3/admin/enrollments', opts),
    api('GET', '/api/v3/admin/enrollments?state=all&limit=15', undefined, opts)]);
  return { pending, recent };
}

export function enrollCard(e: AdminEnrollment, reload: () => void): HTMLElement {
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
  const buttons: HTMLButtonElement[] = [];

  function lockButtons(v: boolean) { buttons.forEach((b) => { b.disabled = v; }); }

  async function approve(replace: boolean) {
    lockButtons(true);
    clear(msg);
    try {
      // Dynamic path cast; `replace` read from approve despite missing from contract.
      const r = await ((
        api('POST', `/api/v3/admin/enrollments/${encodeURIComponent(e.user_code)}/approve`,
          { machine: name.value.trim(), replace: !!replace })) as Promise<Reply<'POST /api/v3/admin/enrollments/{user_code}/approve'> & {replace?: boolean}>);
      replaceBox.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line',
        text: tp('admin.approved_msg', { machine: r.machine, note: r.replace ? tp('admin.approved_replace_note') : '' }) }));
      setTimeout(reload, 2500);
    } catch (err) {
      lockButtons(false);
      const { status, body } = errorInfo(err);
      if (status === 401) return;
      if (body?.error === 'machine_active') {
        clear(replaceBox).append(
          h('div', { class: 'error-line', text: typeof body.why === 'string' ? body.why : undefined }),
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
      await ((
        api('POST', `/api/v3/admin/enrollments/${encodeURIComponent(e.user_code)}/deny`,
          { reason: reason.value.trim() })) as Promise<Reply<'POST /api/v3/admin/enrollments/{user_code}/deny'>>);
      denyBox.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line', text: tp('admin.denied') }));
      setTimeout(reload, 1500);
    } catch (err) {
      lockButtons(false);
      if (errorStatus(err) !== 401) msg.appendChild(errorBox(err));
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

  return h('section', { class: 'mcard-card waits mcard-enroll', 'aria-label': e.machine },
    h('div', { class: 'mcard-enroll-top' },
      h('div', { class: 'mcard-enroll-what' },
        h('div', { class: 'mcard-head' }, h('h2', { text: e.machine }),
          h('span', { class: 'ml-muted', text: tp('machines.card_enroll_asks') }),
          e.kind !== 'machine' ? tag(e.kind) : null,
          e.replace ? tag(tp('admin.replacement'), 'warn') : null),
        h('p', { class: 'mcard-enroll-check', text: tp('machines.card_enroll_check') })),
      h('span', { class: 'mono mcard-enroll-code', text: e.user_code }),
      h('div', { class: 'actions' }, approveBtn, denyBtn)),
    remplaceNote, replaceBox, denyBox, msg,
    h('details', { class: 'mcard-more', dataset: { key: `enroll-more|${e.user_code}` } },
      h('summary', { text: tp('machines.details') }),
      h('dl', { class: 'kv enroll-kv' },
        h('dt', { text: tp('admin.dt_account') }), h('dd', { class: 'mono', text: e.account || tp('admin.old_client') }),
        h('dt', { text: tp('admin.dt_address') }), h('dd', { class: 'mono', text: e.requested_ip || '—' }),
        h('dt', { text: tp('admin.dt_requested') }), h('dd', { text: `${when(e.requested_at)} (${ago(e.requested_at)})` }),
        h('dt', { text: tp('admin.dt_expires') }), h('dd', { text: tp('machines.due_in', { duree: span(e.expires_in_s) }) }),
        h('dt', { text: tp('admin.dt_polls') }), h('dd', { text: String(e.polls_count) })),
      h('p', { class: 'faint hint', text: `${enrollmentReminder()} ${tp('admin.check_address')}` }),
      h('div', { class: 'field' }, h('label', { for: `m-${e.user_code}`, text: tp('admin.machine_name') }), name)));
}

let announcement: Announcement|null = null;

export function freshAnnouncement() {
  if (!announcement) return null;
  if (Date.now() > announcement.jusqua) { announcement = null; return null; }
  return announcement.text;
}

export type MachineRecord = import('../../../tests/front/types/api.generated.js').MachinesMachineRecordJSON;
// Cast Reply explicitly for parameterized/query paths and contract gaps.
import type { Reply } from '../../../tests/front/types/api.generated.js';

export async function readAdminMachines(opts?: import('../core/core-pure.ts').ReadOptions): Promise<{actives: MachineRecord[], withRetired: MachineRecord[], unread: string[]}> {
  const [actives, withRetired] = await Promise.all([pageMachines(false, opts), pageMachines(true, opts)]);
  // AdminMachine is the subset of served fields read here.
  return { actives: (((actives.items as unknown)) as MachineRecord[]),
    withRetired: (((withRetired.items as unknown)) as MachineRecord[]),
    unread: unreadParts(actives.unread, withRetired.unread) };
}

async function pageMachines(retired: boolean, opts?: import('../core/core-pure.ts').ReadOptions) {
  const items: AdminMachine[] = [];
  let unread: string[] = [];
  let cursor: string | null = null;
  for (let i = 0; i < 10; i++) {
    // Keep template as a single literal so api() recognizes the base route.
    const after = cursor ? `&after=${encodeURIComponent(cursor)}` : '';
    const page = await ((
      api('GET', `/api/v3/admin/machines?kind=machine&retired=${retired ? 'true' : 'false'}&limit=200${after}`, undefined, opts)) as Promise<Reply<'GET /api/v3/admin/machines'>>);
    // consoleMachine normalizes null identities to [].
    items.push(...((((page.items || []).map(consoleMachine)) as AdminMachine[])));
    unread = unreadParts(unread, page.unread);
    if (!page.has_more || !page.next_cursor) break;
    cursor = page.next_cursor;
  }
  return { items, unread };
}

function unreadText(place: keyof typeof UNREAD_LABELS) {
  return tp('machines.unread_in', { part: tp(UNREAD_LABELS[place]) });
}

function tokenOrigin(v: string): string {
  return v === 'enrollment' || v === 'bootstrap' ? tp(`admin.via_${v}`) : String(v);
}

function mergeControl(m: AdminMachine, activeMachines: AdminMachine[], reload: () => void) {
  const candidates: AdminMachine[] = mergeCandidates(m, activeMachines);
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
      const r = await ((
        api('POST', `/api/v3/admin/machines/${m.id}/merge`,
          { into_id: target.id, reason: reason.value.trim() })) as Promise<Reply<'POST /api/v3/admin/machines/{id}/merge'>>);
      const names = mergeNames(r, m.name, target.name);
      announcement = {
        text: mergeSummary(names.source, names.target, r),
        jusqua: Date.now() + 12000,
      };
      await reload();
    } catch (err) {
      confirmBtn.disabled = false;
      if (errorStatus(err) !== 401) msg.appendChild(errorBox(err));
    }
  }
  return { button: openBtn, form };
}

export function removedBlock(items: MachineRecord[], activeMachines: MachineRecord[], reload: () => void, connectView: Parameters<typeof returnControl>[1], unread: string[] = []) {
  const rows = (((items as unknown)) as AdminMachine[]);
  const active = (((activeMachines as unknown)) as AdminMachine[]);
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

function refusalBox(err: unknown): HTMLElement {
  const body = errorInfo(err).body || {};
  const errCode = typeof body.error === 'string' ? body.error : undefined;
  const rawWhy = typeof body.why === 'string' ? body.why : undefined;
  const rawTodo = typeof body.what_to_do === 'string' ? body.what_to_do : undefined;
  const lib = refusalLabel(errCode);
  const why = rawWhy && rawWhy !== lib ? rawWhy : null;
  return h('div', { class: 'error-line', role: 'alert' },
    lib,
    why ? h('div', { class: 'faint', text: why }) : null,
    rawTodo ? h('div', { class: 'faint', text: rawTodo }) : null);
}

function identityBlock(m: AdminMachine): HTMLElement|null {
  if (!m.identities.length) return null;
  const groups = byRepo(m.identities);
  const isActive = (i: AdminIdentity) => i.sessions_listening > 0 || ((ageS(i.last_seen_at) ?? 1e9) < 3600);
  const vivid = groups.filter((g) => g.agents.some(isActive));
  const quiet = groups.filter((g) => !g.agents.some(isActive));
  const blockRepo = (g: {repo: string|null, agents: AdminIdentity[]}) => h('div', { class: 'repo-group' },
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

export function machineAdmin(served: MachineRecord, activeMachines: MachineRecord[]|undefined, reload: () => void, unread: string[] = []): HTMLElement {
  const m = (((served as unknown)) as AdminMachine);
  const active = ((((activeMachines ?? []) as unknown)) as AdminMachine[]);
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
      const r = await ((api('POST', `/api/v3/admin/machines/${m.id}/revoke`,
        { reason: reason.value.trim() })) as Promise<Reply<'POST /api/v3/admin/machines/{id}/revoke'>>);
      box.hidden = true;
      msg.appendChild(h('div', { class: 'ok-line',
        text: tp('admin.revoked_msg', { quand: when(r.revoked_at), fin: tn('machines.retire_sessions', r.sessions_ended) }) }));
      setTimeout(reload, 2500);
    } catch (err) {
      confirmBtn.disabled = false;
      if (errorStatus(err) !== 401) msg.appendChild(errorBox(err));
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
      const r = await ((api('POST', `/api/v3/admin/machines/${m.id}/withdraw`,
        { reason: v.texte })) as Promise<Reply<'POST /api/v3/admin/machines/{id}/withdraw'>>);
      announcement = { text: withdrawalSummary(r.machine || m.name, r.sessions_ended), jusqua: Date.now() + 12000 };
      await reload();
    } catch (err) {
      updateCounter();
      if (errorInfo(err).status !== 401) withdrawalMsg.appendChild(refusalBox(err));
    }
  }

  const manageable = !m.is_operator && m.mine !== false;
  const mc = m.is_operator ? { button: null, form: null } : mergeControl(m, active, reload);
  const groups = byRepo(m.identities);
  const nSess = m.identities.reduce((n: number, i) => n + (i.sessions_listening || 0), 0);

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
