import { $, api, clear, errorBox, h, tag } from '../core/core.ts';
import { errorStatus, missedTick } from '../core/core-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { codeCard, emailField, say, state } from '../people/people-ui.ts';
import type { ShownCode } from '../people/people-ui.ts';
import { admT, splitOrganizations } from './admin-console-pure.ts';
import type { AdmData, AdmOrg } from './admin-console-pure.ts';
import type { Reply, UiPeopleOrgAdmin } from '../../../tests/front/types/api.generated.js';

type Extra = {others: UiPeopleOrgAdmin[]}|{error: unknown};

let shownCode: ShownCode|null = null;

// The overview carries no membership: the people view tells which organizations are not ours.
export async function readOrganizationsTab(opts?: import('../core/core-pure.ts').ReadOptions): Promise<Extra> {
  try {
    const v = await (api('GET', unfilteredPath('/api/v3/ui/people'), undefined, opts) as Promise<Reply<'GET /api/v3/ui/people'>>);
    return { others: (v.organizations || []).filter((o) => !o.my_role) as UiPeopleOrgAdmin[] };
  } catch (e) {
    if (missedTick(e)) throw e;
    return { error: e };
  }
}

export function drawOrganizationsTab(panel: HTMLElement, data: AdmData, extra: unknown, reload: () => void) {
  if (!panel.firstChild) mount(panel, reload);
  const zone = (name: string) => $(`[data-adm-zone="${name}"]`, panel) as HTMLElement;
  const read = extra as Extra;
  const others = 'others' in read ? read.others : null;
  clear(zone('org-error'));
  if ('error' in read && errorStatus(read.error) !== 401) zone('org-error').appendChild(errorBox(read.error));
  const all = data.overview.organizations;
  const mine = splitOrganizations(all, others);
  clear(zone('orgs'));
  if (mine.length) zone('orgs').appendChild(h('div', { class: 'adm-list' }, mine.map(orgLine)));
  else if (!all.length) zone('orgs').appendChild(h('div', { class: 'empty', text: admT('adm.empty_orgs') }));
  if (!others) return;
  zone('others-card').hidden = false;
  drawOthers(zone('others'), others, zone('code'), reload);
}

function mount(panel: HTMLElement, reload: () => void) {
  const msg = state();
  const name = h('input', {
    type: 'text',
    maxlength: '100',
    autocomplete: 'off',
    placeholder: tp('people.org_name'),
    'aria-label': tp('people.org_name_aria'),
  });
  const create = async () => {
    if (!name.value.trim()) { name.focus(); return; }
    try {
      await api('POST', '/api/v3/ui/organizations', { name: name.value.trim() });
      name.value = name.defaultValue;
      reload();
    } catch (e) { if (errorStatus(e) !== 401) say(msg, e); }
  };
  name.addEventListener('keydown', (ev: KeyboardEvent) => { if (ev.key === 'Enter') { ev.preventDefault(); create(); } });
  const code = h('div', { 'data-adm-zone': 'code' });
  panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': admT('adm.tab_organizations') },
    h('div', { class: 'section-title' }, h('span', { text: admT('adm.tab_organizations') })),
    h('div', { 'data-adm-zone': 'org-error' }),
    code,
    h('div', { 'data-adm-zone': 'orgs' }),
    h('div', { class: 'card adm-other-orgs', 'data-adm-zone': 'others-card', hidden: true },
      h('div', { class: 'pp-title', text: tp('people.other_orgs') }),
      h('p', { class: 'faint hint', text: tp('people.other_orgs_hint') }),
      h('div', { 'data-adm-zone': 'others' }),
      h('div', { class: 'pp-form' },
        h('div', { class: 'field pp-field' }, name),
        h('button', { class: 'btn small', type: 'button', text: tp('people.org_create'), onclick: create }), msg))));
  showCode(code);
}

function showCode(zone: HTMLElement) {
  clear(zone);
  if (shownCode) zone.appendChild(codeCard(shownCode, () => { shownCode = null; clear(zone); }));
}

async function inviteOwner(o: UiPeopleOrgAdmin, email: HTMLInputElement, button: HTMLButtonElement, msg: HTMLElement, codeZone: HTMLElement, reload: () => void) {
  if (!email.value.trim()) { say(msg, new Error(tp('people.need_owner_email'))); email.focus(); return; }
  button.disabled = true;
  clear(msg);
  try {
    const r = await (api('POST', `/api/v3/ui/organizations/${o.id}/invitations`,
      { role: 'owner', team_id: null, label: null, email: email.value.trim() }) as Promise<Reply<'POST /api/v3/ui/organizations/{org_id}/invitations'>>);
    shownCode = { org: o.name, code: r.code, role: r.role, label: r.label, email: r.email,
      expires_at: r.expires_at, link: `${location.origin}/#invitation=${r.code}`, autoCopied: false };
    email.value = email.defaultValue;
    showCode(codeZone);
    codeZone.scrollIntoView({ block: 'start', behavior: 'smooth' });
    reload();
  } catch (e) {
    if (errorStatus(e) !== 401) say(msg, e);
  } finally {
    button.disabled = false;
  }
}

// Rows are rebuilt only when the data changes, so a poll never steals an address being typed.
function drawOthers(zone: HTMLElement, others: UiPeopleOrgAdmin[], codeZone: HTMLElement, reload: () => void) {
  const signature = JSON.stringify(others);
  if (zone.dataset.signature === signature) return;
  zone.dataset.signature = signature;
  const typed = new Map(Array.from(zone.querySelectorAll('input'), (i): [string|undefined, string] => [i.dataset.org, i.value]));
  clear(zone);
  if (!others.length) {
    zone.appendChild(h('div', { class: 'faint', text: tp('people.other_none') }));
    return;
  }
  for (const o of others) {
    const msg = state();
    const email = emailField(null, tp('people.owner_email_aria', { org: o.name }));
    email.dataset.org = String(o.id);
    email.value = typed.get(String(o.id)) || '';
    const button: HTMLButtonElement = h('button', {
      class: 'btn small',
      type: 'button',
      text: tp('people.invite_owner'),
      onclick: () => inviteOwner(o, email, button, msg, codeZone, reload),
    });
    zone.appendChild(h('div', { class: 'pp-line adm-org-line' },
      h('div', { class: 'pp-who' }, h('b', { text: o.name }),
        h('span', { class: 'faint', text: `${tn('people.members', o.member_count)} · ${tn('people.teams', o.team_count)}` }),
        o.state !== 'active' ? tag(tp('people.suspended'), 'warn') : null),
      h('div', { class: 'adm-org-actions' },
        h('div', { class: 'field pp-field' }, email), button),
      h('div', { class: 'pp-full' }, msg)));
  }
}

function orgLine(o: AdmOrg) {
  return h('div', { class: 'adm-row' },
    h('span', { class: 'adm-who' }, h('b', { text: o.name })),
    h('span', { class: 'adm-facts faint', text: admT('adm.org_members', { n: o.member_count || 0, t: o.team_count || 0 }) }));
}
