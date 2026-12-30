import { api, h, tag } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { confirm, emailField, say, state } from '../people/people-ui.ts';
import { inviteDrawer, membersTabView, newTeamDrawer } from '../people/people-members.ts';
import { canDeleteTeam, displayTeamName, formatMemberLabel, memberLookup, teamThreadCount } from '../people/people-pure.ts';
import { admT } from './admin-console-pure.ts';
import { hasActiveOwner, outsideTeam } from './admin-console-organizations-pure.ts';
import type { PeopleCtx } from '../people/people.ts';
import type { UiPeopleOrg, UiPeopleTeam } from '../../../tests/front/types/api.generated.js';

export type OrgDrawer = 'new-team' | 'invite' | null;

export function organizationDetail(o: UiPeopleOrg, drawer: OrgDrawer, ctx: PeopleCtx) {
  return [
    o.state !== 'active' ? h('p', null, tag(tp('people.suspended'), 'warn')) : null,
    hasActiveOwner(o.members) ? null : ownerInvitation(o, ctx),
    h('div', { class: 'pp-org-actions' },
      drawerButton(tp('people.cta_new_team'), 'new-team', drawer, ctx),
      drawerButton(tp('people.cta_invite'), 'invite', drawer, ctx)),
    drawer === 'new-team' ? newTeamDrawer(o, ctx) : null,
    drawer === 'invite' ? inviteDrawer(o, null, o.my_role === 'owner', ctx) : null,
    membersTabView(o, ctx),
    h('div', { class: 'pp-title adm-org-teams-title', text: tp('people.tab_teams') }),
    h('div', { class: 'pp-teams-grid' }, (o.teams || []).map((team) => teamCard(o, team, ctx))),
  ];
}

function drawerButton(label: string, id: 'new-team' | 'invite', drawer: OrgDrawer, ctx: PeopleCtx) {
  return h('button', {
    class: `btn small${drawer === id ? ' active' : ''}`,
    type: 'button',
    'aria-expanded': String(drawer === id),
    text: label,
    onclick: () => {
      ctx.setOpenDrawer(drawer === id ? null : id);
      ctx.rerenderLocal();
    },
  });
}

function ownerInvitation(o: UiPeopleOrg, ctx: PeopleCtx) {
  const msg = state();
  const email = emailField(null, tp('people.owner_email_aria', { org: o.name }));
  email.dataset.org = String(o.id);
  const button: HTMLButtonElement = h('button', {
    class: 'btn small primary',
    type: 'button',
    text: tp('people.invite_owner'),
    onclick: () => {
      const address = email.value.trim();
      if (!address) { say(msg, new Error(tp('people.need_owner_email'))); email.focus(); return; }
      void ctx.invite(o, { role: 'owner', team_id: null, label: null, email: address }, button, msg,
        () => { email.value = email.defaultValue; });
    },
  });
  return h('div', { class: 'card adm-org-ownerless' },
    h('p', { class: 'adm-org-warning', role: 'status', text: admT('adm.org_no_active_owner') }),
    h('div', { class: 'adm-org-actions' }, h('div', { class: 'field pp-field' }, email), button),
    msg);
}

function teamCard(o: UiPeopleOrg, team: UiPeopleTeam, ctx: PeopleCtx) {
  const msg = state();
  const name = displayTeamName(team, tp('people.team_general'));
  const lookup = memberLookup(o.members);
  const chips = (team.members || []).map((login) => {
    const label = formatMemberLabel(login, lookup).primary;
    return h('span', { class: 'pp-member', title: login },
      h('span', { class: 'pp-member-name', text: label }),
      team.is_default ? null : h('button', {
        class: 'pp-x',
        type: 'button',
        title: tp('people.team_remove', { login, team: name }),
        'aria-label': tp('people.team_remove', { login, team: name }),
        text: '×',
        onclick: async () => {
          try {
            await api('DELETE', `/api/v3/ui/teams/${team.id}/members/${encodeURIComponent(login)}`);
            await ctx.loadPeople();
          } catch (e) { if (errorStatus(e) !== 401) say(msg, e); }
        },
      }));
  });
  const remove = canDeleteTeam(o, team) ? confirm(tp('people.team_delete'),
    tp('people.team_delete_confirm', { team: name }),
    () => api('DELETE', `/api/v3/ui/teams/${team.id}`),
    ctx.loadPeople) : null;

  return h('article', { class: 'card pp-team-card' },
    h('div', { class: 'pp-team-head' },
      h('div', { class: 'pp-team-title' },
        h('h2', { class: 'pp-team-name', text: name }),
        h('span', { class: 'pp-team-count', text: tn('people.members', (team.members || []).length) }))),
    h('div', { class: 'pp-members' }, chips.length ? chips : h('span', { class: 'faint', text: tp('people.nobody') })),
    team.is_default ? h('p', { class: 'faint pp-team-default-note', text: tp('people.team_default_note') }) : teamAddControl(o, team, name, msg, ctx),
    h('footer', { class: 'pp-team-foot' },
      h('button', {
        class: 'link pp-team-delete-btn',
        type: 'button',
        disabled: !remove,
        title: remove ? null : tp('people.team_delete_not_empty', { n: teamThreadCount(team) }),
        text: tp('people.team_delete'),
        onclick: () => remove?.open(),
      })),
    remove ? remove.strip : null,
    remove ? remove.msg : null,
    msg);
}

function teamAddControl(o: UiPeopleOrg, team: UiPeopleTeam, name: string, msg: HTMLElement, ctx: PeopleCtx) {
  const outside = outsideTeam(o.members, team.members);
  if (!outside.length) return null;
  const select = h('select', { 'aria-label': tp('people.team_add_aria', { team: name }) },
    h('option', { value: '', text: tp('ppl.add') }),
    outside.map((m) => h('option', {
      value: m.login,
      text: m.display_name && m.display_name.toLowerCase() !== m.login ? `${m.display_name} (${m.login})` : m.login,
    })));
  select.addEventListener('change', async () => {
    if (!select.value) return;
    try {
      await api('POST', `/api/v3/ui/teams/${team.id}/members`, { login: select.value });
      await ctx.loadPeople();
    } catch (e) { if (errorStatus(e) !== 401) say(msg, e); }
  });
  return h('div', { class: 'pp-add' }, select);
}
