export type OrgOwnerCandidate = { role?: string | null; state?: string | null };

export function hasActiveOwner(members: OrgOwnerCandidate[] | null | undefined): boolean {
  return (members || []).some((m) => m.role === 'owner' && m.state === 'active');
}

export function toggledOrganization(open: number | null, clicked: number): number | null {
  return open === clicked ? null : clicked;
}

export function outsideTeam<M extends { login: string }>(members: M[] | null | undefined, teamLogins: string[] | null | undefined): M[] {
  const inside = new Set(teamLogins || []);
  return (members || []).filter((m) => !inside.has(m.login));
}
