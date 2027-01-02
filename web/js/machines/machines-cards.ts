import { h, toolName } from '../core/core.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { machineSessionsPath } from '../sessions/sessions-pure.ts';
import { reconnectButton } from './machine-connect.ts';
import { launchConsentBlock } from './launch-consent.ts';
import { APPROVE_ALL_FROM, cardWeight, toggledRight, elsewhereRight, emphasisParts, launchRight, lingerInactive,
  newProjectsRight, openedPath, orderedTools, SESSION_ROWS, splitColumns, updateOf, workOf } from './machines-cards-pure.ts';
import type { ActivityMark, Bar, CardHost, ProjectRow, Right, SessionRow, Work } from './machines-cards-pure.ts';
import { commandDecisions } from './machines-commands.ts';
import { launchesElsewhere, toolStates, unreadAt } from './machines-view-pure.ts';
import { toolsInOrder } from './machines-pure.ts';
import { toolIcon } from './tool-icons.ts';
import { unreadLine } from './machines-inventory.ts';
import type { ToolIn } from './machines-inventory-types.ts';
import { bulkErrorBanner, createRowCells } from './machines-cells-pending.ts';
import { machineState, message, pendingItemLabel, working } from './machines-cells-parts.ts';
import type { BoardColumn, CellsContext, PendingDecisionItem, ScreenModel } from './machines-cells-parts.ts';
import { createRightsPanels, forgetOrder } from './machines-rights.ts';
import type { RightKind } from './machines-rights.ts';

export type Card = { column: BoardColumn, items: PendingDecisionItem[], consents: ToolIn[], decisions: number };

export type CardsContext = CellsContext & { marks: () => ReadonlyMap<number, ActivityMark> | null };

const NO_PROJECT = (): string => tp('machines.card_no_project');
const TOOL_MARKS = 4;

export function cardsOf(columns: BoardColumn[], m: ScreenModel, items: PendingDecisionItem[]): Card[] {
  return columns.map((column) => {
    const own = items.filter((item) => item.kind !== 'enrollment' && String(item.machineId) === String(column.id));
    const consents = column.mine ? installs(column.host).filter(asksConsent) : [];
    const directory = (m.machines || []).find((machine) => String(machine.id) === String(column.id));
    const commands = (directory && (directory as { pending_project_commands?: number }).pending_project_commands) || 0;
    return { column, items: own, consents, decisions: own.length + consents.length + commands };
  });
}

const installs = (host: BoardColumn['host']): ToolIn[] => (host && host.installations) || [];

const asksConsent = (install: ToolIn): boolean => !!install.launch_consent && install.launch_consent.state === 'required'
  && !['excluded', 'absent', 'removed'].includes(install.state || '');

function toolOrderOf(host: BoardColumn['host']): string[] {
  return host ? toolsInOrder(host.installations, host.inventory && host.inventory.tools, []) : [];
}

const inUse = (host: BoardColumn['host']): string[] => {
  const used = toolStates(host).filter((entry) => !['excluded', 'detected', 'absent', 'removed'].includes(entry.state))
    .map((entry) => entry.tool);
  return orderedTools(used, toolOrderOf(host));
};

function mark(tool: string): Element {
  const icon = toolIcon(tool);
  icon.removeAttribute('aria-hidden');
  icon.setAttribute('role', 'img');
  icon.setAttribute('aria-label', toolName(tool));
  return icon;
}

function bar(value: Bar, known: boolean, extra: string = ''): HTMLElement {
  return h('span', { class: `mcard-bar${value.joined ? ' joined' : ''}${known ? '' : ' unknown'}${extra}`, 'aria-hidden': 'true' },
    value.segments.map((segment) => {
      const part = h('i', { class: segment.state });
      part.style.flexGrow = String(segment.grow);
      return part;
    }));
}

function sessionLine(row: SessionRow): HTMLElement {
  return h('div', { class: `mcard-session${row.working ? '' : ' resting'}` },
    h('span', { class: 'mcard-mark' }, mark(row.tool)),
    h('span', { class: 'mcard-who' },
      h('span', { class: 'mcard-title', text: row.title }),
      h('span', { class: 'mcard-sub', text: row.project || NO_PROJECT() })),
    h('span', { class: 'mcard-since', text: row.working ? row.since || '' : tp('machines.resting') }));
}

function projectLine(row: ProjectRow, order: string[]): HTMLElement {
  const name = row.others ? tn('machines.card_other_projects', row.others) : row.name || NO_PROJECT();
  return h('div', { class: 'mcard-session mcard-group' },
    bar({ joined: true, segments: [{ state: 'on', grow: row.working }, { state: 'off', grow: row.resting }] }, true, ' mcard-share'),
    h('span', { class: 'mcard-who' },
      h('span', { class: 'mcard-title', text: name }),
      h('span', { class: 'mcard-sub', text: tp('machines.card_project_load', { working: row.working, resting: row.resting }) })),
    h('span', { class: 'mcard-marks' }, orderedTools(row.tools, order).slice(0, TOOL_MARKS).map(mark)));
}

function workBlockOf(column: BoardColumn, work: Work, order: string[]): HTMLElement | null {
  if (column.health === 'away' || column.health === 'cut') return null;
  if (unreadAt('sessions', column.unread)) return unreadLine('sessions');
  if (!work.total) return null;
  return h('div', { class: 'mcard-work' }, work.sessions.map(sessionLine), work.projects.map((row) => projectLine(row, order)));
}

function foot(column: BoardColumn): HTMLElement {
  const tools = inUse(column.host);
  const update = updateOf(installs(column.host));
  return h('div', { class: 'mcard-foot' },
    unreadAt('tools', column.unread) ? unreadLine('tools') : h('span', { class: 'mcard-marks' }, tools.map(mark)),
    lingerInactive(column.host) ? h('span', { class: 'mcard-linger', text: tp('machines.card_linger_off') }) : null,
    update ? h('span', { class: 'mcard-update', text: tp('machines.card_update', { tool: toolName(update.tool), version: update.version }) }) : null,
    h('a', { class: 'mcard-open', href: openedPath(column.id), text: `${tp('machines.card_open')} ›`,
      'aria-label': tp('machines.card_open_aria', { machine: column.name }), dataset: { key: `row|${column.id}` } }));
}

export function headState(column: BoardColumn, work: Work): HTMLElement {
  if (column.health !== 'live' || unreadAt('sessions', column.unread)) return machineState(column);
  return h('span', { class: 'ml-state live', text: work.working ? tn('machines.working', work.working) : tp('machines.resting') });
}

export function createCardCells(ctx: CardsContext) {
  const { rightPanel } = createRightsPanels(ctx);
  const { pendingChoice, runBulkApprove } = createRowCells(ctx);

  function decisionRow(item: PendingDecisionItem, m: ScreenModel): HTMLElement {
    const msg = message();
    return h('div', { class: 'mcard-decision' },
      h('div', { class: 'mcard-decision-what' }, ...pendingItemLabel({ ...item, tools: [] }, m.claimed)),
      pendingChoice(item, msg),
      msg);
  }

  function decisionsBlock(card: Card, m: ScreenModel): HTMLElement | null {
    if (!card.decisions) return null;
    const column = card.column;
    const group = ctx.getPendingGroups().find((one) => one.key === String(column.id));
    const msg = message();
    const box = h('div', { class: 'mcard-decisions' });
    const kept = column.health === 'away' ? h('p', { class: 'ml-muted mcard-kept', text: tp('machines.card_answer_kept') }) : null;
    const all = group && group.safeItems.length >= APPROVE_ALL_FROM ? h('div', { class: 'mcard-approve-all' },
      h('button', { class: 'btn small primary', type: 'button',
        text: tp('machines.approve_all_n', { n: group.safeItems.length }),
        'aria-label': tp('machines.approve_all_aria', { n: group.safeItems.length, machine: column.name }),
        dataset: { key: `pending-bulk|${group.key}` }, onclick: () => runBulkApprove(group, box, msg) })) : null;
    const waiting = (m.machines || []).some((machine) => String(machine.id) === String(column.id)
      && ((machine as { pending_project_commands?: number }).pending_project_commands || 0) > 0);
    box.append(...[
      kept,
      all,
      group ? bulkErrorBanner(ctx, group, ctx.getBulkError(group.key)) : null,
      msg,
      ...card.items.map((item) => decisionRow(item, m)),
      ...card.consents.map((tool) => h('div', { class: 'mcard-decision mcard-consent' },
        h('b', { text: toolName(String(tool.tool)) }),
        launchConsentBlock({ machineId: column.id, machine: column.name || '', toolId: String(tool.tool), tool: toolName(String(tool.tool)),
          kind: tool.launch_consent?.kind || '', request: tool.consent_request, mine: column.mine }, ctx.reload))),
      waiting ? commandDecisions({ id: column.id, name: column.name }, ctx.reload) : null,
    ].filter((node): node is HTMLElement => !!node));
    return box;
  }

  function toggleRight(column: BoardColumn, kind: RightKind): void {
    forgetOrder(column.id);
    ctx.show({ openRights: toggledRight(ctx.getView().openRights, column.id, kind) });
  }

  function rightRow(column: BoardColumn, right: Right, kind: RightKind, fixed: boolean, m: ScreenModel): HTMLElement {
    const text = right.count === null ? tp(right.key, right.vars) : tn(right.key, right.count, right.vars);
    const open = fixed || ctx.getView().openRights[String(column.id)] === kind;
    const content = [bar(right.bar, right.known),
      h('span', { class: 'mcard-sentence' }, emphasisParts(text).map((part) => (part.strong ? h('b', { text: part.text }) : part.text)))];
    const head = fixed ? h('div', { class: 'mcard-right fixed' }, content)
      : h('button', { class: 'mcard-right', type: 'button', 'aria-expanded': String(open), 'aria-controls': `mcard-in-${column.id}-${kind}`,
        'aria-label': `${text.replaceAll('**', '')} · ${column.name}`, dataset: { key: `right|${column.id}|${kind}` },
        onclick: () => toggleRight(column, kind) },
        content, h('span', { class: 'mcard-go', 'aria-hidden': 'true', text: open ? '⌄' : '›' }));
    return h('div', { class: `mcard-rg${open ? ' open' : ''}` }, head, open ? rightPanel(column, kind, m) : null);
  }

  function rightsBlock(column: BoardColumn, m: ScreenModel, fixed: boolean = false): HTMLElement | null {
    const host = column.host;
    if (!host) return null;
    const served = host as CardHost;
    const elsewhere = elsewhereRight(launchesElsewhere(host, m.machines));
    return h('div', { class: `mcard-rights${fixed ? ' all' : ''}` },
      rightRow(column, launchRight(served), 'launch', fixed, m),
      elsewhere ? rightRow(column, elsewhere, 'elsewhere', fixed, m) : null,
      rightRow(column, newProjectsRight(served), 'new', fixed, m));
  }

  function workOfCard(column: BoardColumn): Work {
    const sessions = ((column.host && column.host.sessions) || []) as (Parameters<typeof working>[0] & object)[];
    return workOf(sessions.map((session) => ({ ...session, atWork: working(session) })), ctx.marks());
  }

  const workBlock = (column: BoardColumn, work: Work): HTMLElement | null => workBlockOf(column, work, toolOrderOf(column.host));

  function machineCard(card: Card, m: ScreenModel): HTMLElement {
    const column = card.column;
    const work = workOfCard(column);
    const away = column.health !== 'live' && column.health !== 'unread';
    return h('article', { class: `mcard-card ${column.health}${away ? ' off' : ''}${card.decisions && !away ? ' waits' : ''}`,
      dataset: { machine: column.name || '' }, 'aria-label': column.name },
      h('div', { class: 'mcard-head' },
        h('span', { class: `ml-dot ${column.health}`, 'aria-hidden': 'true' }),
        h('h2', { text: column.name || '' }),
        column.owner ? h('span', { class: 'ml-owner', text: tp('machines.owned_by', { owner: column.owner }) }) : null,
        headState(column, work),
        work.total > SESSION_ROWS && !away ? h('a', { class: 'mcard-sessions', href: machineSessionsPath(column.name || ''),
          text: `${tn('machines.count_sessions', work.total)} ›` }) : null,
        h('span', { class: 'mcard-push' },
          card.decisions ? h('span', { class: 'ml-gold-pill', text: tn('machines.to_decide', card.decisions) }) : null,
          column.health === 'cut' && column.host ? reconnectButton(column.host, ctx.connectView) : null)),
      workBlock(column, work),
      decisionsBlock(card, m),
      rightsBlock(column, m),
      foot(column));
  }

  function machineColumns(cards: Card[], phone: boolean, draw: (card: Card) => HTMLElement): HTMLElement {
    const columns = phone ? [cards] : splitColumns(cards, (card) => {
      const total = (card.column.host && card.column.host.sessions || []).length;
      const away = card.column.health !== 'live' && card.column.health !== 'unread';
      return cardWeight(away ? 0 : Math.min(total, SESSION_ROWS), card.decisions);
    });
    return h('div', { class: 'mcard-columns' }, columns.map((list) => h('div', { class: 'mcard-column' }, list.map(draw))));
  }

  return { machineCard, machineColumns, workOfCard, workBlock, decisionsBlock, rightsBlock };
}
