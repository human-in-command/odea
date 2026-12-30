import { $, api, clear, errorBox, h } from '../core/core.ts';
import { errorStatus, missedTick } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { codeCard, say, state } from '../people/people-ui.ts';
import type { ShownCode } from '../people/people-ui.ts';
import { admT } from './admin-console-pure.ts';
import type { AdmData, AdmOrg } from './admin-console-pure.ts';
import { toggledOrganization } from './admin-console-organizations-pure.ts';
import { organizationDetail } from './admin-console-organization-detail.ts';
import type { OrgDrawer } from './admin-console-organization-detail.ts';
import type { PeopleCtx } from '../people/people.ts';
import type { Reply, UiPeopleOrg } from '../../../tests/front/types/api.generated.js';

type Extra = {detail: UiPeopleOrg|null}|{error: unknown};
type Drawing = {panel: HTMLElement; data: AdmData; extra: unknown; reload: () => Promise<void>};

let openOrg: number|null = null;
let drawer: OrgDrawer = null;
let shownCode: ShownCode|null = null;
let drawn: Drawing|null = null;
const recentInviteLinks = new Map<number, string>();

export async function readOrganizationsTab(opts?: import('../core/core-pure.ts').ReadOptions): Promise<Extra> {
  if (openOrg == null) return { detail: null };
  try {
    return { detail: await (api('GET', `/api/v3/ui/organizations/${openOrg}`, undefined, opts) as Promise<UiPeopleOrg>) };
  } catch (e) {
    if (missedTick(e)) throw e;
    return { error: e };
  }
}

export function drawOrganizationsTab(panel: HTMLElement, data: AdmData, extra: unknown, reload: () => Promise<void>) {
  drawn = { panel, data, extra, reload };
  if (!panel.firstChild) mount(panel);
  drawList(data.overview.organizations, extra as Extra|undefined);
}

function redraw() {
  if (drawn) drawOrganizationsTab(drawn.panel, drawn.data, drawn.extra, drawn.reload);
}

async function reloadTab() {
  await drawn?.reload();
}

function zone(name: string): HTMLElement {
  return $(`[data-adm-zone="${name}"]`, drawn?.panel) as HTMLElement;
}

const context: PeopleCtx = {
  loadPeople: reloadTab,
  rerenderLocal: redraw,
  setOpenDrawer: (v: string|null) => { drawer = v as OrgDrawer; },
  setActiveTab: () => {},
  invite,
  recentInviteLinks,
  canLeave: false,
};

async function invite(o: {id: number; name: string}, body: Parameters<PeopleCtx['invite']>[1], button: HTMLButtonElement,
  msg: HTMLElement, clearValue: () => void) {
  button.disabled = true;
  clear(msg);
  try {
    const r = await (api('POST', `/api/v3/ui/organizations/${o.id}/invitations`, body) as Promise<Reply<'POST /api/v3/ui/organizations/{org_id}/invitations'>>);
    const link = `${location.origin}/#invitation=${r.code}`;
    if (r.id != null) recentInviteLinks.set(r.id, link);
    shownCode = { org: o.name, code: r.code, role: r.role, label: r.label, email: r.email,
      expires_at: r.expires_at, link, autoCopied: false };
    clearValue();
    showCode();
    zone('code').scrollIntoView({ block: 'start', behavior: 'smooth' });
    await reloadTab();
  } catch (e) {
    if (errorStatus(e) !== 401) say(msg, e);
  } finally {
    button.disabled = false;
  }
}

function mount(panel: HTMLElement) {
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
      await reloadTab();
    } catch (e) { if (errorStatus(e) !== 401) say(msg, e); }
  };
  name.addEventListener('keydown', (ev: KeyboardEvent) => { if (ev.key === 'Enter') { ev.preventDefault(); create(); } });
  panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': admT('adm.tab_organizations') },
    h('div', { class: 'section-title' }, h('span', { text: admT('adm.tab_organizations') })),
    h('div', { 'data-adm-zone': 'code' }),
    h('div', { 'data-adm-zone': 'orgs' }),
    h('div', { class: 'pp-form adm-org-create' },
      h('div', { class: 'field pp-field' }, name),
      h('button', { class: 'btn small', type: 'button', text: tp('people.org_create'), onclick: create }), msg)));
  showCode();
}

function showCode() {
  const code = clear(zone('code'));
  if (shownCode) code.appendChild(codeCard(shownCode, () => { shownCode = null; clear(code); }));
}

// Rows are rebuilt only when what they show changes, so a poll never steals what is being typed.
function drawList(organizations: AdmOrg[], extra: Extra|undefined) {
  const list = zone('orgs');
  const read = extra && 'detail' in extra && extra.detail?.id === openOrg ? extra.detail : null;
  const failure = extra && 'error' in extra && errorStatus(extra.error) !== 401 ? extra.error : null;
  const signature = JSON.stringify([organizations, openOrg, drawer, read, failure && String(failure)]);
  if (list.dataset.signature === signature) return;
  list.dataset.signature = signature;
  const typed = new Map(Array.from(list.querySelectorAll<HTMLInputElement>('input[data-org]'), (i): [string|undefined, string] => [i.dataset.org, i.value]));
  clear(list);
  if (!organizations.length) list.appendChild(h('div', { class: 'empty', text: admT('adm.empty_orgs') }));
  for (const o of organizations) {
    list.appendChild(orgLine(o));
    if (o.id !== openOrg) continue;
    const body = failure ? errorBox(failure)
      : read ? organizationDetail(read, drawer, context)
        : h('div', { class: 'faint', text: admT('adm.org_loading') });
    list.appendChild(h('div', { class: 'adm-org-detail' }, body));
  }
  for (const input of list.querySelectorAll<HTMLInputElement>('input[data-org]')) {
    input.value = typed.get(input.dataset.org) || input.value;
  }
}

function orgLine(o: AdmOrg) {
  const open = o.id === openOrg;
  return h('div', { class: 'adm-row' },
    h('span', { class: 'adm-who' }, h('b', { text: o.name })),
    h('span', { class: 'adm-facts faint', text: admT('adm.org_members', { n: o.member_count || 0, t: o.team_count || 0 }) }),
    h('button', {
      class: 'btn small',
      type: 'button',
      'aria-expanded': String(open),
      'aria-label': admT('adm.org_manage_aria', { org: o.name || '' }),
      text: open ? tp('people.team_manage_close') : tp('people.team_manage'),
      onclick: () => {
        openOrg = toggledOrganization(openOrg, o.id);
        drawer = null;
        redraw();
        void reloadTab();
      },
    }));
}
