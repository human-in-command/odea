/*
 * Odea v2 — machines-inventory.js:
 * inventory rows, connector and system metadata, project/root lines (`repoLine`,
 * `sectionIgnores`, `tagConnector`), and the shared `action()` runner used by the Machines,
 * Projects, and Subscriptions screens.
 *
 * Native ES module, no build tool; imported by machines.js and machines-cells.js.
 */

import { ago, api, clear, errorBox, h, svgIcon, tag, toolName, when } from '../core/core.js';
import { noticeText, tn, tp } from '../i18n/i18n-pure.js';
import { formatSize } from '../core/formats-pure.js';
import { contextLabels, projectSpaceLabel } from '../core/context-filter-pure.js';
import { currentSpaces } from '../core/context-filter.js';
import { repoSlot, rootOption, toolsInOrder } from './machines-pure.js';
import { isMine, machineHealth, scopesView, UNREAD_LABELS } from './machines-view-pure.js';
import { mcpOf } from './machines-mcp-pure.js';
// Types only: the module has no code; the import makes it a reachable module of the bundle-free app.
import './machines-inventory-types.js';

/** @typedef {import('./machines-inventory-types.js').MachineRow} MachineRow */
/** @typedef {import('./machines-inventory-types.js').RepoIn} RepoIn */
/** @typedef {import('./machines-inventory-types.js').RootIn} RootIn */
/** @typedef {import('./machines-inventory-types.js').ConnectorIn} ConnectorIn */
/** @typedef {import('./machines-inventory-types.js').SystemIn} SystemIn */
/** @typedef {import('./machines-inventory-types.js').ToolIn} ToolIn */
/** @typedef {import('./machines-inventory-types.js').CapabilityIn} CapabilityIn */
/** @typedef {import('./machines-inventory-types.js').InvMachine} InvMachine */
/**
 * A tool as a row of the machine's inventory.
 * @typedef {object} ToolRow
 * @property {string} outil
 * @property {string | null} [version]
 * @property {string} [etat]
 * @property {boolean} deprecie
 * @property {string | number | null} [account]
 * @property {boolean} [credentialMissing]
 * @property {import('./launch-consent-pure.js').Consent | null} [consent]
 * @property {import('./launch-consent-pure.js').ConsentRequest | null} [consentRequest]
 * @property {import('./machines-mcp-pure.js').MCPFacts | null} [mcp]
 * @property {string | null} [compat]  the server's `compat_status` of the installed version (#1723)
 * @property {string | null} [testedMin]
 * @property {string | null} [testedMax]
 */
/**
 * An account of the subscriptions, as far as the inventory reads it.
 * @typedef {object} AccountIn
 * @property {string | number} [id]
 * @property {string} [provider_label]
 * @property {string} [label]
 * @property {boolean} [stable_identifier]
 * @property {string | null} [local_to]
 * @property {Array<{machine?: string, state?: string}>} [machines]
 */
/**
 * A project, as far as its context label reads it.
 * @typedef {object} ProjectIn
 * @property {string[] | null} [spaces]
 * @property {string[] | null} [all_spaces]
 * @property {string | number} [id]
 */
/**
 * The option "Trust new projects" of a confirmed root.
 * @typedef {object} RootOption
 * @property {boolean} coche
 * @property {string} vers
 * @property {string} libelle
 * @property {string | null} note
 * @property {string} aide
 */

// The tables below carry keys, translated at use (`tp`): the interface language can change
// after module load.
// The state of an inventory item (the owner's choice): [label key, class, help key].
/** @type {Record<string, string[]>} */
const INV_STATE = {
  detected: ['machines.inv_to_confirm', 'nonoff', 'machines.inv_to_confirm_tip'],
  confirmed: ['machines.inv_confirmed', 'op', 'machines.inv_confirmed_tip'],
  excluded: ['machines.inv_excluded', 'faint', 'machines.inv_excluded_tip'],
  absent: ['machines.inv_gone', 'faint', 'machines.inv_gone_tip'],
};

/** A line icon (viewBox 24), text color. */
/** @type {Record<string, string[]>} */
const STROKES = {
  chevron: ['m9 6 6 6-6 6'],
  check: ['m5 12.5 4.5 4.5L19 7.5'],
  dash: ['M6 12h12'],
};

/** @param {string} kind */
export function icon(kind) {
  return svgIcon(STROKES[kind], { viewBox: '0 0 24 24', className: `mc-ic mc-ic-${kind}`, strokeWidth: kind === 'chevron' ? 1.8 : 2.8 });
}

/** @type {() => unknown} */
let defaultReload = () => Promise.resolve();

/** Registers the default view reload callback (the Machines screen). */
/** @param {() => unknown} fn */
export function setDefaultReload(fn) {
  defaultReload = fn;
}

/**
 * An interface action: buttons blocked during the call, the view reread after; the error
 * shows in `msg`. `reload` reads the view that shows the line: the Machines screen by
 * default, the Projects screen for the line of a project on its machine.
 */
/**
 * @param {Array<HTMLButtonElement | HTMLInputElement>} buttons
 * @param {HTMLElement} msg
 * @param {() => unknown} call
 * @param {() => unknown} [reload]
 */
export async function action(buttons, msg, call, reload = defaultReload) {
  buttons.forEach((b) => { b.disabled = true; });
  clear(msg);
  try {
    await call();
    await reload();
  } catch (e) {
    buttons.forEach((b) => { b.disabled = false; });
    if (e.status !== 401) msg.appendChild(errorBox(e));
  }
}

/**
 * An account in a machine's inventory: its name only, since its quotas are in "Accounts",
 * once.
 */
/**
 * @param {AccountIn} c
 * @returns {HTMLElement}
 */
function summaryAccount(c) {
  return h('span', { class: 'account-summary' },
    h('b', { text: `${c.provider_label} · ${c.label}` }),
    c.stable_identifier ? null : h('span', { class: 'faint', text: c.local_to ? tp('machines.resume_local_to', { machine: c.local_to }) : ' · local' }),
    h('span', { class: 'faint', text: tp('machines.resume_account') }));
}

/**
 * The system of a machine in one short line ("Ubuntu 24.04", "macOS 15.1", "Windows 11",
 * "WSL · Ubuntu 24.04"), and its detail in a tooltip. null if the machine did not say.
 */
/** @param {SystemIn | null | undefined} sys */
export function lineSystem(sys) {
  if (!sys || !sys.os) return null;
  const v = sys.version || '';
  /** @type {string} */
  let brief;
  if (sys.os === 'linux') brief = (sys.wsl ? 'WSL · ' : '') + (v || 'Linux');
  // "Windows 11 (build 26200)": the connector already says "Windows".
  else if (sys.os === 'windows') brief = /^windows\b/i.test(v) ? v : 'Windows' + (v ? ' ' + v : '');
  else if (sys.os === 'darwin') brief = 'macOS' + (v ? ' ' + v : '');
  else brief = sys.os + (v ? ' ' + v : '');
  const detail = [sys.arch, sys.kernel ? tp('machines.kernel', { noyau: sys.kernel }) : null,
    sys.measured_at ? tp('machines.said_by', { qui: tp(sys.source === 'connector' ? 'machines.the_connector' : 'machines.the_hook'), ago: ago(sys.measured_at) }) : null]
    .filter(Boolean).join(' · ');
  return h('span', { class: 'mc-sys', title: detail, text: brief });
}

/**
 * The machine's connector, in one tag (version and last wait in a tooltip); "no Odea
 * service on this machine" if the machine has sessions but no connector (their capabilities
 * remain undeclared). The word "connector" stays the technical precision of the tooltip, the
 * visible text speaks plain words.
 */
/** @param {InvMachine} p */
export function tagConnector(p) {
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

/** "Could not be read" in place of a part of the screen.
 * @param {keyof typeof UNREAD_LABELS} place
 * @param {string} [cls] */
export function unreadLine(place, cls = 'ml-muted') {
  return h('span', { class: cls, text: tp('machines.unread_in', { part: tp(UNREAD_LABELS[place]) }) });
}

/** The connector and the system, said in plain lines (they were tooltips of the head). */
/** @param {InvMachine} p */
export function connectorFacts(p) {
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

/**
 * The scopes no living session owns, each with the command to inspect it.
 * @param {{ scopes?: import('../../../tests/front/types/api.generated.js').Apiv3MachineScopes,
 *   connector?: ({declared_at?: (string|null)}|null) }} p
 */
export function scopeFacts(p) {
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

/**
 * Whether the folder browser walks the roots ("folders browsable from Odea"); the roots
 * themselves are at the head of their repository groups. null: nothing to say.
 */
/** @param {InvMachine} p */
export function machineFlow(p) {
  const capabilities = Object.entries(p.capabilities || {});
  if (!p.connector || !capabilities.length) return null;
  return h('div', { class: 'mc-flow' }, capabilities.map(([, e]) => (e.state === 'yes'
    ? h('span', { title: e.via || null, text: tp('machines.folders_browsable') })
    : h('span', { class: 'faint', title: noticeText(e.reason_code, e.reason) || null, text: tp('machines.folders_not_browsable') }))));
}

/**
 * The tools of a machine: installations declared by its connector (with their state), those
 * of its inventory (detected, excluded), then those its sessions say (without a connector:
 * nothing to confirm).
 */
/**
 * @param {InvMachine} p
 * @returns {ToolRow[]}
 */
export function machineTools(p) {
  /** @type {Map<string, ToolRow>} */
  const out = new Map();
  for (const i of p.installations || []) {
    if (!i.tool) continue;
    out.set(i.tool, { outil: i.tool, version: i.version, etat: i.state, deprecie: !!i.deprecated,
      account: i.tool_account_id ?? null, credentialMissing: !!i.credential_missing, mcp: mcpOf(i),
      consent: i.launch_consent, consentRequest: i.consent_request,
      compat: i.compat_status || null, testedMin: i.tested_min_version || null, testedMax: i.tested_max_version || null });
  }
  for (const o of (p.inventory && p.inventory.tools) || []) {
    if (!o.tool) continue;
    const cur = out.get(o.tool);
    if (!cur) out.set(o.tool, { outil: o.tool, version: o.version, etat: o.state, deprecie: !!o.deprecated });
    else {
      if (cur.etat !== 'absent') cur.etat = o.state;
      if (!cur.version) cur.version = o.version;
      if (o.deprecated) cur.deprecie = true;
    }
  }
  /** @type {Array<{tool: string}>} */
  const sessions = [];
  for (const s of p.sessions || []) {
    const o = s.declaration && s.declaration.tool ? s.declaration.tool : s.agent_type || '';
    const v = s.declaration && s.declaration.version;
    sessions.push({ tool: o });
    const cur = out.get(o);
    if (!cur) out.set(o, { outil: o, version: v || null, deprecie: false });
    else if (!cur.version && v) cur.version = v;
  }
  // The server's order (installations and inventory), not insertion order, which let a
  // deprecated one stand before a merely inventoried tool.
  return toolsInOrder(p.installations, p.inventory && p.inventory.tools, sessions)
    .flatMap((id) => { const t = out.get(id); return t ? [t] : []; });
}

/** The two choices on a line: a tool is used or ignored, the rest confirmed or excluded. */
/** @param {string} kind @returns {string[]} */
export function choiceWords(kind) {
  return kind === 'tool' ? [tp('machines.use'), tp('machines.ignore')] : [tp('machines.confirm'), tp('machines.exclude')];
}

/**
 * A line of the inventory: what it shows, its state (the user's choice), and the actions
 * "Confirm" / "Exclude" when the machine has a connector (`body`: what the route receives,
 * without the state). A confirmed line is discreet (no tag, "Exclude" on hover, always
 * visible on touch); what awaits an action keeps its own.
 */
/**
 * @param {InvMachine} p
 * @param {unknown} content
 * @param {string} state
 * @param {{kind: string, [key: string]: unknown} | null | undefined} body
 * @param {string | null | undefined} title
 */
function lineInv(p, content, state, body, title) {
  const and = INV_STATE[state];
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  /** @type {HTMLButtonElement[]} */
  const buttons = [];
  if (p.connector && isMine(p) && body && state !== 'absent') {
    const [yes, no] = choiceWords(body.kind);
    if (state !== 'confirmed') buttons.push(h('button', { class: 'btn small primary', type: 'button', text: state === 'excluded' ? tp('machines.restore') : yes, dataset: { etat: 'confirmed' } }));
    if (state !== 'excluded') buttons.push(h('button', { class: 'btn small', type: 'button', text: no, dataset: { etat: 'excluded' } }));
    buttons.forEach((b) => b.addEventListener('click', () => action(buttons, msg, () =>
      api('POST', '/api/v3/ui/machines/choices', { machine_id: p.id, state: b.dataset.etat, ...body }))));
  }
  return h('div', { class: 'inv-line' + (state === 'detected' ? ' a-confirmer' : '') + (state === 'excluded' || state === 'absent' ? ' exclu' : '')
    + (state === 'confirmed' ? ' discret' : ''), title: title || null },
    h('div', { class: 'inv-what' }, content),
    and && state !== 'confirmed' ? tag(tp(and[0]), and[1], tp(and[2])) : null,
    buttons.length ? h('div', { class: 'inv-actions' }, buttons) : null,
    msg);
}

/** A group of the inventory, under its title; null if empty. */
/**
 * @param {string | null | undefined} title
 * @param {unknown[]} lines
 */
export function groupInv(title, lines) {
  return lines.length ? h('div', { class: 'inv-group' }, title ? h('div', { class: 'inv-title', text: title }) : null, lines) : null;
}

/**
 * The accounts of a machine as inventory lines.
 * Tool accounts are auto-confirmed on first declaration, so they never offer a no-op
 * "Confirm" action: active accounts expose only Exclude, and excluded ones expose Restore.
 */
/**
 * @param {InvMachine} p
 * @param {AccountIn[]} accounts
 */
export function accountsLines(p, accounts) {
  return accounts.map((c) => {
    /** @type {{state?: string} | undefined} */
    const view = (c.machines || []).find((x) => x.machine === p.machine);
    const state = view && (view.state === 'excluded' || view.state === 'absent') ? view.state : 'confirmed';
    return lineInv(p, summaryAccount(c), state, { kind: 'tool_account', tool_account_id: c.id },
      state === 'excluded' ? tp('machines.account_excluded_tip') : null);
  });
}

// -- projects and roots
// ---------------------------------------------------------------------------
//
// A project is approved on a machine from the Projects screen, on its sheet
// under its machine: the same lines as here (`repoLine`, `sectionIgnores`),
// the same action (POST /v3/ui/machines/choices, then the view reread). The
// board holds one disc per project and machine; the panel "Folders" of a machine, its
// roots, each with its option "Trust new projects" (its security).

/**
 * A choice box (repository, or root option): checked = `confirmed`, unchecked = `excluded`; the
 * view rereads, or the box goes back and the error shows in `msg`.
 */
/**
 * @param {InvMachine} p
 * @param {boolean} checked
 * @param {{kind: string, key?: string | null, [key: string]: unknown}} body
 * @param {string} label
 * @param {HTMLElement} msg
 * @param {() => unknown} [reload]
 */
function choiceSlot(p, checked, body, label, msg, reload) {
  const input = h('input', { type: 'checkbox', checked: checked, disabled: !p.connector || !isMine(p),
    'aria-label': label });
  input.addEventListener('change', () => action([input], msg, async () => {
    try {
      await api('POST', '/api/v3/ui/machines/choices', { machine_id: p.id, state: input.checked ? 'confirmed' : 'excluded', ...body });
    } catch (e) { input.checked = !input.checked; throw e; }
  }, reload));
  return input;
}

/**
 * The read-only context label of the project a repository belongs to (Pro, Perso, Tous / Work, Personal, All);
 * null when the repository has no project or the project no tag.
 */
/** @param {ProjectIn | null | undefined} project */
export function contextBadge(project) {
  const text = projectSpaceLabel(project && project.spaces, project && project.all_spaces, currentSpaces());
  return text ? h('span', { class: 'dp-ctx', title: contextLabels().tag_group, text }) : null;
}

/**
 * The line of a project on a machine: its box, name and path, what approves
 * it (its root) or what awaits it, its tools. `p`: the machine (`machine`, `connector`,
 * its inventory); `reload`: what rereads the view that shows the line. Also shown on the
 * sheet of the project, under its machine. `project`: the project the repository belongs to,
 * when known, for its context label (its own sheet needs none).
 */
/**
 * @param {InvMachine} p
 * @param {RepoIn} d
 * @param {string[] | null | undefined} trust
 * @param {() => unknown} reload
 * @param {ProjectIn | null} [project]
 */
export function repoLine(p, d, trust, reload, project = null) {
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
    // A proposed project one wants neither to approve nor to see.
    !c.coche && d.declared !== false ? dismissButton(p, d, true, msg, reload) : null,
    c.note ? h('div', { class: 'dp-note', text: c.note }) : null,
    msg);
}

/** "Ignore" (or "Stop ignoring") a proposed project. */
/**
 * @param {InvMachine} p
 * @param {RepoIn} d
 * @param {boolean} ignored
 * @param {HTMLElement} msg
 * @param {() => unknown} [reload]
 */
function dismissButton(p, d, ignored, msg, reload) {
  const b = h('button', { class: 'btn small', type: 'button', disabled: !p.connector || !isMine(p),
    text: ignored ? tp('machines.ignore') : tp('machines.unignore'),
    title: ignored ? tp('machines.ignore_tip') : tp('machines.unignore_tip') });
  b.addEventListener('click', () => action([b], msg, () =>
    api('POST', '/api/v3/ui/machines/projects/dismiss', { machine_id: p.id, key: d.key, ignored }), reload));
  return b;
}

/** The ignored projects of a machine, one line each, "Stop ignoring". */
/**
 * @param {InvMachine} p
 * @param {RepoIn[]} ignoredOnes
 * @param {() => unknown} reload
 * @param {Map<string, ProjectIn> | null} [claimed]
 */
export function ignoredLines(p, ignoredOnes, reload, claimed) {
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

/** The folded section "Ignored (N)" of a machine. */
/**
 * @param {InvMachine} p
 * @param {RepoIn[]} ignoredOnes
 * @param {() => unknown} reload
 * @param {Map<string, ProjectIn> | null} [claimed]
 */
export function sectionIgnores(p, ignoredOnes, reload, claimed = null) {
  if (!ignoredOnes.length) return null;
  return h('details', { class: 'dp-ignores', dataset: { key: `ignored|${p.machine}` } },
    h('summary', { class: 'dp-under-title', text: tp('machines.ignored_n', { n: ignoredOnes.length }) }),
    ignoredLines(p, ignoredOnes, reload, claimed));
}

/** The option "Trust new projects" of a confirmed root of the machine. */
/**
 * @param {InvMachine} p
 * @param {RootIn} r
 * @param {RootOption} o
 */
function trustOption(p, r, o) {
  const msg = h('div', { class: 'inv-msg', role: 'status' });
  return h('div', { class: 'mc-trust' },
    h('label', { class: 'dp-option', title: o.aide },
      choiceSlot(p, o.coche, { kind: 'trusted_root', key: r.path },
        tp('machines.trust_new_under', { libelle: o.libelle, racine: r.path }), msg),
      h('span', { text: o.libelle })),
    o.note ? h('div', { class: 'dp-note', text: o.note }) : null,
    msg);
}

/**
 * The roots of the machine: each one as an inventory line (confirm, exclude),
 * followed by its option "Trust new projects" when it is confirmed.
 */
/**
 * @param {InvMachine} p
 * @param {RootIn[]} roots
 */
export function rootBlocks(p, roots) {
  const out = [];
  for (const r of roots) {
    out.push(lineInv(p, h('span', { class: 'mono inv-path', text: r.path }), r.state || '',
      { kind: 'root', key: r.path }, tp('machines.root_tip')));
    const option = rootOption(r);
    if (option) out.push(trustOption(p, r, option));
  }
  return out;
}
