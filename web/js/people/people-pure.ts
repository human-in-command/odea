import type {
  UiPeopleInvitation as PeopleInvitationRaw,
  UiPeopleMember as PeopleMemberRaw,
  UiPeopleTeam as PeopleTeamRaw,
} from '../../../tests/front/types/api.generated.js';

export type PeopleTeam = Partial<PeopleTeamRaw>;
export type PeopleInvitation = Partial<PeopleInvitationRaw>;
export type PeopleMember = Partial<PeopleMemberRaw>;
export type PeopleOrg = {
  my_role?: string | null;
  can_manage?: boolean;
  teams?: PeopleTeam[] | null;
  members?: PeopleMember[] | null;
  invitations?: PeopleInvitation[] | null;
};

export type MemberLabel = {
  primary: string;
  login?: string;
  member: PeopleMember | null;
};

export function normalizePeopleTab(tab: string | null | undefined): string {
  return tab === 'members' || tab === 'guests' ? tab : 'teams';
}

function isPendingInvitation(inv: PeopleInvitation | null | undefined): boolean {
  if (!inv) return false;
  return !inv.state || inv.state === 'pending';
}

export function splitInvitations<I extends PeopleInvitation>(invitations: Array<I | null> | null | undefined): { pending: I[]; past: I[] } {
  const pending: I[] = [];
  const past: I[] = [];
  for (const inv of invitations || []) {
    if (!inv) continue;
    if (isPendingInvitation(inv)) pending.push(inv);
    else past.push(inv);
  }
  return { pending, past };
}

export function displayTeamName(team: PeopleTeam | null | undefined, generalLabel: string = 'General'): string {
  if (!team) return '';
  if (team.is_default && (team.name === 'Général' || team.name === 'General')) {
    return generalLabel;
  }
  return team.name || '';
}

export function resolveInvitationTeamName(inv: PeopleInvitation | null | undefined, teams: Array<PeopleTeam | null> | null | undefined, generalLabel: string = 'General'): string | null {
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

export function defaultInviteTeamId(teams: Array<PeopleTeam | null> | null | undefined): string {
  const list = teams || [];
  const def = list.find((t) => t && t.is_default);
  if (def && def.id != null) return String(def.id);
  const first = list.find((t) => t && t.id != null);
  return first ? String(first.id) : '';
}

export function memberLookup(members: Array<PeopleMember | null> | null | undefined): Map<string, PeopleMember> {
  const map = new Map<string, PeopleMember>();
  for (const m of members || []) {
    if (m && m.login) map.set(m.login, m);
  }
  return map;
}

export function formatMemberLabel(login: string | null | undefined, membersMap: Map<string, PeopleMember> | null | undefined): MemberLabel {
  const m = membersMap && login ? membersMap.get(login) : null;
  if (m && m.display_name && m.display_name.trim()) {
    return { primary: m.display_name.trim(), login: m.login, member: m };
  }
  return { primary: login || '', login: login || '', member: m || null };
}

export function orgSummaryStats(org: PeopleOrg | null | undefined): { teamCount: number; memberCount: number; pendingInviteCount: number } {
  const teams = (org && org.teams) || [];
  const members = (org && org.members) || [];
  const { pending } = splitInvitations(org && org.invitations);
  return {
    teamCount: teams.length,
    memberCount: members.length,
    pendingInviteCount: org && org.can_manage ? pending.length : 0,
  };
}

export function canManageMember(org: PeopleOrg | null | undefined, member: PeopleMember | null | undefined): boolean {
  if (!org || !org.can_manage || !member || member.is_me) return false;
  return member.role !== 'owner' || org.my_role === 'owner';
}

export function changeableMemberRoles(org: PeopleOrg | null | undefined, member: PeopleMember | null | undefined): string[] {
  if (!canManageMember(org, member)) return [];
  const isOwner = !!org && org.my_role === 'owner';
  return availableInviteRoles(null, isOwner).filter((r) => r !== member?.role);
}

export function canLeaveOrganization(org: PeopleOrg | null | undefined): boolean {
  if (!org) return false;
  const owners = (org.members || []).filter((m) => m && m.role === 'owner').length;
  return !(org.my_role === 'owner' && owners <= 1);
}

export function canOpenTeamThread(org: PeopleOrg | null | undefined, team: PeopleTeam | null | undefined, me: PeopleMember | null | undefined): boolean {
  if (!org || org.my_role === 'guest' || !team || !me || !me.login) return false;
  return Array.isArray(team.members) && team.members.includes(me.login);
}

export function availableInviteRoles(roles: string[] | null | undefined, isOwner: boolean): string[] {
  const list = Array.isArray(roles) && roles.length ? roles : ['owner', 'admin', 'member', 'guest'];
  return list.filter((r) => isOwner || r !== 'owner');
}

export function needsTeamBeforeInvite(org: PeopleOrg | null | undefined): boolean {
  return !org || !Array.isArray(org.teams) || org.teams.length === 0;
}

export function teamThreadCount(team: PeopleTeam | null | undefined): number {
  const n = Number((team && team.thread_count) || 0);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

export function canDeleteTeam(org: PeopleOrg | null | undefined, team: PeopleTeam | null | undefined): boolean {
  if (!org || !org.can_manage || !team || team.id == null) return false;
  return teamThreadCount(team) === 0;
}
