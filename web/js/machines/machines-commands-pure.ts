import type { MachinesProjectCommandSetJSON } from '../../../tests/front/types/api.generated.js';

export type ProjectCommandGroup = {
  key: string; project: string; folder: string; shownFolder: string; fingerprint: string; stateKey: string;
  canApprove: boolean; canWithdraw: boolean; commands: { server: string; command: string; url: string }[];
};

const HIDDEN = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]|(?! )\p{Zs}/gu;

export function visibleText(raw: unknown): string {
  return String(raw ?? '').replace(HIDDEN,
    (char) => `\\u{${(char.codePointAt(0) as number).toString(16).toUpperCase().padStart(4, '0')}}`);
}

export function projectCommandGroups(rows: MachinesProjectCommandSetJSON[] | null | undefined): ProjectCommandGroup[] {
  const groups = new Map<string, ProjectCommandGroup>();
  for (const row of rows || []) {
    const commands = row.commands || [];
    if (!commands.length) continue;
    const key = JSON.stringify([row.project, row.fingerprint, row.state]);
    const known = groups.get(key);
    if (known && row.folder !== row.project) continue;
    groups.set(key, {
      key, project: row.project, folder: row.folder, shownFolder: row.folder === row.project ? '' : row.folder, fingerprint: row.fingerprint,
      stateKey: `machines.commands_state_${row.state}`,
      canApprove: row.state !== 'approved', canWithdraw: row.state === 'approved', commands,
    });
  }
  return [...groups.values()].sort((left, right) =>
    Number(left.canWithdraw) - Number(right.canWithdraw) || left.project.localeCompare(right.project));
}

export function withCommandDecisions(counts: Map<string | number, number>,
  machines: { id?: string | number; pending_project_commands?: number }[] | null | undefined): Map<string | number, number> {
  const total = new Map(counts);
  for (const machine of machines || []) {
    const waiting = machine.pending_project_commands || 0;
    if (waiting && machine.id !== undefined) total.set(machine.id, (total.get(machine.id) || 0) + waiting);
  }
  return total;
}

export function refusedRowKey(groups: ProjectCommandGroup[], refused: { project: string; folder: string }): string | null {
  const same = groups.filter((group) => group.project === refused.project);
  const row = same.find((group) => group.folder === refused.folder) || same[0];
  return row ? row.key : null;
}

export function awaitsDecision(groups: ProjectCommandGroup[]): boolean {
  return groups.some((group) => group.canApprove);
}

export function commandsWaiting(machines: { id?: string | number; pending_project_commands?: number }[] | null | undefined,
  machineId: string | number): boolean {
  const machine = (machines || []).find((item) => item.id !== undefined && String(item.id) === String(machineId));
  return !!machine && (machine.pending_project_commands || 0) > 0;
}

const TAB_OF_KIND: Record<string, string> = { tool: 'tools', root: 'rights', repository: 'projects' };

export function firstDecisionTab(commandsWaiting: boolean, kinds: string[]): string {
  if (commandsWaiting) return 'tools';
  return kinds.map((kind) => TAB_OF_KIND[kind]).find((tab) => !!tab) || 'tools';
}
