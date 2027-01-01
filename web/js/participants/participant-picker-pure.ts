import { tp } from '../i18n/i18n-pure.ts';
import { errorInfo } from '../core/core-pure.ts';
import { chosenModelLabel, regroupModelsByBase } from '../machines/machines-pure.ts';
import { offerModelSubscription } from './agent-address-pure.ts';
import { launchRefusalText } from './spawn-refusal-pure.ts';

export type ServedOffer = import('../../../tests/front/types/api.generated.js').UiLaunchOfferJSON;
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
  exhausted?: string | null;
  chainRunning?: boolean;
  confirm?: LaunchConfirm | null;
  open?: boolean;
};

export type LaunchConfirm = { key: string, exhausted: boolean, running: boolean };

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

export function exhaustedRefusal(err: unknown): { why: string } | null {
  const { status, body } = errorInfo(err);
  if (status !== 409 || !body || body.error !== 'account_exhausted') return null;
  return { why: launchRefusalText(err) || (typeof body.why === 'string' ? body.why : '') };
}

export function chainRunningRefusal(err: unknown): boolean {
  const { status, body } = errorInfo(err);
  return status === 409 && !!body && body.error === 'launch_chain_running';
}

function launchKey(body: LaunchBody): string {
  const rest: Record<string, unknown> = { ...body };
  delete rest.confirm_exhausted;
  delete rest.confirm_running;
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

export function grantConfirm(current: LaunchConfirm | null, body: LaunchBody,
  grant: { exhausted?: boolean, running?: boolean }): LaunchConfirm {
  const key = launchKey(body);
  const kept = current && current.key === key ? current : { key, exhausted: false, running: false };
  return { key, exhausted: kept.exhausted || !!grant.exhausted, running: kept.running || !!grant.running };
}

export function withConfirms(body: LaunchBody, confirm: LaunchConfirm | null): LaunchBody {
  if (!confirm || confirm.key !== launchKey(body)) return body;
  return {
    ...body,
    ...(confirm.exhausted ? { confirm_exhausted: true } : {}),
    ...(confirm.running ? { confirm_running: true } : {}),
  };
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
          exhausted: l.exhausted || null, chainRunning: !!l.chainRunning, confirm: l.confirm || null,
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
