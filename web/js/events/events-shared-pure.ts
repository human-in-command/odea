import { localizedPublicName } from '../participants/agent-name-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { chainRefusalList } from '../participants/spawn-refusal-pure.ts';
import { dateTime } from '../wakeups/wakeups-display-pure.ts';
import { providerName } from '../core/tools.ts';

// Read `event_data` via permissive EventPayload union; `_merged*` fields are screen-only merges.
export type ThreadLine = Omit<import('../../../tests/front/types/api.generated.js').MessagingMessageItemResponse, 'event_data'> & {
  event_data?: EventPayload;
  _mergedFiles?: import('../attachments/attachments-carrier-pure.ts').FileEntry[];
  _mergedCarrierIds?: (number | undefined)[];
};

export interface EventRendering {
  famille: string;
  ton: string | null;
  qui: string | null;
  texte: string;
  libelle?: string | null;
  document?: number | null;
  bloc?: number | string | null;
  demande?: ThreadLine | null;
  titre?: string | null;
  quiRetire?: string | null;
  raison?: string | null;
  mergedData?: EventPayload;
  short?: string;
}

export interface CreditLine {
  provider?: string | null;
  provider_label?: string | null;
  window?: string | null;
  client_zdr?: boolean | null;
  resets_at?: string | null;
  reset_time?: string | null;
}

export interface ZdrLine {
  subscription?: string | null;
  label?: string | null;
  sessions?: string[] | null;
}

export interface EventPayload {
  state?: string | import('../../../tests/front/types/api.generated.js').DomainGatewayProposalState | import('../../../tests/front/types/api.generated.js').DomainLaunchFailureState;
  attachment_ids?: number[];
  attachments?: number[];
  actor?: import('../../../tests/front/types/api.generated.js').DomainEventActor;
  block_id?: number;
  body?: string;
  document_id?: number;
  excerpt?: string;
  title?: string;
  label?: string;
  status?: import('../../../tests/front/types/api.generated.js').DomainBlockDecisionStatus | import('../../../tests/front/types/api.generated.js').Apiv3ThreadStepStatus;
  days?: number;
  days_text?: string;
  reason?: string;
  thread_id?: number;
  by_creator?: boolean;
  conclusion?: string;
  creator?: string;
  unanswered?: import('../../../tests/front/types/api.generated.js').DomainUnansweredRequest[];
  wakeups?: import('../../../tests/front/types/api.generated.js').DomainCancelledWakeupItem[] | null;
  access_mode?: string;
  action?: import('../../../tests/front/types/api.generated.js').DomainDocumentAction | number | import('../../../tests/front/types/api.generated.js').Apiv3GatewayProposalAction | import('../../../tests/front/types/api.generated.js').DomainInviteApprovalAction | string;
  archive_action?: import('../../../tests/front/types/api.generated.js').DomainDocumentArchiveAction;
  audience?: string;
  block_count?: number;
  blocks?: number[];
  deck?: boolean;
  deck_id?: number;
  deleted?: boolean;
  detail?: string;
  done?: boolean;
  effective_access_mode?: string;
  feedback?: boolean;
  filed?: boolean;
  files?: number;
  last_at?: string;
  nature?: string;
  origin_thread_id?: number;
  pin_action?: import('../../../tests/front/types/api.generated.js').DomainDocumentPinAction;
  round?: number;
  summary?: string;
  remarks?: number;
  tally?: { key: string; label: string; count: number }[];
  updates?: number;
  version?: number;
  session?: string;
  comment?: string;
  minutes?: number;
  decided_by?: string;
  gateway_id?: number;
  name?: string;
  proposal_id?: number;
  requester?: string;
  duration_h?: number;
  permissions?: import('../../../tests/front/types/api.generated.js').Apiv3GatewayPermission;
  target_gateway_id?: number;
  confirmed?: boolean;
  from?: import('../../../tests/front/types/api.generated.js').Apiv3ThreadAccess | import('../../../tests/front/types/api.generated.js').Apiv3ThreadStepStatus;
  goal?: string;
  previous?: string;
  to?: import('../../../tests/front/types/api.generated.js').Apiv3ThreadAccess | import('../../../tests/front/types/api.generated.js').Apiv3ThreadStepStatus;
  agent_id?: number;
  agent_name?: string;
  direction?: string;
  invite_id?: number;
  owner_name?: string;
  owner_user_id?: number;
  team_name?: string;
  requester_handle?: string;
  auto?: boolean;
  because?: string;
  by_agent_id?: number;
  by_session_id?: number;
  cause?: import('../../../tests/front/types/api.generated.js').DomainInviteCause | import('../../../tests/front/types/api.generated.js').DomainJoinCause | import('../../../tests/front/types/api.generated.js').DomainRemoveCause | string;
  credit?: import('../../../tests/front/types/api.generated.js').DomainCreditExhaustedDetail;
  credit_moved?: import('../../../tests/front/types/api.generated.js').DomainCreditMovedDetail;
  gateway?: import('../../../tests/front/types/api.generated.js').DomainGatewayEventDetail;
  handoff?: import('../../../tests/front/types/api.generated.js').DomainHandoffDetail;
  history?: string;
  invitee?: string;
  pending?: import('../../../tests/front/types/api.generated.js').Apiv3InvitePendingState;
  provider?: string;
  refusals?: import('../../../tests/front/types/api.generated.js').DomainChainRefusal[];
  session_id?: number;
  wake_fail?: import('../../../tests/front/types/api.generated.js').DomainWakeFailDetail;
  zdr?: import('../../../tests/front/types/api.generated.js').DomainZDRDetail;
  approved_by?: number;
  participant?: string;
  machine?: string;
  silent_seconds?: number;
  tool?: string;
  where?: string;
  isolation?: string;
  mode?: string;
  model?: string;
  model_source?: string;
  reasoning?: string;
  role?: string;
  abandoned_auto?: number;
  path?: string;
  reason_code?: string;
  kind?: string;
  repository?: string;
  resets_at?: string;
  sign_in?: boolean;
  target_thread_id?: number;
  creator_agent_id?: number;
  creator_session_id?: number;
  mandate_lifted?: boolean;
  who?: string;
  who_detail?: import('../../../tests/front/types/api.generated.js').DomainLeftWhoDetail;
  human_spoke_at?: string;
  line?: string;
  launch?: boolean;
  outside?: boolean;
  thread_type?: string;
  with?: string[];
  request_id?: number;
  unblocked_questions?: number[];
  remind_at?: string;
  end_reason?: import('../../../tests/front/types/api.generated.js').Apiv3SessionEndReason;
  exited?: boolean;
  left_self?: boolean;
  owner?: string;
  removed?: string;
  team?: string;
  third_party?: boolean;
  new?: string;
  old?: string;
  expires_at?: string;
  secret_id?: number;
  ttl_minutes?: number;
  message_ids?: number[];
  since?: string;
  cadence?: string;
  delivered_to?: number;
  next_fire_at?: string;
  number?: number;
  text?: string;
  what?: import('../../../tests/front/types/api.generated.js').DomainWakeWhat;
  crew_id?: number;
  crew_name?: string;
  seats?: string[] | null;
}

type EventDataOf<K extends keyof import('../../../tests/front/types/api.generated.js').EventDataByName> =
  import('../../../tests/front/types/api.generated.js').EventDataByName[K];

export const detail = <T>(v: T | undefined): Partial<T> => v || {};

export const PROVIDER_LABEL = (provider: string | null | undefined): string => providerName(provider);

export function creditProvider(c: CreditLine): string {
  return c.provider_label || providerName(c.provider);
}

export function creditWindow(c: CreditLine): string {
  if (c.window === 'week') return tp('machines.week');
  return c.window || tp('ev.quota');
}

export function creditWait(c: CreditLine): string {
  return tp(c.client_zdr ? 'ev.client_zdr_waits' : 'ev.waiting_resume');
}

export const zdrSubscription = (z: ZdrLine): string => {
  const sub = z && z.subscription ? String(z.subscription).trim() : '';
  if (sub) {
    const resolved = providerName(sub);
    if (resolved !== sub) return resolved;
  }
  return (z && z.label) || sub;
};
export const zdrSessions = (z: ZdrLine): string => (z.sessions || []).join(', ') || tp('ev.a_session');

export function creditResumption(c: CreditLine): string {
  const when = (c.resets_at ? dateTime(c.resets_at) : '') || c.reset_time || '';
  return when ? tp('ev.resumes', { quand: when }) : '';
}

export function readableName(s: string | null | undefined): string {
  if (s == null) return tp('ev.a_session');
  const raw = String(s).trim();
  if (!raw) return tp('ev.a_session');
  // Extract #code first because roles can contain guillemets.
  const hash = raw.indexOf('#');
  if (hash !== -1 && !raw.slice(hash + 1).includes('@')) {
    const code = raw.slice(hash + 1).trim();
    if (code) return code;
  }
  const roleName = raw.match(/«\s*([^»]+)»\s*$/);
  if (roleName) return roleName[1].trim();
  const atSign = raw.indexOf('@');
  if (atSign === -1) return localizedPublicName(raw);
  const local = raw.slice(0, atSign).trim();
  if (!local) return raw;
  // Handles without hyphens are humans; agent handles carry repo-tool.
  if (!local.includes('-')) return local.charAt(0).toUpperCase() + local.slice(1);
  return local;
}

export const sessionName = (s: string | null | undefined): string => readableName(s);

export const actorName = (d: { actor?: { name?: string | null } | null } | null | undefined): string =>
  (d && d.actor && typeof d.actor.name === 'string' ? d.actor.name : '');

export const payload = (m: ThreadLine | null | undefined): EventPayload =>
  (m && typeof m.event_data === 'object' && m.event_data) || {};

// Agent-supplied `because` text is untrusted; render via textContent.
export function becauseNote(d: { because?: string | null } | null | undefined): string {
  const reason = d && typeof d.because === 'string' ? d.because.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.because_note', { raison: reason }) : '';
}

// Launch chain origin and prior refusals (#1007); omit when absent on legacy lines.
export function chainNote(d: { provider?: string | null; refusals?: unknown } | null | undefined): string {
  const provider = d && typeof d.provider === 'string' ? d.provider.trim() : '';
  const refusals = chainRefusalList(d);
  return provider && refusals ? tp('ev.chain_note', { fournisseur: provider, refus: refusals }) : '';
}

// Entry reason (#943); omit when absent on legacy lines.
export function entryReason(d: { reason?: unknown } | null | undefined): string {
  const raw = d ? d.reason : '';
  const reason = typeof raw === 'string' ? raw.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.entry_reason', { raison: reason }) : '';
}

export function awaitingDelivery(m: { event?: string | null; reactions?: Array<{ emoji?: string | null } | null> | null } | null | undefined): boolean {
  return !!(m && m.event === 'waiting_turn'
    && (m.reactions || []).some((p) => p && p.emoji === '✅'));
}
