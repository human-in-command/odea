import type { MachinesProjectCommandSetJSON } from '../../../tests/front/types/api.generated.js';

export type ProjectCommandGroup = {
  key: string; project: string; folder: string; folders: string[]; fingerprint: string; stateKey: string;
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
    if (known) {
      known.folders.push(row.folder);
      continue;
    }
    groups.set(key, {
      key, project: row.project, folder: row.folder, folders: [row.folder], fingerprint: row.fingerprint,
      stateKey: `machines.commands_state_${row.state}`,
      canApprove: row.state !== 'approved', canWithdraw: row.state === 'approved', commands,
    });
  }
  return [...groups.values()].sort((left, right) =>
    Number(left.canWithdraw) - Number(right.canWithdraw) || left.project.localeCompare(right.project));
}
