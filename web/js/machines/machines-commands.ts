import { api, clear, errorBox, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { awaitsDecision, projectCommandGroups, refusedRowKey, visibleText } from './machines-commands-pure.ts';
import type { ProjectCommandGroup } from './machines-commands-pure.ts';
import type { MachinesProjectCommandsJSON } from '../../../tests/front/types/api.generated.js';

type MachineId = string | number;

type Refused = { project: string; folder: string; error: unknown };

const known: Map<MachineId, ProjectCommandGroup[]> = new Map();
const refusals: Map<MachineId, Refused> = new Map();

async function load(machineId: MachineId): Promise<ProjectCommandGroup[]> {
  const answer = await api('GET', `/api/v3/ui/machines/${machineId}/project-commands`) as MachinesProjectCommandsJSON;
  const groups = projectCommandGroups(answer.projects);
  known.set(machineId, groups);
  return groups;
}

function commandList(group: ProjectCommandGroup): HTMLElement {
  return h('dl', { class: 'mcp-commands' }, group.commands.flatMap((one) => [
    h('dt', { class: 'mono', text: visibleText(one.server) }),
    h('dd', null,
      h('code', { class: 'mono mcp-command', text: visibleText(one.command) }),
      h('span', { class: 'mono ml-muted mcp-command', text: visibleText(one.url) })),
  ]));
}

function refusalBox(error: unknown): Node {
  return errorBox(error as Parameters<typeof errorBox>[0]);
}

function groupRow(machineId: MachineId, group: ProjectCommandGroup, redraw: () => Promise<unknown>,
  refused: unknown): HTMLElement {
  const approve = group.canApprove;
  const label = tp(approve ? 'machines.commands_approve' : 'machines.commands_withdraw');
  const button = h('button', { class: 'btn small', type: 'button', text: label,
    'aria-label': `${label} · ${visibleText(group.shownFolder || group.project)}`,
    dataset: { key: `commands|${machineId}|${group.key}` } }) as HTMLButtonElement;
  button.addEventListener('click', async () => {
    button.disabled = true;
    refusals.delete(machineId);
    try {
      await api('POST', `/api/v3/ui/machines/project-commands/${approve ? 'approve' : 'withdraw'}`,
        { machine_id: machineId, folder: group.folder, fingerprint: group.fingerprint });
    } catch (caught) {
      refusals.set(machineId, { project: group.project, folder: group.folder, error: caught });
    }
    await redraw();
  });
  return h('div', { class: 'ml-sub-row' },
    h('div', { class: 'ml-sub-main' },
      h('strong', { class: 'mono mcp-command', text: visibleText(group.project) }),
      h('span', { class: 'ml-chip-state', text: tp(group.stateKey) })),
    h('div', { class: 'ml-sub-right mcp-actions' }, button),
    h('div', { class: 'mcp-detail' },
      group.shownFolder ? h('span', { class: 'mono ml-muted mcp-command', text: visibleText(group.shownFolder) }) : null,
      refused ? refusalBox(refused) : null,
      commandList(group)));
}

export function projectCommandsBlock(machine: {id: MachineId, mine?: boolean}, reload: () => unknown,
  approvedOnly: boolean = false): HTMLElement | null {
  if (!machine.mine) return null;
  const el = h('div', { class: 'ml-roots-block', hidden: true });
  const paint = (all: ProjectCommandGroup[], unread?: unknown) => {
    const groups = approvedOnly ? all.filter((group) => group.canWithdraw) : all;
    const refused = refusals.get(machine.id);
    const row = refused ? refusedRowKey(groups, refused) : null;
    const above = unread || (refused && !row ? refused.error : null);
    const waiting = awaitsDecision(groups);
    clear(el);
    el.hidden = !groups.length && !above;
    if (el.hidden) return;
    el.append(
      h('h3', { class: 'ml-sub-heading', text: tp(waiting ? 'machines.commands_title_waiting' : 'machines.commands_title') }),
      h('p', { class: 'ml-muted', text: tp('machines.commands_help') }));
    if (above) el.append(refusalBox(above));
    el.append(h('div', { class: 'ml-sub-list' }, groups.map((group) =>
      groupRow(machine.id, group, decided, group.key === row ? refused?.error : null))));
    const parent = el.parentElement;
    if (parent && waiting && parent.firstElementChild !== el) parent.prepend(el);
    if (parent && !waiting && parent.lastElementChild !== el) parent.append(el);
  };
  const refresh = async (redraw: boolean) => {
    const shown = known.get(machine.id);
    try {
      const groups = await load(machine.id);
      if (redraw || JSON.stringify(groups) !== JSON.stringify(shown) || !el.firstChild) paint(groups);
    } catch (caught) {
      paint(known.get(machine.id) || [], caught);
    }
  };
  const decided = async () => {
    await refresh(true);
    await reload();
  };
  paint(known.get(machine.id) || []);
  void refresh(false);
  return el;
}

function commandDecision(machineId: MachineId, machine: string, group: ProjectCommandGroup, refused: unknown,
  decided: () => Promise<unknown>): HTMLElement {
  const label = tp('machines.commands_approve');
  const button = h('button', { class: 'btn small primary', type: 'button', text: label,
    'aria-label': `${label} · ${visibleText(group.shownFolder || group.project)} · ${machine}`,
    dataset: { key: `commands|${machineId}|${group.key}` } }) as HTMLButtonElement;
  button.addEventListener('click', async () => {
    button.disabled = true;
    refusals.delete(machineId);
    try {
      await api('POST', '/api/v3/ui/machines/project-commands/approve',
        { machine_id: machineId, folder: group.folder, fingerprint: group.fingerprint });
    } catch (caught) {
      refusals.set(machineId, { project: group.project, folder: group.folder, error: caught });
    }
    await decided();
  });
  return h('div', { class: 'mcard-decision mcard-command' },
    h('div', { class: 'mcard-decision-what' },
      h('span', { class: 'ml-kind-tag', text: tp('machines.kind_short_command') }),
      h('b', { class: 'mcp-command', text: visibleText(group.project) }),
      group.shownFolder ? h('span', { class: 'mono ml-muted mcp-command', text: visibleText(group.shownFolder) }) : null,
      h('span', { class: 'ml-muted', text: tp('machines.commands_wants') })),
    h('div', { class: 'ml-pend-actions' }, button),
    group.commands.map((one) => h('code', { class: 'mono mcp-command mcard-code',
      text: visibleText(one.command || one.url) })),
    refused ? refusalBox(refused) : null);
}

export function commandDecisions(machine: { id: MachineId, name?: string | null }, reload: () => unknown): HTMLElement {
  const el = h('div', { class: 'mcard-commands' });
  const paint = (groups: ProjectCommandGroup[], unread?: unknown) => {
    const refused = refusals.get(machine.id);
    const row = refused ? refusedRowKey(groups, refused) : null;
    const above = unread || (refused && !row ? refused.error : null);
    clear(el);
    if (above) el.append(refusalBox(above));
    el.append(...groups.filter((group) => group.canApprove).map((group) =>
      commandDecision(machine.id, machine.name || '', group, group.key === row ? refused?.error : null, decided)));
  };
  const refresh = async () => {
    try {
      paint(await load(machine.id));
    } catch (caught) {
      paint(known.get(machine.id) || [], caught);
    }
  };
  const decided = async () => {
    await refresh();
    await reload();
  };
  paint(known.get(machine.id) || []);
  void refresh();
  return el;
}
