
import { api, errorBox, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { answering, browserSystem, canReconnect, canReturn, newcomer, reconnectSystem, windowsFile } from './machine-connect-pure.ts';
import type { MachineRow, WindowsFile } from './machine-connect-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import type { Apiv3MachinesOverviewResponse, UiInstallationCodeResponse } from '../../../tests/front/types/api.generated.js';

export type ViewLite = {
  redraw: () => void,
  reload: () => Promise<void> | void,
};
export type View = ViewLite & {machines: () => MachineRow[]};
export type ConnectState = {
  machine: string | null | undefined,
  code: {data: UiInstallationCodeResponse, end: number} | null,
  busy: boolean,
  error: Parameters<typeof errorBox>[0] | null,
  view?: ViewLite | null,
  system?: string | null,
  before?: string[],
};

// Poll every 5s (4s timeout) while panel is open; stops with the 10-min code.
const LOOK_EVERY_MS = 5000;
const LOOK_TIMEOUT_MS = 4000;

let current: ConnectState | null = null;
let timer: number | null = null;
let lookedAt = 0;
let looking = false;

const idOf = (machine: string | null | undefined) => (machine === null ? 'machine-connect'
  : `reconnect-${String(machine).replace(/[^A-Za-z0-9_-]/g, '_')}`);
const mmss = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
const left = (s: ConnectState | null) => (s && s.code ? Math.max(0, Math.round((s.code.end - Date.now()) / 1000)) : 0);

function stopTimer() { if (timer !== null) clearInterval(timer); timer = null; }

function closePanel() { current = null; stopTimer(); }

async function prepare(view: ViewLite) {
  const state = current;
  if (!state || state.busy) return;
  state.busy = true;
  state.error = null;
  state.view = view;
  try {
    const data: UiInstallationCodeResponse = await api('POST', '/api/v3/ui/installations',
      state.machine === null ? {} : { machine: state.machine });
    state.code = { data, end: Date.now() + data.expires_in * 1000 };
  } catch (err) {
    if (errorStatus(err) !== 401) state.error = err;
  }
  state.busy = false;
  if (current !== state) return;  // closed, or opened on another machine meanwhile
  if (state.code && !timer) timer = setInterval(tick, 1000);
  if (state.view) state.view.redraw();
}

function tick() {
  const state = current;
  if (!state) { stopTimer(); return; }
  const s = left(state);
  if (!s) {
    state.code = null;
    stopTimer();
    if (state.view) state.view.redraw();
    return;
  }
  const box = document.getElementById(idOf(state.machine));
  const rest = box && box.querySelector('.inst-rest');
  if (rest) rest.textContent = tp('admin.valid_for', { duree: mmss(s) });
  const seen = box && box.offsetParent !== null && document.visibilityState === 'visible';
  if (seen && !looking && Date.now() - lookedAt >= LOOK_EVERY_MS) look(state);
}

async function look(state: ConnectState) {
  looking = true;
  lookedAt = Date.now();
  try {
    const data: Apiv3MachinesOverviewResponse = await api('GET', '/api/v3/machines', undefined, { delayMs: LOOK_TIMEOUT_MS });
    const came = state.machine === null ? newcomer(data.machines, state.before || [])
      : answering(data.machines).some((m) => m === state.machine);
    if (current === state && came && state.view) await state.view.reload();
  } catch (e) { /* a missed look: the next one starts again */ }
  looking = false;
}

function download(file: WindowsFile) {
  const url = URL.createObjectURL(new Blob([file.content], { type: 'application/octet-stream' }));
  const a = h('a', { href: url, download: file.name });
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

async function copy(pre: HTMLElement, status: HTMLElement) {
  const text = pre.textContent || '';
  try {
    await navigator.clipboard.writeText(text);
    status.textContent = tp('admin.copied');
    return;
  } catch (e) { /* not a secure context: fallback below */ }
  const r = document.createRange(); r.selectNodeContents(pre);
  const sel = window.getSelection();
  if (sel) { sel.removeAllRanges(); sel.addRange(r); }
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
  status.textContent = ok ? tp('admin.copied') : tp('admin.selected_copy_manually');
}

function commandLine(title: string, text: string) {
  const pre = h('pre', { class: 'inst-cmd', text: text });
  const status = h('span', { class: 'faint inst-copie', role: 'status' });
  return h('div', { class: 'inst-line' },
    h('div', { class: 'inst-os', text: title }),
    pre,
    h('div', { class: 'actions' },
      h('button', { class: 'btn small', type: 'button', text: tp('common.copy'),
        onclick: () => copy(pre, status) }),
      status));
}

function gesture(system: string | null | undefined, name: string | undefined, data: UiInstallationCodeResponse) {
  const step = (key: string) => h('p', { class: 'mc-reconnect-step', text: tp(key) });
  const commands: Record<string, string> = data.commands || {};
  const unix = commands.unix;
  const windows = commands.windows;
  if (system === 'windows') {
    const file = windowsFile(name || '', windows);
    const line = [step('reconnect.step_powershell'), commandLine('PowerShell', windows)];
    if (!file) return line;
    return [step('reconnect.step_file'),
      h('div', { class: 'actions' }, h('button', { class: 'btn primary', type: 'button',
        dataset: { key: `reconnect-file|${name}` }, text: tp('reconnect.download'), onclick: () => download(file) })),
      h('p', { class: 'faint hint', text: tp('reconnect.windows_warning') }),
      h('details', { class: 'mc-reconnect-line', dataset: { key: `reconnect-line|${name}` } },
        h('summary', { text: tp('reconnect.or_line') }), line)];
  }
  if (system) return [step(`reconnect.step_${system}`), commandLine(tp('reconnect.terminal'), unix)];
  return [step('reconnect.step_any'), commandLine('Linux, macOS', unix), commandLine('Windows (PowerShell)', windows)];
}

function panelActions(state: ConnectState, view: ViewLite, waiting: boolean = false, closable: boolean = true) {
  return h('div', { class: 'actions inst-actions' },
    state.code && waiting ? h('span', { class: 'faint', role: 'status', text: tp('reconnect.waiting') }) : null,
    state.code ? h('span', { class: 'inst-rest', text: tp('admin.valid_for', { duree: mmss(left(state)) }) })
      : state.busy ? null : h('button', { class: 'btn small', type: 'button', text: tp('reconnect.prepare'),
        onclick: () => { prepare(view); view.redraw(); } }),
    closable ? closeButton(view) : null);
}

function closeButton(view: ViewLite) {
  return h('button', { class: 'btn small', type: 'button', text: tp('common.close'),
    onclick: () => { closePanel(); view.redraw(); } });
}

const SYSTEMS = { windows: 'Windows', macos: 'Mac', linux: 'Linux' };

export function connectButton(view: View) {
  const open = !!current && current.machine === null;
  return h('button', { class: 'btn primary', type: 'button', text: tp('connect.button'),
    'aria-expanded': String(open), 'aria-controls': idOf(null), dataset: { key: 'machine-connect' },
    onclick: () => {
      closePanel();
      if (!open) {
        current = { machine: null, code: null, busy: false, error: null,
          system: browserSystem(navigator), before: answering(view.machines()) };
        if (current.system !== 'phone') prepare(view);
      }
      view.redraw();
    } });
}

export function connectPanel(view: View, nTools: (p: MachineRow) => number) {
  const state = current;
  if (!state || state.machine !== null) return null;
  state.view = view;
  const box = (...content: unknown[]) => h('section', { class: 'card mc-reconnect mc-connect', id: idOf(null),
    'aria-label': tp('connect.button') }, content);
  if (state.system === 'phone') {
    return box(h('p', null, h('b', { text: tp('connect.phone') })),
      commandLine(tp('connect.address'), location.origin), h('div', { class: 'actions inst-actions' }, closeButton(view)));
  }
  const came = newcomer(view.machines(), state.before || []);
  if (came) {
    state.code = null;
    stopTimer();
    const n = nTools(came);
    return box(h('div', { class: 'ok-line', role: 'status', text: [tp('connect.came', { machine: came.machine }),
      n ? tn('connect.tools', n) : null].filter(Boolean).join(' ') }), closeButton(view));
  }
  return box(connectSteps(state, view, true));
}

function connectSteps(state: ConnectState, view: ViewLite, closable: boolean) {
  return [
    h('div', { class: 'mc-connect-systems', role: 'group', 'aria-label': tp('connect.which') },
      h('b', { text: tp('connect.which') }),
      Object.entries(SYSTEMS).map(([key, name]) => h('button', { class: 'btn small', type: 'button', text: name,
        'aria-pressed': String(state.system === key), dataset: { key: `machine-connect|${key}` },
        onclick: () => { state.system = key; view.redraw(); } }))),
    state.code ? gesture(state.system, 'connect', state.code.data) : null,
    state.error ? errorBox(state.error) : null,
    panelActions(state, view, true, closable)];
}

export function connectInline(view: ViewLite) {
  if (!current || current.machine !== null) {
    closePanel();
    current = { machine: null, code: null, busy: false, error: null,
      system: browserSystem(navigator), before: [] };
    if (current.system !== 'phone') prepare(view);
  }
  const state = current;
  state.view = view;
  if (state.system === 'phone') {
    return h('div', { id: idOf(null) }, h('p', null, h('b', { text: tp('connect.phone') })),
      commandLine(tp('connect.address'), location.origin));
  }
  return h('div', { id: idOf(null), class: 'mc-connect' }, connectSteps(state, view, false));
}

export const stopConnect = closePanel;

export function reconnectButton(p: MachineRow, view: ViewLite) {
  if (!canReconnect(p)) return null;
  const open = !!current && current.machine === p.machine;
  return h('button', { class: 'btn small mc-reconnect-b', type: 'button', text: tp('reconnect.button'),
    'aria-label': tp('reconnect.button_aria', { machine: p.machine }), 'aria-expanded': String(open),
    'aria-controls': idOf(p.machine), dataset: { key: `reconnect|${p.machine}` },
    onclick: () => toggleReconnect(p, view) });
}

export function toggleReconnect(p: MachineRow, view: ViewLite) {
  const open = !!current && current.machine === p.machine;
  closePanel();
  if (!open) {
    current = { machine: p.machine, code: null, busy: false, error: null };
    prepare(view);
  }
  view.redraw();
}

export function returnControl(m: MachineRow & {name?: string}, view: ViewLite) {
  if (!canReturn(m)) return { button: null, panel: null };
  const p = { machine: m.name, kind: m.kind, mine: true, retired: true } as MachineRow;
  return { button: reconnectButton(p, view), panel: reconnectPanel(p, view) };
}

export function reconnectPanel(p: MachineRow, view: ViewLite) {
  const state = current;
  if (!state || state.machine !== p.machine) return null;
  state.view = view;
  const back = !!(p.connector && p.connector.alive);
  if (back) { state.code = null; stopTimer(); }
  const box = (...content: unknown[]) => h('section', { class: 'mc-reconnect', id: idOf(p.machine),
    'aria-label': tp('reconnect.button_aria', { machine: p.machine }) }, content);
  if (back) {
    return box(h('div', { class: 'ok-line', role: 'status', text: tp('reconnect.back', { machine: p.machine }) }), closeButton(view));
  }
  if (p.retired) {
    return box(
      h('p', { class: 'mc-reconnect-lead' }, h('b', { text: tp('reconnect.returns', { machine: p.machine }) }),
        state.code ? [' ', h('span', { class: 'faint', role: 'status', text: tp('reconnect.waiting') })] : null),
      h('p', { class: 'mc-reconnect-else', text: tp('reconnect.on_machine', { machine: p.machine }) }),
      state.code ? gesture(reconnectSystem(p), p.machine, state.code.data) : null,
      state.error ? errorBox(state.error) : null,
      panelActions(state, view));
  }
  const cut = !!p.access_cut;   // switching it on is not enough
  return box(
    h('p', { class: 'mc-reconnect-lead' }, h('b', { text: tp(cut ? 'reconnect.access_cut' : 'reconnect.turn_on', { machine: p.machine }) }),
      state.code ? [' ', h('span', { class: 'faint', role: 'status', text: tp('reconnect.waiting') })] : null),
    h('p', { class: 'mc-reconnect-else', text: tp(cut ? 'reconnect.give_back' : 'reconnect.still_absent', { machine: p.machine }) }),
    state.code ? gesture(reconnectSystem(p), p.machine, state.code.data) : null,
    state.error ? errorBox(state.error) : null,
    panelActions(state, view));
}
