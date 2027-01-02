import { tp } from '../i18n/i18n-pure.ts';
import { errorInfo } from '../core/core-pure.ts';
import { chosenModelLabel, regroupModelsByBase } from '../machines/machines-pure.ts';
import { offerModelSubscription } from './agent-address-pure.ts';
import { launchRefusalText } from './spawn-refusal-pure.ts';

import type { Apiv3InviteWarningCode, UiLaunchOfferJSON } from '../../../tests/front/types/api.generated.js';

export type ServedOffer = UiLaunchOfferJSON;
export type ServedRepo = ServedOffer['repository_details'] extends (infer R)[] | null ? R : never;

/** Drops legacy fields never sent by launch routes (#2086). */
export type LaunchOffer = Omit<ServedOffer, 'repository_details'> & { deprecated?: boolean,
  repository_details: ServedRepo[] | null };

export type PickedFolder = {
  path: string;
  to_approve?: boolean;
  repository?: boolean;
};

export type Approval = NonNullable<ReturnType<typeof import('../machines/machines-pure.ts').approvalRequested>>;

export type Draft = {
  id: number;
  machine: string;
  tool: string;
  repo: string;
  folder: PickedFolder | null;
  role: string;
  brief: string;
  model: string;
  modelKey: string | null;
  level: string;
  effort: string;
  effortKey: string | null;
  touched: boolean;
};

export type Line = {
  id: number;
  state: 'existante' | 'poste' | 'nouvelle';
  machine: string;
  tool: string;
  role: string;
  repo?: string;
  folder?: PickedFolder | null;
  brief?: string;
  model?: string;
  modelKey?: string | null;
  level?: string;
  effort?: string;
  effortKey?: string | null;
  title?: string;
  ref?: string;
  c?: CandidateRow;
  error?: string | null;
  approval?: Approval | null;
  pending?: PendingConfirmation | null;
  confirm?: LaunchConfirm | null;
  open?: boolean;
};

export type LaunchConfirm = { key: string } & Record<Confirmation, boolean>;

export type CandidateRow = {
  agent_type?: string | null;
  name?: string;
  handle?: string;
  display_name?: string;
  session_role?: string | null;
  session_code?: string;
  machine?: string;
  repo?: string;
};

export type LaunchBody = Record<string, unknown> & { machine: string, tool: string, repository?: string,
  folder?: string, role: string, brief: string | null };

export type LaunchRequest = {
  participants: string[];
  entries: { line: number, ref: string }[];
  launches: { line: number, body: LaunchBody, resume: Partial<Line> }[];
};

export type ModelGroup = {
  base: string;
  libelle: string;
  defaultId: string;
  defaut?: boolean;
  estAgora?: boolean;
  fiche?: { benchmark?: string, description?: string, cost?: string } | null;
  efforts: { niveau: string, id: string }[];
};

export const fold = (v: unknown) => String(v || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

export const CONFIRMATIONS = {
  exhausted: { code: 'account_exhausted', flag: 'confirm_exhausted', ask: 'cp.exhausted_ask', yes: 'cp.exhausted_launch', cancelled: 'cp.cancelled_exhausted' },
  running: { code: 'launch_chain_running', flag: 'confirm_running', ask: 'cp.chain_ask', yes: 'cp.chain_launch', cancelled: 'cp.cancelled_chain' },
  untested: { code: 'untested_major_version', flag: 'confirm_untested_version', ask: 'cp.untested_ask', yes: 'cp.untested_launch', cancelled: 'cp.cancelled_untested' },
} as const;

export type Confirmation = keyof typeof CONFIRMATIONS;
export type PendingConfirmation = { kind: Confirmation, why: string };

const CONFIRMATION_KINDS = Object.keys(CONFIRMATIONS) as Confirmation[];

export function confirmableRefusal(err: unknown): PendingConfirmation | null {
  const { status, body } = errorInfo(err);
  const kind = status === 409 && body ? CONFIRMATION_KINDS.find((k) => CONFIRMATIONS[k].code === body.error) : undefined;
  if (!kind) return null;
  const why = kind === 'running' ? '' : launchRefusalText(err) || (typeof body?.why === 'string' ? body.why : '');
  return { kind, why };
}

function launchKey(body: LaunchBody): string {
  const rest: Record<string, unknown> = { ...body };
  for (const k of CONFIRMATION_KINDS) delete rest[CONFIRMATIONS[k].flag];
  return JSON.stringify(rest);
}

export type LaunchTally = { refusal: number, toApprove: number, chain: number };

export function appendOutcome(t: LaunchTally): { close: boolean, text: string } {
  if (!t.refusal && !t.toApprove && !t.chain) return { close: true, text: '' };
  if (!t.refusal && !t.toApprove) return { close: false, text: '' };
  if (!t.refusal) {
    return { close: false, text: t.toApprove > 1 ? tp('cp.many_wait', { n: t.toApprove }) : tp('cp.one_waits') };
  }
  return { close: false, text: t.refusal > 1 ? tp('cp.many_refusals', { n: t.refusal }) : tp('cp.one_refusal') };
}

const INVITE_WARNING_KEYS: Record<Apiv3InviteWarningCode, string> = {
  history_withheld: 'cp.warn_history_withheld',
  already_present_without_history: 'cp.warn_already_present_without_history',
  waiting_for_session: 'cp.warn_waiting_for_session',
  non_zdr_in_client_zdr_thread: 'cp.warn_non_zdr_in_client_zdr',
  non_zdr_in_client_zdr_thread_with_history: 'cp.warn_non_zdr_in_client_zdr_history',
  client_zdr_in_non_zdr_thread: 'cp.warn_client_zdr_in_non_zdr',
};

export type InviteWarningReply = {
  warning?: string | null;
  warning_codes?: readonly (Apiv3InviteWarningCode | string)[] | null;
  pending_invitation?: boolean;
};

export function inviteWarningText(answer: InviteWarningReply | null | undefined): string {
  if (!answer) return '';
  const codes = Array.isArray(answer.warning_codes) ? answer.warning_codes : [];
  if (codes.length) {
    const shown = answer.pending_invitation ? codes.filter((code) => code !== 'waiting_for_session') : codes;
    if (!shown.length) return '';
    const texts: string[] = [];
    for (const code of shown) {
      if (!Object.hasOwn(INVITE_WARNING_KEYS, code)) return answer.warning || texts.join(' ');
      texts.push(tp(INVITE_WARNING_KEYS[code as Apiv3InviteWarningCode]));
    }
    return texts.join(' ');
  }
  return answer.warning && !answer.pending_invitation ? answer.warning : '';
}

export function grantConfirm(current: LaunchConfirm | null, body: LaunchBody,
  grant: Partial<Record<Confirmation, boolean>>): LaunchConfirm {
  const key = launchKey(body);
  const kept = current && current.key === key ? current : null;
  const out = { key } as LaunchConfirm;
  for (const k of CONFIRMATION_KINDS) out[k] = !!kept?.[k] || !!grant[k];
  return out;
}

export function withConfirms(body: LaunchBody, confirm: LaunchConfirm | null): LaunchBody {
  if (!confirm || confirm.key !== launchKey(body)) return body;
  const out: LaunchBody = { ...body };
  for (const k of CONFIRMATION_KINDS) if (confirm[k]) out[CONFIRMATIONS[k].flag] = true;
  return out;
}

export function launchRequest(list: Line[], { launchBody, autoRole }: { launchBody: (l: Line) => LaunchBody, autoRole: (l: Line) => string }): LaunchRequest {
  const out: LaunchRequest = { participants: [], entries: [], launches: [] };
  for (const l of list) {
    if (l.state === 'nouvelle') {
      const role = autoRole(l);
      out.launches.push({
        line: l.id,
        body: launchBody(l),
        resume: {
          state: 'nouvelle', machine: l.machine, tool: l.tool, repo: l.repo,
          folder: l.folder, role, brief: l.brief, model: l.model,
          modelKey: l.modelKey, level: l.level, effort: l.effort, effortKey: l.effortKey,
          pending: l.pending || null, confirm: l.confirm || null,
        },
      });
      continue;
    }
    const ref = (l.ref as string); // only a new session has no reference
    out.participants.push(ref);
    out.entries.push({ line: l.id, ref });
  }
  return out;
}

export type ModelOption = {
  id: string;
  libelle: string;
  subtitle: string | null;
  defaut?: boolean;
  title: string;
};

export function modelOptions(offer: Partial<LaunchOffer>, catalog: { id: string }[], query: string): { lines: ModelOption[], reste: number, total: number } {
  const req = fold(query || '').trim();
  const multiAcc = (offer.accounts || []).length > 1;
  const groups = ((regroupModelsByBase(catalog)) as ModelGroup[]);
  const filters = req
    ? groups.filter((g) => [g.libelle, g.base, g.defaultId, multiAcc ? offerModelSubscription(offer, g.defaultId) : '',
      g.fiche && g.fiche.benchmark, g.fiche && g.fiche.description, g.fiche && g.fiche.cost]
      .some((v) => v && fold(v).includes(req)))
    : groups;
  const out: ModelOption[] = req ? [] : [{
    id: '', libelle: chosenModelLabel(catalog, ''), subtitle: null, defaut: true,
    title: tp('cp.tool_default_model'),
  }];
  for (const g of filters.slice(0, 14)) {
    const f = g.fiche;
    const sub = multiAcc ? offerModelSubscription(offer, g.defaultId) : '';
    const subPart = sub ? ` · ${sub}` : '';
    const rep = f && f.benchmark ? ` · ${f.benchmark}` : '';
    const cost = f && f.cost ? ` · ${f.cost}` : '';
    const suffix = g.estAgora ? tp('cp.default_agora') : g.defaut ? tp('cp.default_tool') : '';
    const nbEff = g.efforts.length ? ` (${g.efforts.map((e) => e.niveau).join('/')})` : '';
    out.push({
      id: g.defaultId,
      defaut: g.defaut || g.estAgora,
      title: f && f.description ? `${g.defaultId} — ${f.description}` : g.defaultId,
      libelle: `${g.libelle}${subPart}${rep}${cost}${nbEff}${suffix}`,
      subtitle: f && f.description ? f.description : null,
    });
  }
  return { lines: out, reste: Math.max(0, filters.length - 14), total: filters.length };
}
