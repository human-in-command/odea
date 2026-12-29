import { tn, tp } from '../i18n/i18n-pure.ts';
import { toolDisplayName } from '../core/tools.ts';

export type TeamNode = import('../../../tests/front/types/api.generated.js').Apiv3ThreadLaunchNode;
export type TeamLaunches = import('../../../tests/front/types/api.generated.js').Apiv3ThreadLaunches;

export type DelegatedRow = {
  sessionId: number;
  name: string;
  tool: string;
  busy: boolean;
  stateLabel: string;
  workThread: {id: number, subject: string} | null;
};

export type DelegationLine = {rows: DelegatedRow[], tails: string[]};

const BUSY = 'busy';

export function delegationStateLabel(state: string, hibernated: boolean): string {
  if (state === BUSY) return tp('dlg.working');
  if (hibernated) return tp('dlg.hibernated');
  switch (state) {
    case 'listening':
    case 'interface': return tp('core.st_ecoute');
    case 'unreachable': return tp('core.st_injoignable');
    case 'will_not_answer': return tp('core.st_sans_reponse');
    case 'hibernated': return tp('dlg.hibernated');
    default: return tp('dlg.idle');
  }
}

function namedSessions(nodes: TeamNode[] | null | undefined, out: Map<number, TeamNode>): Map<number, TeamNode> {
  for (const node of nodes || []) {
    if (!out.has(node.session_id)) out.set(node.session_id, node);
    namedSessions(node.children, out);
  }
  return out;
}

function toRow(node: TeamNode): DelegatedRow {
  return {
    sessionId: node.session_id,
    name: node.role || node.code,
    tool: toolDisplayName(node.tool),
    busy: node.state === BUSY,
    stateLabel: delegationStateLabel(node.state, node.hibernated),
    workThread: node.work_thread ? { id: node.work_thread.thread_id, subject: node.work_thread.subject } : null,
  };
}

export function delegationLine(team: TeamLaunches | null | undefined): DelegationLine | null {
  if (!team) return null;
  const ended = team.ended || 0;
  const hidden = team.hidden || 0;
  const omitted = team.omitted || 0;
  const nodes = [...namedSessions(team.sessions, new Map()).values()]
    .sort((a, b) => a.session_id - b.session_id);
  if (nodes.length === 0 && hidden === 0) return null;
  const rows = nodes.map(toRow).sort((a, b) => Number(b.busy) - Number(a.busy));
  const tails: string[] = [];
  if (ended > 0) tails.push(tn('dlg.finished', ended));
  if (hidden > 0) tails.push(tn('dlg.hidden', hidden));
  if (omitted > 0) tails.push(tp('dlg.more', { n: omitted }));
  return { rows, tails };
}

export function delegationSig(line: DelegationLine | null): string {
  return line ? JSON.stringify(line) : '';
}
