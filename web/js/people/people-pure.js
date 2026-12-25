// @ts-check

/** @typedef {Partial<import('../../../tests/front/types/api.generated.js').UiPeopleTeam>} PeopleTeam */
/** @typedef {Partial<import('../../../tests/front/types/api.generated.js').UiPeopleInvitation>} PeopleInvitation */
/** @typedef {Partial<import('../../../tests/front/types/api.generated.js').UiPeopleMember>} PeopleMember */
/** @typedef {{my_role?: string | null, can_manage?: boolean, teams?: PeopleTeam[] | null, members?: PeopleMember[] | null, invitations?: PeopleInvitation[] | null}} PeopleOrg */

/**
 * @typedef {object} MemberLabel
 * @property {string} primary
 * @property {string} [login]
 * @property {PeopleMember|null} member
 */

/**
 * @param {string|null|undefined} tab
 * @returns {string}
 */
export function normalizePeopleTab(tab) {
  return tab === 'members' ? 'members' : 'teams';
}

/**
 * @param {PeopleInvitation|null|undefined} inv
 * @returns {boolean}
 */
function isPendingInvitation(inv) {
  if (!inv) return false;
  return !inv.state || inv.state === 'pending';
}

/**
 * @template {PeopleInvitation} I
 * @param {Array<I|null>|null|undefined} invitations
 * @returns {{pending: I[], past: I[]}}
 */
export function splitInvitations(invitations) {
  /** @type {I[]} */
  const pending = [];
  /** @type {I[]} */
  const past = [];
  for (const inv of invitations || []) {
    if (!inv) continue;
    if (isPendingInvitation(inv)) pending.push(inv);
    else past.push(inv);
  }
  return { pending, past };
}

/**
 * @param {PeopleTeam|null|undefined} team
 * @param {string} [generalLabel]
 * @returns {string}
 */
export function displayTeamName(team, generalLabel = 'General') {
  if (!team) return '';
  if (team.is_default && (team.name === 'Général' || team.name === 'General')) {
    return generalLabel;
  }
  return team.name || '';
}

/**
 * @param {PeopleInvitation|null|undefined} inv
 * @param {Array<PeopleTeam|null>|null|undefined} teams
 * @param {string} [generalLabel]
 * @returns {string|null}
 */
export function resolveInvitationTeamName(inv, teams, generalLabel = 'General') {
  if (!inv) return null;
  if (inv.team) {
    if (inv.team === 'Général' || inv.team === 'General') {
      const def = (teams || []).find((t) => t && t.is_default);
      if (def && def.name === inv.team) return generalLabel;
    }
    return inv.team;
  }
  if (inv.team_id != null) {
    const found = (teams || []).find((t) => t && Number(t.id) === Number(inv.team_id));
    if (found) return displayTeamName(found, generalLabel);
  }
  return null;
}

/**
 * @param {Array<PeopleTeam|null>|null|undefined} teams
 * @returns {string}
 */
export function defaultInviteTeamId(teams) {
  const list = teams || [];
  const def = list.find((t) => t && t.is_default);
  if (def && def.id != null) return String(def.id);
  const first = list.find((t) => t && t.id != null);
  return first ? String(first.id) : '';
}

/**
 * @param {Array<PeopleMember|null>|null|undefined} members
 * @returns {Map<string, PeopleMember>}
 */
export function memberLookup(members) {
  /** @type {Map<string, PeopleMember>} */
  const map = new Map();
  for (const m of members || []) {
    if (m && m.login) map.set(m.login, m);
  }
  return map;
}

/**
 * @param {string|null|undefined} login
 * @param {Map<string, PeopleMember>|null|undefined} membersMap
 * @returns {MemberLabel}
 */
export function formatMemberLabel(login, membersMap) {
  const m = membersMap && login ? membersMap.get(login) : null;
  if (m && m.display_name && m.display_name.trim()) {
    return { primary: m.display_name.trim(), login: m.login, member: m };
  }
  return { primary: login || '', login: login || '', member: m || null };
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @returns {{teamCount: number, memberCount: number, pendingInviteCount: number}}
 */
export function orgSummaryStats(org) {
  const teams = (org && org.teams) || [];
  const members = (org && org.members) || [];
  const { pending } = splitInvitations(org && org.invitations);
  return {
    teamCount: teams.length,
    memberCount: members.length,
    pendingInviteCount: org && org.can_manage ? pending.length : 0,
  };
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @param {PeopleMember|null|undefined} member
 * @returns {boolean}
 */
export function canManageMember(org, member) {
  if (!org || !org.can_manage || !member || member.is_me) return false;
  return member.role !== 'owner' || org.my_role === 'owner';
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @returns {boolean}
 */
export function canLeaveOrganization(org) {
  if (!org) return false;
  const owners = (org.members || []).filter((m) => m && m.role === 'owner').length;
  return !(org.my_role === 'owner' && owners <= 1);
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @param {PeopleTeam|null|undefined} team
 * @param {PeopleMember|null|undefined} me
 * @returns {boolean}
 */
export function canOpenTeamThread(org, team, me) {
  if (!org || org.my_role === 'guest' || !team || !me || !me.login) return false;
  return Array.isArray(team.members) && team.members.includes(me.login);
}

/**
 * @param {string[]|null|undefined} roles
 * @param {boolean} isOwner
 * @returns {string[]}
 */
export function availableInviteRoles(roles, isOwner) {
  const list = Array.isArray(roles) && roles.length ? roles : ['owner', 'admin', 'member', 'guest'];
  return list.filter((r) => isOwner || r !== 'owner');
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @returns {boolean}
 */
export function needsTeamBeforeInvite(org) {
  return !org || !Array.isArray(org.teams) || org.teams.length === 0;
}

/**
 * @param {PeopleTeam|null|undefined} team
 * @returns {number}
 */
export function teamThreadCount(team) {
  const n = Number((team && team.thread_count) || 0);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

/**
 * @param {PeopleOrg|null|undefined} org
 * @param {PeopleTeam|null|undefined} team
 * @returns {boolean}
 */
export function canDeleteTeam(org, team) {
  if (!org || !org.can_manage || !team || team.id == null) return false;
  return teamThreadCount(team) === 0;
}

