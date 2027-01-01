type ThreadDetail = import('../../../tests/front/types/api.generated.js').MessagingThreadDetailResponse;
type AuthoredMessage = {author?: {handle?: string|null, session_code?: string|null}|null};

export function threadStruct(t: {state: string, team_visibility?: string|null}, takesPart: boolean): string {
  return `${t.state}|${takesPart ? 1 : 0}|${t.team_visibility || ''}`;
}

export function codesSessions(messages: Iterable<AuthoredMessage>): Map<string, Set<string>> {
  const codes: Map<string, Set<string>> = new Map();
  for (const m of messages) {
    const a = m.author;
    if (a && a.session_code) {
      const handle = (a.handle as string);
      const known = codes.get(handle) || new Set();
      known.add(a.session_code);
      codes.set(handle, known);
    }
  }
  return codes;
}

/** Generated view omits in_turn, stale, and value_stale; read them anyway. */
function metricsSig(m: (NonNullable<ThreadDetail['participants']>[number]['metrics']) & {in_turn?: unknown,
  stale?: unknown, value_stale?: unknown}|null) {
  return m ? [m.state, m.percent, m.context_used, m.in_turn, m.stale, m.value_stale] : null;
}

function seatOf(line: object): string[] | undefined {
  const seat = (line as { structure_seat?: { key: string, name: string } }).structure_seat;
  return seat && [seat.key, seat.name];
}

export function threadParticipantsLayoutSig(t: Pick<ThreadDetail, 'participants'|'pending_invites'>, codes: Map<string, Set<string>>): string {
  return JSON.stringify([
    (t.participants || []).map((p) => [p.handle, p.name, p.machine, p.agent_type,
      p.repo, p.session_id, p.session_code, p.session_role, p.role, p.warning_code,
      p.launch, p.model, p.effort, p.level, p.requested_level, p.takeover_of, seatOf(p)]),
    (t.pending_invites || []).map((i) => [i.id, i.target_agent_id, i.target_agent_name,
      i.owner_user_id, i.owner_name, i.requester_handle, !!i.can_decide]),
    [...codes].map(([handle, set]) => [handle, [...set].sort()]),
  ]);
}

export function threadParticipantsSig(t: Pick<ThreadDetail, 'participants'|'pending_invites'>, codes: Map<string, Set<string>>): string {
  return JSON.stringify([
    (t.participants || []).map((p) => [p.handle, p.name, p.machine, p.agent_type,
      p.repo, p.session_id, p.session_code, p.session_role, p.role, p.warning_code,
      p.launch, p.model, p.effort, p.level, p.requested_level, p.takeover_of,
      metricsSig(p.metrics), seatOf(p)]),
    (t.pending_invites || []).map((i) => [i.id, i.target_agent_id, i.target_agent_name,
      i.owner_user_id, i.owner_name, i.requester_handle, !!i.can_decide]),
    [...codes].map(([handle, set]) => [handle, [...set].sort()]),
  ]);
}

export function decisionsSig(t: Pick<ThreadDetail, 'decisions'|'decisions_total'>): string {
  return JSON.stringify([t.decisions_total,
    (t.decisions || []).map((d) => {
      const row = (d as typeof d & {session_id?: number|null});
      return [row.id, row.kind, row.text, row.said_by_human,
        row.said_by && row.said_by.name, row.author, row.session_id, row.message_id, row.created_at];
    })]);
}

export function factsSig(t: ThreadDetail, decisions: string): string {
  return JSON.stringify([t.created_at, t.created_by, t.last_activity_at, t.access,
    t.mandate, t.human_quote, t.human_name, t.state, t.closed_at, t.closed_reason, t.conclusion,
    t.closed_by, t.archived_at, t.refers_to, decisions]);
}
