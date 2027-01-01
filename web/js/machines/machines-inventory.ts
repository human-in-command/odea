
import { ago, api, clear, errorBox, h, svgIcon, tag, toolName, when } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { noticeText, tn, tp } from '../i18n/i18n-pure.ts';
import { formatSize } from '../core/formats-pure.ts';
import { contextLabels, projectSpaceLabel } from '../core/context-filter-pure.ts';
import { currentSpaces } from '../core/context-filter.ts';
import { repoSlot, rootOption, toolsInOrder } from './machines-pure.ts';
import { isMine, machineHealth, scopesView, UNREAD_LABELS } from './machines-view-pure.ts';
import { mcpOf } from './machines-mcp-pure.ts';
import type { MCPFacts } from './machines-mcp-pure.ts';
import type { Consent, ConsentRequest } from './launch-consent-pure.ts';
import type { Apiv3MachineScopes, Apiv3ToolUpdateProgress } from '../../../tests/front/types/api.generated.js';
// Reachable module import for the zero-bundler app (no runtime code in machines-inventory-types.ts).
import './machines-inventory-types.ts';
import type { MachineRow, RepoIn, RootIn, ConnectorIn, SystemIn, ToolIn, CapabilityIn, InvMachine } from './machines-inventory-types.ts';
export type { MachineRow, RepoIn, RootIn, ConnectorIn, SystemIn, ToolIn, CapabilityIn, InvMachine };

export type ToolRow = {
  outil: string,
  version?: string | null,
  etat?: string,
  deprecie: boolean,
  account?: string | number | null,
  credentialMissing?: boolean,
  consent?: Consent | null,
  declared?: ToolIn['declaration'],
  consentRequest?: ConsentRequest | null,
  mcp?: MCPFacts | null,
  compat?: string | null,
  testedMin?: string | null,
  testedMax?: string | null,
  available?: string | null,
  availableCompat?: string | null,
  update?: Apiv3ToolUpdateProgress | null,
  updateCapability?: CapabilityIn | null,
  decidedBy?: string | null,
  decidedAt?: string | null,
  major?: string | null,
  majorConfirmedBy?: string | null,
  majorConfirmedAt?: string | null,
};
export type AccountIn = {
  id?: string | number,
  provider_label?: string,
  label?: string,
  stable_identifier?: boolean,
  local_to?: string | null,
  machines?: Array<{machine?: string, state?: string}>,
};
export type ProjectIn = {
  spaces?: string[] | null,
  all_spaces?: boolean | null,
  id?: string | number,
};
export type RootOption = {
  coche: boolean,
  vers: string,
  libelle: string,
  note: string | null,
  aide: string,
};

// Tables carry keys translated at use (tp): interface language can change after module load.
const INV_STATE: Record<string, string[]> = {
  detected: ['machines.inv_to_confirm', 'nonoff', 'machines.inv_to_confirm_tip'],
  confirmed: ['machines.inv_confirmed', 'op', 'machines.inv_confirmed_tip'],
  excluded: ['machines.inv_excluded', 'faint', 'machines.inv_excluded_tip'],
  absent: ['machines.inv_gone', 'faint', 'machines.inv_gone_tip'],
  removed: ['machines.inv_removed', 'faint', 'machines.inv_removed_tip'],
};

const STROKES: Record<string, string[]> = {
  chevron: ['m9 6 6 6-6 6'],
  check: ['m5 12.5 4.5 4.5L19 7.5'],
  dash: ['M6 12h12'],
};

export function icon(kind: string) {
  return svgIcon(STROKES[kind], { viewBox: '0 0 24 24', className: `mc-ic mc-ic-${kind}`, strokeWidth: kind === 'chevron' ? 1.8 : 2.8 });
}

let defaultReload: () => unknown = () => Promise.resolve();

export function setDefaultReload(fn: () => unknown) {
  defaultReload = fn;
}

export async function action(buttons: Array<HTMLButtonElement | HTMLInputElement>, msg: HTMLElement, call: () => unknown, reload: () => unknown = defaultReload) {
  buttons.forEach((b) => { b.disabled = true; });
  clear(msg);
  try {
    await call();
    await reload();
  } catch (e) {
    buttons.forEach((b) => { b.disabled = false; });
    if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
  }
}

function summaryAccount(c: AccountIn): HTMLElement {
  return h('span', { class: 'account-summary' },
    h('b', { text: `${c.provider_label} · ${c.label}` }),
    c.stable_identifier ? null : h('span', { class: 'faint', text: c.local_to ? tp('machines.resume_local_to', { machine: c.local_to }) : ' · local' }),
    h('span', { class: 'faint', text: tp('machines.resume_account') }));
}

export function lineSystem(sys: SystemIn | null | undefined) {
  if (!sys || !sys.os) return null;
  const v = sys.version || '';
  let brief: string;
  if (sys.os === 'linux') brief = (sys.wsl ? 'WSL · ' : '') + (v || 'Linux');
  else if (sys.os === 'windows') brief = /^windows\b/i.test(v) ? v : 'Windows' + (v ? ' ' + v : '');
  else if (sys.os === 'darwin') brief = 'macOS' + (v ? ' ' + v : '');
  else brief = sys.os + (v ? ' ' + v : '');
  const detail = [sys.arch, sys.kernel ? tp('machines.kernel', { noyau: sys.kernel }) : null,
    sys.measured_at ? tp('machines.said_by', { qui: tp(sys.source === 'connector' ? 'machines.the_connector' : 'machines.the_hook'), ago: ago(sys.measured_at) }) : null]
    .filter(Boolean).join(' · ');
  return h('span', { class: 'mc-sys', title: detail, text: brief });
}

export function tagConnector(p: InvMachine) {
  const c = p.connector || {};
  const health = machineHealth(p);
  if (health === 'declared_only') return null;
  if (health === 'cut') return tag(tp('machines.access_cut'), 'warn mc-conn', tp('machines.access_cut_tip'));
  if (health === 'no_service') return tag(tp('machines.no_service'), 'faint mc-conn', tp('machines.no_service_tip'));
  const detail = [c.version ? tp('machines.connector_version', { version: c.version }) : tp('machines.connector'),
    c.fingerprint ? tp('machines.connector_package', { empreinte: c.fingerprint }) : null,
    c.declared_at ? tp('machines.connector_declared', { ago: ago(c.declared_at) }) : null,
    c.seen_at ? tp('machines.connector_last_seen', { ago: ago(c.seen_at) }) : null]
    .filter(Boolean).join(' · ');
  if (health === 'live') return tag(tp('machines.connected'), 'op mc-conn vivant', detail);
  return tag(c.seen_at ? tp('machines.away_since', { when: when(c.seen_at) }) : tp('machines.away'), 'faint mc-conn', detail);
}

export function unreadLine(place: keyof typeof UNREAD_LABELS, cls: string = 'ml-muted') {
  return h('span', { class: cls, text: tp('machines.unread_in', { part: tp(UNREAD_LABELS[place]) }) });
}

export function connectorFacts(p: InvMachine) {
  const c = p.connector || {};
  const sys = p.system;
  const facts = [
    sys && sys.arch ? sys.arch : null,
    sys && sys.kernel ? tp('machines.kernel', { noyau: sys.kernel }) : null,
    c && c.version ? tp('machines.connector_version', { version: c.version }) : null,
    c && c.fingerprint ? tp('machines.connector_package', { empreinte: c.fingerprint }) : null,
    c && c.declared_at ? tp('machines.connector_declared', { ago: ago(c.declared_at) }) : null,
  ].filter(Boolean);
  return facts.length ? h('div', { class: 'mc-facts', text: facts.join(' · ') }) : null;
}

export function scopeFacts(p: { scopes?: Apiv3MachineScopes,
  connector?: ({declared_at?: (string|null)}|null) }) {
  const view = scopesView(p.scopes, p.connector && p.connector.declared_at);
  if (!view) return null;
  if (view.notice) return h('div', { class: 'mc-facts', text: tp(view.notice) });
  return h('div', { class: 'mc-facts' },
    h('div', { text: [tn('machines.scopes_count', view.items.length),
      view.readAt ? tp('machines.scopes_read_at', { date: view.readAt }) : null].filter(Boolean).join(' · ') }),
    view.items.map((s) => h('div', { class: 'mc-scope' },
      h('div', { text: [s.name, tp(s.kindKey),
        s.startedAt ? tp('machines.scope_since', { ago: ago(s.startedAt) }) : null,
        s.memory === null ? null : formatSize(s.memory),
        tn('machines.scope_processes', s.processes),
        tp('machines.scope_main', { name: s.mainProcess })].filter(Boolean).join(' · ') }),
      h('code', { text: s.command }))));
}

export function machineFlow(p: InvMachine) {
  const capabilities = Object.entries(p.capabilities || {}) as Array<[string, CapabilityIn]>;
  if (!p.connector || !capabilities.length) return null;
  return h('div', { class: 'mc-flow' }, capabilities.map(([, e]) => (e.state === 'yes'
    ? h('span', { title: e.via || null, text: tp('machines.folders_browsable') })
    : h('span', { class: 'faint', title: noticeText(e.reason_code, e.reason) || null, text: tp('machines.folders_not_browsable') }))));
}

export function machineTools(p: InvMachine): ToolRow[] {
  const out: Map<string, ToolRow> = new Map();
  for (const i of p.installations || []) {
    if (!i.tool) continue;
    out.set(i.tool, { outil: i.tool, version: i.version, etat: i.state, deprecie: !!i.deprecated,
      account: i.tool_account_id ?? null, credentialMissing: !!i.credential_missing, mcp: mcpOf(i),
      consent: i.launch_consent, consentRequest: i.consent_request, declared: i.declaration,
      compat: i.compat_status || null, testedMin: i.tested_min_version || null, testedMax: i.tested_max_version || null,
      decidedBy: i.decided_by || null, decidedAt: i.decided_at || null,
      major: i.version_major || null, majorConfirmedBy: i.major_confirmed_by || null, majorConfirmedAt: i.major_confirmed_at || null,
      available: i.available_version || null, availableCompat: i.available_compat_status || null,
      update: i.update || null, updateCapability: i.capabilities?.['odea/host.tool.update'] || null });
  }
  for (const o of (p.inventory && p.inventory.tools) || []) {
    if (!o.tool) continue;
    const cur = out.get(o.tool);
    const isAbsent = o.installed === false || o.state === 'absent';
    const nextState = o.state === 'removed' ? 'removed' : isAbsent ? 'absent' : o.state;
    if (!cur) out.set(o.tool, { outil: o.tool, version: o.version, etat: nextState, deprecie: !!o.deprecated, decidedBy: o.decided_by || null, decidedAt: o.decided_at || null });
    else {
      const curState = cur.etat;
      if (curState !== 'absent' && curState !== 'removed') cur.etat = nextState;
      if (!cur.version) cur.version = o.version;
      if (o.deprecated) cur.deprecie = true;
      if (!cur.decidedBy && o.decided_by) { cur.decidedBy = o.decided_by; cur.decidedAt = o.decided_at || null; }
    }
  }
  const sessions: Array<{tool: string}> = [];
  for (const s of p.sessions || []) {
    const o = s.declaration && s.declaration.tool ? s.declaration.tool : s.agent_type || '';
    const v = s.declaration && s.declaration.version;
    sessions.push({ tool: o });
    const cur = out.get(o);
    if (!cur) out.set(o, { outil: o, version: v || null, deprecie: false });
    else if (!cur.version && v) cur.version = v;
  }
  // Server order (installations and inventory), not insertion order, which let a deprecated tool stand before an inventoried one.
  return toolsInOrder(p.installations, p.inventory && p.inventory.tools, sessions)
    .flatMap((id) => { const t = out.get(id); return t ? [t] : []; });
}

export function choiceWords(kind: string): string[] {
  return kind === 'tool' ? [tp('machines.use'), tp('machines.ignore')] : [tp('machines.confirm'), tp('machines.exclude')];
}

function lineInv(p: InvMachine, content: unknown, state: string, body: {kind: string, [key: string]: unknown} | null | undefined, title: string | null | undefined) {
  const and = INV_STATE[state];
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const buttons: HTMLButtonElement[] = [];
  if (p.connector && isMine(p) && body && state !== 'absent' && state !== 'removed') {
    const [yes, no] = choiceWords(body.kind);
    if (state !== 'confirmed') buttons.push(h('button', { class: 'btn small primary', type: 'button', text: state === 'excluded' ? tp('machines.restore') : yes, dataset: { etat: 'confirmed' } }));
    if (state !== 'excluded') buttons.push(h('button', { class: 'btn small', type: 'button', text: no, dataset: { etat: 'excluded' } }));
    buttons.forEach((b) => b.addEventListener('click', () => action(buttons, msg, () =>
      api('POST', '/api/v3/ui/machines/choices', { machine_id: p.id, state: b.dataset.etat, ...body }))));
  }
  return h('div', { class: 'inv-line' + (state === 'detected' ? ' a-confirmer' : '') + (state === 'excluded' || state === 'absent' || state === 'removed' ? ' exclu' : '')
    + (state === 'confirmed' ? ' discret' : ''), title: title || null },
    h('div', { class: 'inv-what' }, content),
    and && state !== 'confirmed' ? tag(tp(and[0]), and[1], tp(and[2])) : null,
    buttons.length ? h('div', { class: 'inv-actions' }, buttons) : null,
    msg);
}

export function groupInv(title: string | null | undefined, lines: unknown[]) {
  return lines.length ? h('div', { class: 'inv-group' }, title ? h('div', { class: 'inv-title', text: title }) : null, lines) : null;
}

/**
 * Tool accounts are auto-confirmed on first declaration: expose only Exclude (or Restore), never a no-op Confirm.
 */
export function accountsLines(p: InvMachine, accounts: AccountIn[]) {
  return accounts.map((c) => {
    const view: {state?: string} | undefined = (c.machines || []).find((x) => x.machine === p.machine);
    const state = view && (view.state === 'excluded' || view.state === 'absent') ? view.state : 'confirmed';
    return lineInv(p, summaryAccount(c), state, { kind: 'tool_account', tool_account_id: c.id },
      state === 'excluded' ? tp('machines.account_excluded_tip') : null);
  });
}

function choiceSlot(p: InvMachine, checked: boolean, body: {kind: string, key?: string | null, [key: string]: unknown}, label: string, msg: HTMLElement, reload?: () => unknown) {
  const input = h('input', { type: 'checkbox', checked: checked, disabled: !p.connector || !isMine(p),
    'aria-label': label });
  input.addEventListener('change', () => action([input], msg, async () => {
    try {
      await api('POST', '/api/v3/ui/machines/choices', { machine_id: p.id, state: input.checked ? 'confirmed' : 'excluded', ...body });
    } catch (e) { input.checked = !input.checked; throw e; }
  }, reload));
  return input;
}

export function contextBadge(project: ProjectIn | null | undefined) {
  const text = projectSpaceLabel(project && project.spaces, project && project.all_spaces, currentSpaces());
  return text ? h('span', { class: 'dp-ctx', title: contextLabels().tag_group, text }) : null;
}

export function repoLine(p: InvMachine, d: RepoIn, trust: string[] | null | undefined, reload: () => unknown, project: ProjectIn | null = null) {
  const c = repoSlot(d, trust);
  const tools = d.tools || [];
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  const input = choiceSlot(p, c.coche, { kind: 'repository', key: d.key },
    tp(c.coche ? 'machines.uncheck_repo' : 'machines.approve_repo', { depot: d.name }), msg, reload);
  return h('div', { class: `inv-line dp-line ${c.classe}`.trim(),
    title: [d.path, tools.length ? tools.map(toolName).join(', ') : null, c.aide].filter(Boolean).join('\n') },
    h('label', { class: 'dp-slot' }, input,
      h('span', { class: 'inv-what' }, h('b', { text: d.name }), ' ',
        h('span', { class: 'mono dp-path', text: d.path }),
        tools.length ? h('span', { class: 'faint', text: ` · ${tools.map(toolName).join(', ')}` }) : null)),
    contextBadge(project),
    c.etiquette ? tag(c.etiquette[0], c.etiquette[1], c.aide) : null,
    !c.coche && d.declared !== false ? dismissButton(p, d, true, msg, reload) : null,
    c.note ? h('div', { class: 'dp-note', text: c.note }) : null,
    msg);
}

function dismissButton(p: InvMachine, d: RepoIn, ignored: boolean, msg: HTMLElement, reload?: () => unknown) {
  const b = h('button', { class: 'btn small', type: 'button', disabled: !p.connector || !isMine(p),
    text: ignored ? tp('machines.ignore') : tp('machines.unignore'),
    title: ignored ? tp('machines.ignore_tip') : tp('machines.unignore_tip') });
  b.addEventListener('click', () => action([b], msg, () =>
    api('POST', '/api/v3/ui/machines/projects/dismiss', { machine_id: p.id, key: d.key, ignored }), reload));
  return b;
}

export function ignoredLines(p: InvMachine, ignoredOnes: RepoIn[], reload: () => unknown, claimed?: Map<string, ProjectIn> | null) {
  return ignoredOnes.map((d) => {
    const msg = h('div', { class: 'inv-msg', role: 'status' });
    const tools = d.tools || [];
    return h('div', { class: 'inv-line dp-line', title: d.path },
      h('span', { class: 'inv-what' }, h('b', { text: d.name }), ' ',
        h('span', { class: 'mono dp-path', text: d.path }),
        tools.length ? h('span', { class: 'faint', text: ` · ${tools.map(toolName).join(', ')}` }) : null),
      claimed ? contextBadge(claimed.get(`${p.machine}|${d.key}`)) : null,
      dismissButton(p, d, false, msg, reload), msg);
  });
}

export function sectionIgnores(p: InvMachine, ignoredOnes: RepoIn[], reload: () => unknown, claimed: Map<string, ProjectIn> | null = null) {
  if (!ignoredOnes.length) return null;
  return h('details', { class: 'dp-ignores', dataset: { key: `ignored|${p.machine}` } },
    h('summary', { class: 'dp-under-title', text: tp('machines.ignored_n', { n: ignoredOnes.length }) }),
    ignoredLines(p, ignoredOnes, reload, claimed));
}

function trustOption(p: InvMachine, r: RootIn, o: RootOption) {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  return h('div', { class: 'mc-trust' },
    h('label', { class: 'dp-option', title: o.aide },
      choiceSlot(p, o.coche, { kind: 'trusted_root', key: r.path },
        tp('machines.trust_new_under', { libelle: o.libelle, racine: r.path }), msg),
      h('span', { text: o.libelle })),
    o.note ? h('div', { class: 'dp-note', text: o.note }) : null,
    msg);
}

export function rootBlocks(p: InvMachine, roots: RootIn[], withTrust: boolean = true) {
  const out = [];
  for (const r of roots) {
    out.push(lineInv(p, h('span', { class: 'mono inv-path', text: r.path }), r.state || '',
      { kind: 'root', key: r.path }, tp('machines.root_tip')));
    const option = withTrust ? rootOption(r) : null;
    if (option) out.push(trustOption(p, r, option));
  }
  return out;
}
