import { $, clear, h, api } from '../core/core.ts';
import { missedTick } from '../core/core-pure.ts';
import { admT, functionalRows, healthCards, missingSettings, updateLine } from './admin-console-pure.ts';
import type { AdmData, AdmSystem, AdmUpdate } from './admin-console-pure.ts';
import { buildConductCardModel, conductT, sanitizeConductTelemetry } from './admin-conduct-pure.ts';
import { MIN_USES_FOR_RATE, buildCommandsCardModel, commandsT, sanitizeCommandUsage } from './admin-commands-pure.ts';
import type { CardAgent } from './admin-commands-pure.ts';
import { buildEncryptionCardModel, encryptionT } from './admin-encryption-pure.ts';

type EncryptionStatus = AdmData['encryption'];
type ConductTelemetry = ReturnType<typeof sanitizeConductTelemetry>;
type CommandsTelemetry = ReturnType<typeof sanitizeCommandUsage>;
type Telemetry = Parameters<typeof functionalRows>[0];

const windows = { conduct: '7d', commands: '7d' };
let lastConduct: ConductTelemetry|null = null;
let lastCommands: CommandsTelemetry|null = null;

// Functional telemetry is optional: keep section with placeholder when absent.
export function readStateTab(opts?: import('../core/core-pure.ts').ReadOptions): Promise<unknown> {
  return api('GET', '/api/v3/admin/telemetry/functional', undefined, opts)
    .catch((e) => (missedTick(e) ? Promise.reject(e) : null));
}

export function drawStateTab(panel: HTMLElement, data: AdmData, extra: unknown) {
  if (!panel.firstChild) mount(panel);
  const zone = (name: string) => $(`[data-adm-zone="${name}"]`, panel) as HTMLElement;
  lastConduct = sanitizeConductTelemetry(extra);
  lastCommands = sanitizeCommandUsage(extra);
  drawHealth(zone('health'), data.overview.system);
  drawUpdate(zone('update'), data.overview.update);
  drawEncryption(zone('encryption'), data.encryption);
  drawConduct(zone('conduct'), lastConduct);
  drawCommands(zone('commands'), lastCommands);
  drawTelemetry(zone('telemetry'), functionalRows(extra as Telemetry));
}

function windowSeg(label: string, key: 'conduct'|'commands', text: (w: string) => string, redraw: () => void) {
  return h('div', { class: 'seg adm-conduct-seg', role: 'group', 'aria-label': label },
    ['7d', '30d'].map((w) => h('button', {
      type: 'button', class: windows[key] === w ? 'on' : '',
      'aria-pressed': windows[key] === w ? 'true' : 'false',
      onclick: (ev: Event) => {
        windows[key] = w;
        const target = (ev.currentTarget as HTMLElement);
        for (const b of ((target.parentNode?.children || []) as HTMLCollectionOf<Element>)) {
          b.classList.toggle('on', b === target);
          b.setAttribute('aria-pressed', b === target ? 'true' : 'false');
        }
        redraw();
      } },
    text(w))));
}

function mount(panel: HTMLElement) {
  const conductSeg = windowSeg(conductT('cond.title'), 'conduct', (w) => conductT('cond.win_' + w),
    () => drawConduct($('[data-adm-zone="conduct"]', panel), lastConduct));
  const commandsSeg = windowSeg(commandsT('cmd.title'), 'commands', (w) => commandsT('cmd.win_' + w),
    () => drawCommands($('[data-adm-zone="commands"]', panel), lastCommands));
  panel.appendChild(h('div', { class: 'adm-grid' },
    h('section', { class: 'panel adm-section', 'aria-label': admT('adm.health') },
      h('div', { class: 'section-title' }, h('span', { text: admT('adm.health') })),
      h('div', { 'data-adm-zone': 'health' }),
      h('div', { 'data-adm-zone': 'update' })),
    h('section', { class: 'panel adm-section', 'aria-label': encryptionT('enc.title') },
      h('div', { class: 'section-title' }, h('span', { text: encryptionT('enc.title') })),
      h('div', { 'data-adm-zone': 'encryption' })),
    h('section', { class: 'panel adm-section adm-conduct-section', 'aria-label': conductT('cond.title') },
      h('div', { class: 'adm-conduct-head' },
        h('div', { class: 'section-title' }, h('span', { text: conductT('cond.title') })),
        conductSeg),
      h('div', { 'data-adm-zone': 'conduct' })),
    h('section', { class: 'panel adm-section', 'aria-label': admT('adm.telemetry') },
      h('div', { class: 'section-title' }, h('span', { text: admT('adm.telemetry') })),
      h('div', { 'data-adm-zone': 'telemetry' })),
    h('section', { class: 'panel adm-section adm-wide', 'aria-label': commandsT('cmd.title') },
      h('div', { class: 'adm-conduct-head' },
        h('div', { class: 'section-title' }, h('span', { text: commandsT('cmd.title') })),
        commandsSeg),
      h('div', { 'data-adm-zone': 'commands' }))));
}

function drawHealth(zone: HTMLElement, system: AdmSystem) {
  const cards = healthCards(system);
  const missing = missingSettings(system);
  clear(zone).appendChild(h('div', { class: 'adm-cards' },
    cards.map((c) => h('div', { class: `adm-card${c.tone ? ' ' + c.tone : ''}` },
      h('span', { class: 'adm-card-label', text: c.label }),
      h('span', { class: 'adm-card-value', text: c.value })))));
  if (missing.length) {
    zone.appendChild(h('div', { class: 'adm-missing' },
      h('div', { class: 'adm-missing-title', text: admT('adm.missing_settings_title') }),
      h('ul', { class: 'adm-missing-list' },
        missing.map((item) => h('li', { class: 'adm-missing-item' },
          h('code', { class: 'adm-missing-var', text: item.envVar }),
          h('span', { text: item.effect }))))));
  }
}

function drawUpdate(zone: HTMLElement, update: AdmUpdate|null) {
  const line = updateLine(update);
  clear(zone);
  if (!line) return;
  zone.appendChild(h('p', { class: `adm-release${line.tone ? ' ' + line.tone : ''}` },
    h('span', { text: line.text }),
    line.link ? h('a', { href: line.link.href, target: '_blank', rel: 'noopener noreferrer', text: line.link.label }) : null));
}

function drawEncryption(zone: HTMLElement|null, status: EncryptionStatus) {
  if (!zone) return;
  const section = zone.closest('section');
  const model = buildEncryptionCardModel(status);
  if (section) section.hidden = !model.available;
  clear(zone);
  if (!model.available) return;
  zone.appendChild(h('div', { class: 'adm-cards' },
    model.cards.map((card) => h('div', { class: `adm-card${card.tone ? ' ' + card.tone : ''}` },
      h('span', { class: 'adm-card-label', text: card.label }),
      h('span', { class: 'adm-card-value', text: card.value })))));
  if (model.unknownAlert) {
    zone.appendChild(h('div', { class: 'adm-conduct-more bad', text: model.unknownAlert }));
  }
  if (model.decryptHint) {
    zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: model.decryptHint }));
  }
  if (model.formerKeys.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: encryptionT('enc.former_table_title') }));
    zone.appendChild(h('div', { class: 'adm-scroll' }, h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: encryptionT('enc.col_key_id') }),
        h('th', { class: 'num', text: encryptionT('enc.col_rows') }),
        h('th', { class: 'num', text: encryptionT('enc.col_attachments') }),
        h('th', { text: encryptionT('enc.col_removal') }))),
      h('tbody', null, model.formerKeys.map((item) => h('tr', null,
        h('td', { class: 'adm-conduct-name mono', text: item.keyID }),
        h('td', { class: 'num mono', text: String(item.remainingRows) }),
        h('td', { class: 'num mono', text: String(item.remainingAttachments) }),
        h('td', { class: item.statusTone, text: item.statusLabel })))))));
  }
}

function drawConduct(zone: HTMLElement|null, sanitized: ConductTelemetry|null) {
  if (!zone) return;
  const model = buildConductCardModel(sanitized, windows.conduct, { maxAgents: 8 });
  clear(zone);
  if (!model.available) {
    zone.appendChild(h('div', { class: 'empty', text: conductT('cond.unavailable') }));
    return;
  }
  const kpiBar = h('div', { class: 'adm-conduct-kpis' },
    model.kpis.map((k) => h('div', { class: `adm-card${k.tone ? ' ' + k.tone : ''}` },
      h('span', { class: 'adm-card-label', text: k.label }),
      h('span', { class: 'adm-card-value', text: k.value }))));
  zone.appendChild(kpiBar);

  if (model.empty) {
    zone.appendChild(h('div', { class: 'empty adm-conduct-empty', text: conductT('cond.empty', { days: model.days }) }));
    return;
  }

  if (model.rules.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: conductT('cond.by_rule') }));
    zone.appendChild(h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: conductT('cond.col_rule') }),
        h('th', { class: 'num', text: conductT('cond.col_reminded') }),
        h('th', { class: 'num', text: conductT('cond.col_followed') }),
        h('th', { class: 'num', text: conductT('cond.col_ignored') }),
        h('th', { class: 'num', text: conductT('cond.col_blocked') }),
        h('th', { class: 'num', text: conductT('cond.col_rate') }))),
      h('tbody', null, model.rules.map((r) => h('tr', null,
        h('td', { class: 'adm-conduct-name', title: r.rule, text: r.label }),
        h('td', { class: 'num mono', text: String(r.reminded) }),
        h('td', { class: 'num mono', text: String(r.followed) }),
        h('td', { class: 'num mono', text: String(r.ignored) }),
        h('td', { class: `num mono${r.blockedTone ? ' ' + r.blockedTone : ''}`, text: String(r.blocked) }),
        h('td', { class: `num mono${r.rateTone ? ' ' + r.rateTone : ''}`, text: r.rateText }))))));
  }

  if (model.agents.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: conductT('cond.by_agent') }));
    zone.appendChild(h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: conductT('cond.col_agent') }),
        h('th', { class: 'num', text: conductT('cond.col_reminded') }),
        h('th', { class: 'num', text: conductT('cond.col_followed') }),
        h('th', { class: 'num', text: conductT('cond.col_ignored') }),
        h('th', { class: 'num', text: conductT('cond.col_blocked') }),
        h('th', { class: 'num', text: conductT('cond.col_rate') }))),
      h('tbody', null, model.agents.map((a) => h('tr', null,
        h('td', { class: 'adm-conduct-name mono', text: a.handle }),
        h('td', { class: 'num mono', text: String(a.reminded) }),
        h('td', { class: 'num mono', text: String(a.followed) }),
        h('td', { class: 'num mono', text: String(a.ignored) }),
        h('td', { class: `num mono${a.blockedTone ? ' ' + a.blockedTone : ''}`, text: String(a.blocked) }),
        h('td', { class: `num mono${a.rateTone ? ' ' + a.rateTone : ''}`, text: a.rateText }))))));
    if (model.extraAgentCount > 0) {
      zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: conductT('cond.more_agents', { n: model.extraAgentCount }) }));
    }
  }
}

function commandsTable(cols: {label: string, tip?: string|null, num?: boolean}[], rows: HTMLElement[][]) {
  return h('div', { class: 'adm-scroll' }, h('table', { class: 'adm-conduct-table' },
    h('thead', null, h('tr', null, cols.map((c) => h('th', { class: c.num ? 'num' : '', title: c.tip || null, text: c.label })))),
    h('tbody', null, rows.map((cells) => h('tr', null, cells)))));
}

function drawCommands(zone: HTMLElement|null, sanitized: CommandsTelemetry|null) {
  if (!zone) return;
  const model = buildCommandsCardModel(sanitized, windows.commands);
  clear(zone);
  if (!model.available || model.empty) {
    zone.appendChild(h('div', { class: 'empty adm-conduct-empty',
      text: model.available ? commandsT('cmd.empty', { days: model.days }) : commandsT('cmd.unavailable') }));
    return;
  }
  const col = (key: string, tip?: boolean) => ({ label: commandsT('cmd.col_' + key), tip: tip ? commandsT('cmd.tip_' + key) : null, num: true });
  const name = (text: string) => h('td', { class: 'adm-conduct-name mono', text });
  const num = (v: number|string, tone?: string) => h('td', { class: `num mono${tone ? ' ' + tone : ''}`, text: String(v) });
  const counts = [col('uses'), col('failures', true), col('refused', true)];
  const countCells = (x: {uses: number, failures: string, tone: string, refused: number}) => [num(x.uses), num(x.failures, x.tone), num(x.refused)];

  zone.appendChild(commandsTable(
    [{ label: commandsT('cmd.col_command') }, ...counts, { label: commandsT('cmd.col_error') }, col('p50', true), col('p95', true)],
    model.commands.flatMap((c) => [[name(c.command), ...countCells(c),
      h('td', { class: 'mono faint', text: c.error }), num(c.p50), num(c.p95)],
    ...c.reasons.map((r: {label: string, uses: number, names: string}) => [h('td', { class: 'faint', colspan: '7',
      text: `↳ ${r.label}: ${r.uses}${r.names ? ` (${r.names})` : ''}` })])])));
  if (model.extraCommands) {
    zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: commandsT('cmd.more', { n: model.extraCommands }) }));
  }

  const agents = (title: string, tip: string|null, rows: CardAgent[]) => h('div', null,
    h('div', { class: 'adm-conduct-sub faint', title: tip, text: title }),
    rows.length
      ? commandsTable([{ label: commandsT('cmd.col_agent') }, ...counts], rows.map((a) => [name(a.handle), ...countCells(a)]))
      : h('div', { class: 'faint', text: commandsT('cmd.no_failing') }));
  if (model.active.length) {
    zone.appendChild(h('div', { class: 'adm-commands-agents' },
      agents(commandsT('cmd.most_active'), null, model.active),
      agents(commandsT('cmd.most_failing'), commandsT('cmd.most_failing_tip', { n: MIN_USES_FOR_RATE }), model.failing)));
  }
}

function drawTelemetry(zone: HTMLElement, rows: ReturnType<typeof functionalRows>) {

  const section = zone.closest('section');
  if (section) section.hidden = !rows.length;
  clear(zone);
  if (!rows.length) return;
  zone.appendChild(h('div', { class: 'card adm-telemetry' },
    rows.slice(0, 20).map((x) => h('div', { class: 'adm-row' },
      h('span', { class: 'adm-who' }, h('b', { text: x.name })),
      h('span', { class: 'adm-facts faint', text: x.summary }),
      h('span', { class: 'adm-when faint', text: x.detail })))));
}
