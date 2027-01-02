import { LANGUAGE_REGISTRY } from '../i18n/languages-pure.ts';
import type * as Api from '../../../tests/front/types/api.generated.js';

type Values<T extends string> = Record<T, true>;

const listed = (values: string): Record<string, true> => Object.fromEntries(values.split('|').map((value) => [value, true]));

const activity: Values<Api.DomainActivityState | Api.DomainSessionWorkState> = {
  background: true, idle: true, unknown: true, waiting: true, working: true };
const session: Values<Api.Apiv3SessionState> = { busy: true, ended: true, hibernated: true, inactive: true,
  interface: true, listening: true, no_session: true, unreachable: true, will_not_answer: true };
const thread: Values<Api.Apiv3ThreadState> = { archived: true, closed: true, open: true };
const handoff: Values<Api.Apiv3HandoffState> = { abandoned: true, done: true, handoff_note: true, hibernated: true, launch: true };
const person: Values<Api.DomainHumanPresenceState | Api.DomainGatewayPresenceState> = {
  offline: true, online: true, recent: true, active: true, never: true, seen: true, silent: true };
const action: Values<Api.Apiv3ActionState> = {
  cancelled: true, done: true, failed: true, in_progress: true, rejected: true, requested: true };
const level: Values<Api.Apiv3CognitiveLevel> = { advanced: true, basic: true, expert: true, max: true, standard: true };
const effort: Values<Api.DomainEffortLevel> = { high: true, low: true, max: true, medium: true, xhigh: true };
const measure: Values<Api.Apiv3MeasureState> = { measured: true, not_reported: true };
const wake: Values<Api.Apiv3WakeMode | Api.Apiv3EffectiveWakeMode> = { on_message: true, poll: true, push: true };
const endMode: Values<Api.DomainSessionEndMode> = { none: true, odea_only: true, process: true };
const endReason: Values<Api.Apiv3SessionEndReason> = { detached: true, expired: true, failed: true, handoff: true,
  hibernated: true, restarted: true, session_left: true, stop_requested: true, token_revoked: true };
const answer: Values<Api.DomainSessionAnswerReason> = { subscription_paused: true, subscription_suspended: true };
const reliability: Values<'official' | 'observed' | 'assumed'> = { official: true, observed: true, assumed: true };
const unread: Values<Api.Apiv3UnreadPart> = { account_aliases: true, account_choices: true, account_usage: true,
  agent_identities: true, auto_handoff_count: true, awaiting_human: true, confirmed_roots: true, cycle_volumes: true,
  ended_sessions: true, handoffs: true, human_wakeup: true, ignored_repositories: true, installations: true,
  last_messages: true, launch_threads: true, machine_choices: true, machine_load: true, machine_tokens: true,
  measured_since: true, merge_targets: true, message_counts: true, open_seats: true, open_sessions: true,
  project_commands: true, project_index: true, quota_history: true, quotas: true, repo_colors: true, scheduled_wakeups: true,
  session_actions: true, session_activity: true, session_launches: true, session_lineage: true, session_projects: true,
  session_threads: true, structure_crews: true, structure_requests: true, subscriptions: true, successor_presence: true, takeovers: true,
  thread_links: true, thread_projects: true, thread_sheet: true, thread_subjects: true, token_activity: true, tool_accounts: true };
const kinds: Values<Api.Apiv3MachineKind | Api.Apiv3MessageKind | Api.DomainAccountKind> = {
  application: true, machine: true, message: true, request: true, system: true, administration: true, person: true };
const presence: Values<Api.Apiv3PresenceState> = { available: true, away: true, busy: true };
const origin: Values<Api.Apiv3CacheLifetimeOrigin> = { measured: true, requested: true, unknown: true, usual: true };
const precision: Values<Api.Apiv3CachePrecision> = { approximate: true, fixed: true };
const tier: Values<Api.Apiv3BillingTier> = { free: true, local: true, paid: true };
const succession: Values<Api.DomainSessionSuccession> = { handoff: true, hibernation: true };
const trigger: Values<Api.Apiv3HandoffTrigger> = { auto: true, hibernate: true, manual: true };
const proof: Values<Api.Apiv3SessionIdentityProof> = { machine_token: true, session_secret: true };
const pulse: Values<Api.Apiv3PulseState> = { alive_busy: true, alive_idle: true };
const relaunch: Values<Api.Apiv3RelaunchState> = { none: true, parallel: true, question: true, restarted: true };
const scope: Values<Api.Apiv3PulseScope> = { all: true, default: true, project: true };

export const CLOSED_VALUES: Record<string, Record<string, true>> = {
  state: { ...session, ...thread, ...handoff, ...person, ...action, ...activity, ok: true, failed: true },
  work_state: activity, level: { ...level, ...effort }, requested_level: level, effort,
  cache_write_measure: measure, requests_measure: measure,
  wake_mode: wake, effective_mode: wake, mode: { ...wake, ...endMode },
  end_reason: endReason, reason: { ...answer, ...endReason }, unread, kind: kinds, presence,
  origin, precision, billing_tier: tier, succession, trigger, identity_proof: proof,
  pulse_state: pulse, relaunch_state: relaunch, scope,
  reliability, context_max_reliability: reliability,
  context_max_source: listed('connector|adapter|catalogue|modele|family'),
  nature: { fill: true, cumulative: true },
  public_name_source: { sheet: true, fallback: true },
  direction: { listen: true, open: true, both: true },
  visibility: { team: true, participants: true },
  type: { closed: true, open: true }, source: { turn: true, message: true, start: true },
  warning_code: { no_push_deliverer: true },
  detail: listed('tour|commande|outil|dialog open|input needed|sandbox request'),
  lang: listed(LANGUAGE_REGISTRY.map(({ code }) => code).join('|')),
};
