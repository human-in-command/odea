// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').MessagingThreadDetailResponse} ThreadDetail */
/** @typedef {{author?: {handle?: string|null, session_code?: string|null}|null}} AuthoredMessage */

/**
 * @param {{state: string, team_visibility?: string|null}} t
 * @param {boolean} takesPart
 * @returns {string}
 */
export function threadStruct(t, takesPart) {
  return `${t.state}|${takesPart ? 1 : 0}|${t.team_visibility || ''}`;
}

/**
 * @param {Iterable<AuthoredMessage>} messages
 * @returns {Map<string, Set<string>>}
 */
export function codesSessions(messages) {
  /** @type {Map<string, Set<string>>} */
  const codes = new Map();
  for (const m of messages) {
    const a = m.author;
    if (a && a.session_code) {
      const handle = /** @type {string} */ (a.handle);
      const known = codes.get(handle) || new Set();
      known.add(a.session_code);
      codes.set(handle, known);
    }
  }
  return codes;
}

/**
 * Generated view omits in_turn, stale, and value_stale; read them anyway.
 * @param {(NonNullable<ThreadDetail['participants']>[number]['metrics']) & {in_turn?: unknown,
 *   stale?: unknown, value_stale?: unknown}|null} m
 */
function metricsSig(m) {
  return m ? [m.state, m.percent, m.context_used, m.in_turn, m.stale, m.value_stale] : null;
}

/**
 * @param {Pick<ThreadDetail, 'participants'|'pending_invites'>} t
 * @param {Map<string, Set<string>>} codes
 * @returns {string}
 */
export function threadParticipantsLayoutSig(t, codes) {
  return JSON.stringify([
    (t.participants || []).map((p) => [p.handle, p.name, p.machine, p.agent_type,
      p.repo, p.session_id, p.session_code, p.session_role, p.role, p.warning_code,
      p.launch, p.model, p.effort, p.level, p.requested_level, p.takeover_of]),
    (t.pending_invites || []).map((i) => [i.id, i.target_agent_id, i.target_agent_name,
      i.owner_user_id, i.owner_name, i.requester_handle, !!i.can_decide]),
    [...codes].map(([handle, set]) => [handle, [...set].sort()]),
  ]);
}

/**
 * @param {Pick<ThreadDetail, 'participants'|'pending_invites'>} t
 * @param {Map<string, Set<string>>} codes
 * @returns {string}
 */
export function threadParticipantsSig(t, codes) {
  return JSON.stringify([
    (t.participants || []).map((p) => [p.handle, p.name, p.machine, p.agent_type,
      p.repo, p.session_id, p.session_code, p.session_role, p.role, p.warning_code,
      p.launch, p.model, p.effort, p.level, p.requested_level, p.takeover_of,
      metricsSig(p.metrics)]),
    (t.pending_invites || []).map((i) => [i.id, i.target_agent_id, i.target_agent_name,
      i.owner_user_id, i.owner_name, i.requester_handle, !!i.can_decide]),
    [...codes].map(([handle, set]) => [handle, [...set].sort()]),
  ]);
}

/**
 * @param {Pick<ThreadDetail, 'decisions'|'decisions_total'>} t
 * @returns {string}
 */
export function decisionsSig(t) {
  return JSON.stringify([t.decisions_total,
    (t.decisions || []).map((d) => {
      const row = /** @type {typeof d & {session_id?: number|null}} */ (d);
      return [row.id, row.kind, row.text, row.said_by_human,
        row.said_by && row.said_by.name, row.author, row.session_id, row.message_id, row.created_at];
    })]);
}

/**
 * @param {ThreadDetail} t
 * @param {string} decisions
 * @returns {string}
 */
export function factsSig(t, decisions) {
  return JSON.stringify([t.created_at, t.created_by, t.last_activity_at, t.access,
    t.mandate, t.human_quote, t.human_name, t.state, t.closed_at, t.closed_reason, t.conclusion,
    t.closed_by, t.archived_at, t.refers_to, decisions]);
}
