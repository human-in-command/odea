import { api, clear, errorBox, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { projectCommandGroups, visibleText } from './machines-commands-pure.ts';
import type { ProjectCommandGroup } from './machines-commands-pure.ts';
import type { MachinesProjectCommandsJSON } from '../../../tests/front/types/api.generated.js';

type MachineId = string | number;

const known: Map<MachineId, ProjectCommandGroup[]> = new Map();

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

function groupRow(machineId: MachineId, group: ProjectCommandGroup, redraw: (error?: unknown) => Promise<void>): HTMLElement {
  const approve = group.canApprove;
  const label = tp(approve ? 'machines.commands_approve' : 'machines.commands_withdraw');
  const button = h('button', { class: 'btn small', type: 'button', text: label,
    'aria-label': `${label} · ${visibleText(group.folder)}`,
    dataset: { key: `commands|${machineId}|${group.key}` } }) as HTMLButtonElement;
  button.addEventListener('click', async () => {
    button.disabled = true;
    try {
      await api('POST', `/api/v3/ui/machines/project-commands/${approve ? 'approve' : 'withdraw'}`,
        { machine_id: machineId, folder: group.folder, fingerprint: group.fingerprint });
      await redraw();
    } catch (caught) {
      await redraw(caught);
    }
  });
  return h('div', { class: 'ml-sub-row' },
    h('div', { class: 'ml-sub-main' },
      h('strong', { class: 'mono mcp-command', text: visibleText(group.project) }),
      h('span', { class: 'ml-chip-state', text: tp(group.stateKey) })),
    h('div', { class: 'ml-sub-right mcp-actions' }, button),
    h('div', { class: 'mcp-detail' },
      group.folders.map((folder) => h('span', { class: 'mono ml-muted mcp-command', text: visibleText(folder) })),
      commandList(group)));
}

export function projectCommandsBlock(machine: {id: MachineId, mine?: boolean}): HTMLElement | null {
  if (!machine.mine) return null;
  const el = h('div', { class: 'ml-roots-block', hidden: true });
  const paint = (groups: ProjectCommandGroup[], error?: unknown) => {
    clear(el);
    el.hidden = !groups.length && !error;
    if (el.hidden) return;
    el.append(
      h('h3', { class: 'ml-sub-heading', text: tp('machines.commands_title') }),
      h('p', { class: 'ml-muted', text: tp('machines.commands_help') }),
      h('div', { class: 'ml-sub-list' }, groups.map((group) => groupRow(machine.id, group, refresh))));
    if (error) el.append(errorBox(error as Parameters<typeof errorBox>[0]));
  };
  const refresh = async (error?: unknown) => {
    const shown = known.get(machine.id);
    try {
      const groups = await load(machine.id);
      if (error || JSON.stringify(groups) !== JSON.stringify(shown) || !el.firstChild) paint(groups, error);
    } catch (caught) {
      paint(known.get(machine.id) || [], error || caught);
    }
  };
  paint(known.get(machine.id) || []);
  void refresh();
  return el;
}
