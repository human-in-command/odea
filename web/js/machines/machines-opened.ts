import { copyText, h } from '../core/core.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { machineSessionsPath } from '../sessions/sessions-pure.ts';
import { reconnectButton } from './machine-connect.ts';
import { machineAdmin } from '../admin/admin.ts';
import { machineLentSummaryLine } from '../core/layouts.ts';
import { unreadAt } from './machines-view-pure.ts';
import { accountsLines, connectorFacts, groupInv, lineSystem, machineFlow, rootBlocks, scopeFacts, tagConnector,
  unreadLine } from './machines-inventory.ts';
import type { AccountIn } from './machines-inventory.ts';
import { createDrawerCells } from './machines-cells-drawer.ts';
import { createCardCells, headState } from './machines-cards.ts';
import type { Card, CardsContext } from './machines-cards.ts';
import { LINGER_ENABLE_COMMAND, lingerInactive, SESSION_ROWS } from './machines-cards-pure.ts';
import type { ScreenModel } from './machines-cells-parts.ts';

const section = (title: string, ...content: unknown[]): HTMLElement => h('section', { class: 'mcard-part' },
  h('h2', { class: 'ml-sub-heading', text: title }), content);

const fact = (label: string, value: unknown): HTMLElement | null => (value
  ? h('div', { class: 'mcard-fact' }, h('span', { text: label }), h('span', null, ...[value].flat())) : null);

function lingerNotice(): HTMLElement {
  const status = h('span', { class: 'mcard-linger-status', role: 'status' });
  const copy = h('button', {
    class: 'btn small',
    type: 'button',
    text: tp('common.copy'),
    'aria-label': tp('machines.linger_copy_aria'),
    onclick: async () => {
      status.textContent = (await copyText(LINGER_ENABLE_COMMAND)) ? tp('common.copied') : tp('common.copy_denied');
    },
  });
  return h('div', { class: 'mcard-linger-box', role: 'note' },
    h('p', { class: 'mcard-linger-why', text: tp('machines.linger_explain') }),
    h('div', { class: 'mcard-linger-cmd' },
      h('code', { class: 'mcard-linger-code mono', text: LINGER_ENABLE_COMMAND }),
      copy,
      status));
}

function connectorState(host: Parameters<typeof tagConnector>[0]): unknown {
  const state = tagConnector(host);
  const version = host.connector?.version;
  return state && version ? [h('span', { class: 'mono', text: version }), ' ', state] : state;
}

export function createOpenedPage(ctx: CardsContext) {
  const { detailTools, machineMenu } = createDrawerCells(ctx);
  const { workOfCard, workBlock, decisionsBlock, rightsBlock } = createCardCells(ctx);

  function machineFacts(card: Card, m: ScreenModel): HTMLElement {
    const column = card.column;
    const host = column.host;
    const accounts = host ? (host.tool_accounts || []).map((id) => m.accountsById?.get(id) as AccountIn | undefined).filter((one): one is AccountIn => !!one) : [];
    const roots = (host && host.inventory && host.inventory.roots) || [];
    const folders = roots.filter((root) => root.state === 'confirmed').map((root) => root.path);
    return h('div', { class: 'mcard-card mcard-facts' }, section(tp('machines.card_machine'),
      lingerInactive(host) ? lingerNotice() : null,
      fact(tp('machines.fact_system'), host ? lineSystem(host.system) : null),
      fact(tp('machines.fact_connector'), host ? connectorState(host) : null),
      fact(tp('machines.fact_folders'), folders.length ? h('span', { class: 'mono', text: folders.join(' · ') }) : null),
      unreadAt('accounts', column.unread) ? unreadLine('accounts', 'ml-empty')
        : accounts.length && host ? groupInv(tp('machines.accounts'), accountsLines(host, accounts)) : null,
      host ? machineLentSummaryLine(host.machine, m.availabilities && m.availabilities.items) : null,
      host ? scopeFacts(host) : null,
      h('details', { class: 'mcard-more', dataset: { key: `more|${column.id}` } },
        h('summary', { text: tp('machines.details') }),
        host ? connectorFacts(host) : null,
        host ? machineFlow(host) : null,
        unreadAt('folders', column.unread) ? unreadLine('folders', 'ml-empty')
          : host && roots.length ? rootBlocks(host, roots, false) : null,
        column.token ? machineAdmin(column.token, m.tokensList, ctx.reload, column.unread) : null)));
  }

  function openedPage(card: Card, m: ScreenModel): HTMLElement {
    const column = card.column;
    const work = workOfCard(column);
    const away = column.health !== 'live' && column.health !== 'unread';
    const decisions = decisionsBlock({ ...card, consents: [], decisions: card.decisions - card.consents.length }, m);
    const rights = rightsBlock(column, m, true);
    const now = workBlock(column, work);
    return h('div', { class: `mcard-opened ${column.health}${away ? ' off' : ''}`, dataset: { machine: column.name || '' } },
      h('a', { class: 'mcard-back', href: '/machines', dataset: { key: 'back' }, text: `‹ ${tp('nav.postes')}` }),
      h('div', { class: 'mcard-head' },
        h('span', { class: `ml-dot ${column.health}`, 'aria-hidden': 'true' }),
        h('h1', { tabindex: '-1', text: column.name || '' }),
        column.owner ? h('span', { class: 'ml-owner', text: tp('machines.owned_by', { owner: column.owner }) }) : null,
        headState(column, work),
        work.total > SESSION_ROWS && !away ? h('a', { class: 'mcard-sessions', href: machineSessionsPath(column.name || ''),
          text: `${tn('machines.count_sessions', work.total)} ›` }) : null,
        h('span', { class: 'mcard-push' },
          card.decisions ? h('span', { class: 'ml-gold-pill', text: tn('machines.to_decide', card.decisions) }) : null,
          column.health === 'cut' && column.host ? reconnectButton(column.host, ctx.connectView) : null,
          machineMenu(column, m))),
      h('div', { class: 'mcard-two' },
        h('div', { class: 'mcard-card' },
          now ? section(tp('machines.card_now'), now) : null,
          decisions ? section(tp('machines.card_decide'), decisions) : null,
          rights ? section(tp('machines.card_rights'), rights) : null),
        h('div', { class: 'mcard-column' },
          column.host ? h('div', { class: 'mcard-card' }, section(tp('machines.card_tools'),
            unreadAt('tools', column.unread) ? unreadLine('tools', 'ml-empty') : detailTools(column, m))) : null,
          machineFacts(card, m))));
  }

  return { openedPage };
}
