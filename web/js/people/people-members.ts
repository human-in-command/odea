import { $, api, h, tag, when } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { humanPresenceLine } from '../participants/human-presence-pure.ts';
import { bindMenu, fillMenuItems } from '../core/menu.ts';
import {
  availableInviteRoles,
  canLeaveOrganization,
  canManageMember,
  changeableMemberRoles,
  defaultInviteTeamId,
  displayTeamName,
  needsTeamBeforeInvite,
  resolveInvitationTeamName,
  splitInvitations,
} from './people-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { ROLE, STATE, isSyntheticEmail, state, emailField, say, confirm, copy } from './people-ui.ts';

import type {
  UiPeopleOrg as Org,
  UiPeopleMember as Member,
  UiPeopleFormer as Former,
  UiPeopleInvitation as Invitation,
} from '../../../tests/front/types/api.generated.js';
import type { PeopleCtx } from './people.ts';

type MenuItem = { label: string; danger: boolean; onSelect: () => unknown };

export function newTeamDrawer(o: Org, ctx: PeopleCtx) {
  const msg = state();
  const name = h('input', {
    type: 'text',
    maxlength: '100',
    autocomplete: 'off',
    placeholder: tp('people.team_name'),
    'aria-label': tp('people.team_name_aria'),
  });
  const submitBtn = h('button', {
    class: 'btn small primary',
    type: 'button',
    text: tp('people.team_create'),
  });
  const go = async () => {
    const trimmed = name.value.trim();
    if (!trimmed) { name.focus(); return; }
    submitBtn.disabled = true;
    try {
      await api('POST', `/api/v3/ui/organizations/${o.id}/teams`, { name: trimmed });
      ctx.setOpenDrawer(null);
      ctx.setActiveTab('teams');
      await ctx.loadPeople();
    } catch (e) {
      submitBtn.disabled = false;
      if (errorStatus(e) !== 401) say(msg, e);
    }
  };
  submitBtn.addEventListener('click', go);
  name.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter') { ev.preventDefault(); go(); }
    if (ev.key === 'Escape') { ev.preventDefault(); ctx.setOpenDrawer(null); ctx.rerenderLocal(); }
  });

  return h('section', { class: 'card pp-drawer pp-drawer-team', 'aria-label': tp('people.new_team_title') },
    h('div', { class: 'pp-drawer-head' },
      h('span', { class: 'pp-title', text: tp('people.new_team_title') }),
      h('button', {
        class: 'link pp-drawer-close',
        type: 'button',
        text: tp('people.close'),
        onclick: () => { ctx.setOpenDrawer(null); ctx.rerenderLocal(); },
      })),
    h('div', { class: 'pp-drawer-row' },
      h('div', { class: 'field pp-field' }, name),
      submitBtn),
    msg);
}

// Require explicit target team; never silently assign invited members to a default team.
export function inviteDrawer(o: Org, roles: string[] | null | undefined, isOwner: boolean, ctx: PeopleCtx) {
  const msg = state();
  const drawerHead = h('div', { class: 'pp-drawer-head' },
    h('span', { class: 'pp-title', text: tp('people.invite_title', { org: o.name }) }),
    h('button', {
      class: 'link pp-drawer-close',
      type: 'button',
      text: tp('people.close'),
      onclick: () => { ctx.setOpenDrawer(null); ctx.rerenderLocal(); },
    }));

  if (needsTeamBeforeInvite(o)) {
    const teamName = h('input', {
      type: 'text',
      maxlength: '100',
      autocomplete: 'off',
      placeholder: tp('people.team_name'),
      'aria-label': tp('people.team_name_aria'),
    });
    const createBtn = h('button', {
      class: 'btn small primary',
      type: 'button',
      text: tp('people.team_create'),
    });
    const createFirstTeam = async () => {
      const trimmed = teamName.value.trim();
      if (!trimmed) { teamName.focus(); return; }
      createBtn.disabled = true;
      try {
        await api('POST', `/api/v3/ui/organizations/${o.id}/teams`, { name: trimmed });
        ctx.setOpenDrawer('invite');
        await ctx.loadPeople();
      } catch (e) {
        createBtn.disabled = false;
        if (errorStatus(e) !== 401) say(msg, e);
      }
    };
    createBtn.addEventListener('click', createFirstTeam);
    teamName.addEventListener('keydown', (ev: KeyboardEvent) => {
      if (ev.key === 'Enter') { ev.preventDefault(); createFirstTeam(); }
      if (ev.key === 'Escape') { ev.preventDefault(); ctx.setOpenDrawer(null); ctx.rerenderLocal(); }
    });

    return h('section', { class: 'card pp-drawer pp-drawer-invite pp-invite-empty-teams', 'aria-label': tp('people.invite') },
      drawerHead,
      h('p', { class: 'faint hint pp-invite-need-team', text: tp('people.invite_need_team') }),
      h('div', { class: 'pp-drawer-row' },
        h('div', { class: 'field pp-field' }, teamName),
        createBtn),
      msg);
  }

  const defaultId = defaultInviteTeamId(o.teams);
  const teamSelect = h('select', {
    id: `inv-eq-${o.id}`,
    'aria-label': tp('people.invite_team'),
  },
  (o.teams || []).map((team) => h('option', {
    value: String(team.id),
    text: displayTeamName(team, tp('people.team_general')),
    selected: String(team.id) === defaultId,
  })));

  const allowedRoles = availableInviteRoles(roles, isOwner);
  const roleSelect = h('select', { id: `inv-role-${o.id}` },
    allowedRoles.map((r) => h('option', {
      value: r,
      text: ROLE[r] || r,
      selected: r === 'member',
    })));
  const email = emailField(`inv-email-${o.id}`);
  const forWhom = h('input', {
    id: `inv-pour-${o.id}`,
    type: 'text',
    maxlength: '100',
    autocomplete: 'off',
    placeholder: tp('people.invite_for'),
  });

  const generateBtn = h('button', {
    class: 'btn primary small',
    type: 'button',
    text: tp('people.invite_generate'),
    onclick: () => {
      const selectedTeamId = Number(teamSelect.value);
      if (!selectedTeamId) return;
      ctx.invite(o, {
        role: roleSelect.value || 'member',
        team_id: selectedTeamId,
        label: forWhom.value.trim() || null,
        email: email.value.trim() || null,
      }, generateBtn, msg, () => {
        forWhom.value = '';
        email.value = '';
        ctx.setOpenDrawer(null);
      }, { autoCopy: true });
    },
  });

  return h('section', { class: 'card pp-drawer pp-drawer-invite', 'aria-label': tp('people.invite') },
    drawerHead,
    h('div', { class: 'pp-invite-quick' },
      h('div', { class: 'field pp-invite-team-field' },
        h('label', { for: `inv-eq-${o.id}`, text: tp('people.invite_team') }),
        teamSelect),
      generateBtn),
    h('p', { class: 'faint hint pp-invite-hint', text: tp('people.invite_no_email_hint') }),
    h('details', { class: 'pp-invite-options' },
      h('summary', { class: 'pp-invite-options-summary', text: tp('people.invite_options') }),
      h('div', { class: 'pp-grid pp-invite-options-body' },
        h('div', { class: 'field' }, h('label', { for: `inv-email-${o.id}`, text: tp('people.email_opt') }), email),
        h('div', { class: 'field' }, h('label', { for: `inv-role-${o.id}`, text: tp('people.role') }), roleSelect),
        h('div', { class: 'field' }, h('label', { for: `inv-pour-${o.id}`, text: tp('people.for') }), forWhom))),
    msg);
}

export function membersTabView(o: Org, ctx: PeopleCtx) {
  const { pending, past } = splitInvitations(o.invitations);
  const blocks: unknown[] = [membersCard(o, ctx)];
  if (o.can_manage && (pending.length > 0 || past.length > 0)) {
    blocks.push(invitationsCard(o, pending, past, ctx));
  }
  if (o.can_manage && (o.former || []).length > 0) {
    blocks.push(withdrawnCard(o, ctx));
  }
  if (ctx.canLeave && canLeaveOrganization(o)) {
    blocks.push(leaveCard(o, ctx));
  }
  return h('div', { class: 'pp-members-pane' }, blocks);
}

function rowOverflowMenu(ariaLabel: string, items: (MenuItem | null)[]) {
  const valid = items.filter(Boolean) as MenuItem[];
  if (!valid.length) return null;
  const menu = h('div', { class: 'pp-row-menu', role: 'menu', hidden: true });
  const btn = h('button', {
    class: 'pp-more-btn',
    type: 'button',
    'aria-label': ariaLabel,
    'aria-haspopup': 'menu',
    'aria-expanded': 'false',
    text: '⋯',
  });
  fillMenuItems(menu, valid.map((item) => ({
    label: item.label,
    danger: item.danger,
    onSelect: item.onSelect,
  })), { itemClass: 'pp-row-menu-item' });
  bindMenu({
    trigger: btn,
    panel: menu,
    label: ariaLabel,
    outsideIgnore: '.pp-more-wrap',
  });
  return h('div', { class: 'pp-more-wrap' }, btn, menu);
}

function accountActionSpec(o: Org, c: Member | Former, ctx: PeopleCtx) {
  const filePath = (what: string) => `/api/v3/ui/organizations/${o.id}/accounts/${encodeURIComponent(c.login)}/${what}`;
  if (c.state === 'suspended') {
    const msg = state();
    return {
      menuItem: {
        label: tp('people.enable'),
        danger: false,
        onSelect: async () => {
          try { await api('POST', filePath('enable')); ctx.loadPeople(); }
          catch (e) { if (errorStatus(e) !== 401) say(msg, e); }
        },
      },
      full: msg,
    };
  }
  const k = confirm(tp('people.disable'),
    tp('people.disable_text', { login: c.login }),
    () => api('POST', filePath('disable')),
    ctx.loadPeople);
  return {
    menuItem: {
      label: tp('people.disable'),
      danger: true,
      onSelect: () => { k.open(); },
    },
    full: h('div', null, k.strip, k.msg),
  };
}

function roleChangeSpec(o: Org, c: Member, ctx: PeopleCtx) {
  const roles = changeableMemberRoles(o, c);
  if (!roles.length) return null;
  const msg = state();
  const select = h('select', { 'aria-label': tp('people.role') },
    roles.map((r) => h('option', { value: r, text: ROLE[r] || r })));
  const strip = h('div', { class: 'confirm', hidden: true },
    h('div', { class: 'faint', text: tp('people.change_role_text', { login: c.login }) }),
    select,
    h('div', { class: 'actions' },
      h('button', {
        class: 'btn small primary',
        type: 'button',
        text: tp('people.change_role_save'),
        onclick: async (ev: { target: HTMLButtonElement }) => {
          ev.target.disabled = true;
          try {
            await api('PATCH', `/api/v3/ui/organizations/${o.id}/members/${encodeURIComponent(c.login)}`, { role: select.value });
            strip.hidden = true;
            ctx.loadPeople();
          } catch (e) {
            ev.target.disabled = false;
            if (errorStatus(e) !== 401) say(msg, e);
          }
        },
      }),
      h('button', {
        class: 'link',
        type: 'button',
        text: tp('people.cancel'),
        onclick: () => { strip.hidden = true; },
      })));
  return {
    menuItem: {
      label: tp('people.change_role'),
      danger: false,
      onSelect: () => { strip.hidden = false; select.focus(); },
    },
    full: h('div', null, strip, msg),
  };
}

function membersCard(o: Org, ctx: PeopleCtx) {
  const lines = (o.members || []).map((m) => {
    const manageable = canManageMember(o, m);
    const role = manageable ? roleChangeSpec(o, m, ctx) : null;
    const acc = manageable ? accountActionSpec(o, m, ctx) : null;
    const rem = manageable ? confirm(tp('people.remove'),
      tp('people.remove_text', { login: m.login, org: o.name }),
      () => api('DELETE', `/api/v3/ui/organizations/${o.id}/members/${encodeURIComponent(m.login)}`),
      ctx.loadPeople) : null;

    const overflow = manageable ? rowOverflowMenu(tp('people.member_actions_aria', { login: m.login }), [
      role ? role.menuItem : null,
      acc ? acc.menuItem : null,
      rem ? { label: tp('people.remove'), danger: true, onSelect: () => rem.open() } : null,
    ]) : null;

    // Contract omits `presence` on member rows; read optionally if present.
    const { presence } = (m as object) as { presence?: string };
    const pres = m.is_me ? null : humanPresenceLine(presence);
    const hasDisplay = m.display_name && m.display_name.toLowerCase() !== m.login;

    return h('div', { class: 'pp-line pp-member-row' },
      h('div', { class: 'pp-who' },
        h('span', {
          class: `pp-member-dot${pres && pres.etat === 'online' ? ' online' : ''}`,
          'aria-hidden': 'true',
        }),
        hasDisplay ? h('span', { class: 'pp-member-primary', text: m.display_name }) : null,
        h('span', { class: hasDisplay ? 'mono faint' : 'mono', text: m.login }),
        m.email && !isSyntheticEmail(m.email) ? h('span', { class: 'faint pp-email', text: m.email }) : null,
        m.is_me ? h('span', { class: 'faint', text: tp('people.me') }) : null),
      h('div', { class: 'pp-line-end' },
        pres ? h('span', { class: `pp-presence pp-presence-${pres.etat}`, text: pres.texte }) : null,
        tag(ROLE[m.role] || m.role, m.role === 'owner' ? 'op' : ''),
        m.state === 'suspended' ? tag(tp('people.disabled'), 'archive') : null,
        overflow),
      rem || acc || role ? h('div', { class: 'pp-full' }, role ? role.full : null, rem ? rem.strip : null, rem ? rem.msg : null, acc ? acc.full : null) : null);
  });

  return h('section', { class: 'card pp-members-card' },
    h('div', { class: 'pp-title', text: tn('people.members', (o.members || []).length) }),
    lines);
}

function invitationsCard(o: Org, pending: Invitation[], past: Invitation[], ctx: PeopleCtx) {
  const line = (i: Invitation) => {
    const isPending = !i.state || i.state === 'pending';
    const rev = isPending ? confirm(tp('people.revoke'), tp('people.code_dies'),
      () => api('POST', `/api/v3/ui/organizations/${o.id}/invitations/${i.id}/revoke`),
      ctx.loadPeople) : null;
    const teamLabel = resolveInvitationTeamName(i, o.teams, tp('people.team_general'));
    const detail = [
      i.email,
      ROLE[i.role] || i.role,
      teamLabel ? tp('people.inv_team', { team: teamLabel }) : null,
      isPending && i.expires_at ? tp('people.inv_until', { quand: when(i.expires_at) })
        : i.state === 'used' ? tp('people.inv_used_by', { login: i.used_by || '—', quand: when(i.used_at) }) : null,
      i.created_by ? tp('people.inv_from', { login: i.created_by }) : null,
    ].filter(Boolean).join(' · ');

    // Contract omits `code` on listed invitations; only in-session links carry it.
    const { code } = (i as object) as { code?: string };
    const link = ctx.recentInviteLinks.get(i.id) || (code ? `${location.origin}/#invitation=${code}` : null);
    const copyStatus = link ? h('span', { class: 'faint pp-copy-status', role: 'status' }) : null;
    const copyBtn = isPending && link ? h('button', {
      class: 'btn small',
      type: 'button',
      text: tp('people.copy_link'),
      onclick: () => copy(link, copyStatus),
    }) : null;
    const revokeBtn = rev ? h('button', {
      class: 'link pp-revoke-link',
      type: 'button',
      text: tp('people.revoke'),
      onclick: () => rev.open(),
    }) : null;

    return h('div', { class: 'pp-line' },
      h('div', { class: 'pp-who' },
        h('span', { class: 'pp-inv-label', text: i.label || i.email || tp('people.inv_unnamed') }),
        h('span', { class: 'faint', text: detail })),
      h('div', { class: 'pp-line-end' },
        !isPending ? tag(STATE[i.state] || i.state, 'archive') : null,
        copyBtn,
        copyStatus,
        revokeBtn),
      rev ? h('div', { class: 'pp-full' }, rev.strip, rev.msg) : null);
  };

  return h('section', { class: 'card pp-invitations-card' },
    h('div', { class: 'pp-title', text: pending.length ? tn('people.pending', pending.length) : tp('people.invitations') }),
    pending.map(line),
    past.length ? h('details', { class: 'pp-passed' },
      h('summary', { text: tn('people.past', past.length) }),
      past.map(line)) : null);
}

function withdrawnCard(o: Org, ctx: PeopleCtx) {
  const lines = (o.former || []).map((c) => {
    const acc = c.elsewhere ? null : accountActionSpec(o, c, ctx);
    const overflow = acc ? rowOverflowMenu(tp('people.member_actions_aria', { login: c.login }), [acc.menuItem]) : null;
    return h('div', { class: 'pp-line' },
      h('div', { class: 'pp-who' },
        h('span', { class: 'mono', text: c.login }),
        c.display_name && c.display_name.toLowerCase() !== c.login ? h('span', { class: 'faint', text: c.display_name }) : null,
        c.email && !isSyntheticEmail(c.email) ? h('span', { class: 'faint pp-email', text: c.email }) : null),
      h('div', { class: 'pp-line-end' },
        c.state === 'suspended' ? tag(tp('people.disabled'), 'archive') : tag(tp('people.active'), 'frais'),
        c.elsewhere ? h('span', { class: 'faint', text: tp('people.elsewhere') }) : overflow),
      acc ? h('div', { class: 'pp-full' }, acc.full) : null);
  });
  return h('details', { class: 'card pp-former' },
    h('summary', { class: 'pp-former-summary' },
      h('span', { class: 'pp-title', text: tn('people.former', (o.former || []).length) })),
    h('div', { class: 'pp-former-body' }, lines));
}

function leaveCard(o: Org, ctx: PeopleCtx) {
  const c = confirm(tp('people.leave'),
    tp('people.leave_text', { org: o.name }),
    () => api('POST', `/api/v3/ui/organizations/${o.id}/leave`),
    ctx.loadPeople);
  const linkBtn = h('button', {
    class: 'link pp-leave-link',
    type: 'button',
    text: tp('people.leave'),
    onclick: () => c.open(),
  });
  return h('div', { class: 'pp-leave' }, linkBtn, c.strip, c.msg);
}
