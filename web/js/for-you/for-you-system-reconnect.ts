import { api, clear, errorBox, fmtHM, h } from '../core/core.ts';
import { errorInfo, errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { reconnectState, reconnectPaintKey } from './for-you-pure.ts';
import { choiceBlock } from './for-you-system-choices.ts';

export type Routes = import('../../../tests/front/types/api.generated.js').Routes;
export type ReconnectStream = import('./for-you-sections-pure.ts').ReconnectStream;
/** instruction is read at runtime but omitted from the generated server type. */
export type Disconnection = NonNullable<import('./for-you-sections-pure.ts').Payload['disconnections']>[number] & {instruction?: string};
export type Reconnection = {d: Disconnection, stream: ReconnectStream | null, code: string,
  timer: ReturnType<typeof setInterval> | null, inFlight: boolean, done: () => void,
  held: {id: string|null, reason: string},
  error: unknown, zone: string, removable: boolean};
export type ReconnectTarget = Pick<Disconnection, 'id'|'machine_id'|'tool'|'machine'> & Partial<Disconnection>;
export type ReconnectHost = {zone: string, removable: boolean};
const ptReco: Map<string, Reconnection> = new Map();

const REMOVE = () => ({ id: 'removed', label: tp('pt.removed_btn'), detail: tp('pt.removed_tip') });

function stateReco(d: ReconnectTarget, host: ReconnectHost) {
  let s = ptReco.get(host.zone);
  if (!s) {
    // Server declares reconnect as string but sends a stream object at runtime.
    const stream = ((d.reconnect || null as unknown) as ReconnectStream | null);
    s = { ...host, d: d as Disconnection, stream, code: '', timer: null, inFlight: false, error: null, done: () => {}, held: { id: null, reason: '' } };
    ptReco.set(host.zone, s);
  }
  s.d = d as Disconnection;
  const reconnect = ((d.reconnect as unknown) as ReconnectStream | null);
  if (reconnect && (!s.stream || s.stream.id === reconnect.id)) s.stream = reconnect;
  return s;
}

/** The reconnect steps of a disconnected tool, inside its card. */
export function reconnectZone(d: ReconnectTarget, done: () => void,
  host: ReconnectHost = { zone: `.pt-fr-sys[data-aid="${d.id}"] .pt-reconnect`, removable: true }): HTMLElement {
  if (!d.reconnectable) {
    const s = { d, done, held: { id: null, reason: '' } };
    return h('div', { class: 'pt-reconnect' }, offer((s as Reconnection), [REMOVE()]));
  }
  const s = stateReco(d, host);
  s.done = done;
  const zone = h('div', { class: 'pt-reconnect', dataset: { flow: d.id, paint: reconnectPaintKey(s.stream, s.inFlight, s.error) } },
    contentReco(s));
  followReco(s);
  return zone;
}

function offer(s: Reconnection, options: {id: string, label: string, detail?: string}[]) {
  if (s.removable === false) {
    return h('div', { class: 'pt-reco-corps' }, h('button', { class: 'btn small', type: 'button', text: options[0].label,
      disabled: s.inFlight, onclick: () => actionReco(s, () => api('POST', '/api/v3/ui/reconnects', { card: s.d.id })) }));
  }
  const block = choiceBlock(options, { held: s.held, send: async (option) => {
    if (option.id === 'reconnect') {
      await actionReco(s, () => api('POST', '/api/v3/ui/reconnects', { card: s.d.id }));
      return;
    }
    await api('POST', '/api/v3/ui/machines/choices',
      { machine_id: s.d.machine_id, kind: 'tool', key: s.d.tool, state: 'removed' });
    s.done();
  } });
  return h('div', { class: 'pt-reco-corps' }, block.answers, block.side);
}

const flowId = (s: Reconnection) => encodeURIComponent(s.stream?.id ?? '');

function paintReco(s: Reconnection) {
  const z = (document.querySelector(s.zone) as HTMLElement|null);
  if (!z) return;
  const key = reconnectPaintKey(s.stream, s.inFlight, s.error);
  if (z.dataset.paint === key) return;
  z.dataset.paint = key;
  clear(z).appendChild(contentReco(s));
}

function followReco(s: Reconnection) {
  const e = reconnectState(s.stream, s.d.machine);
  if (!e.follow) {
    const finished = !s.removable && !!s.timer && e.view === 'fait';
    clearInterval(s.timer ?? undefined);
    s.timer = null;
    if (finished) s.done();
    return;
  }
  if (s.timer) return;
  s.timer = setInterval(async () => {
    if (!document.querySelector(s.zone)) {
      clearInterval(s.timer ?? undefined);
      s.timer = null;
      return;
    }
    try {
      const view: Routes['GET /api/v3/ui/reconnects/{stream_id}'] = await api('GET', `/api/v3/ui/reconnects/${flowId(s)}`);
      s.stream = view;
      s.error = null;
    } catch (err) {
      if (errorInfo(err).status === 404) s.stream = null;
      else s.error = err;
    }
    followReco(s);
    paintReco(s);
  }, 2000);
}

async function actionReco(s: Reconnection, run: () => Promise<ReconnectStream>) {
  if (s.inFlight) return;
  s.inFlight = true;
  s.error = null;
  paintReco(s);
  try {
    s.stream = await run();
  } catch (err) {
    s.error = err;
  }
  s.inFlight = false;
  followReco(s);
  paintReco(s);
}

function contentReco(s: Reconnection): HTMLElement {
  const e = reconnectState(s.stream, s.d.machine);
  const z = h('div', { class: 'pt-reco-corps' });
  if (e.view === 'bouton') {
    if (e.line) z.appendChild(h('p', { class: 'pt-compact-line' + (e.error ? ' pt-reco-echec' : ''),
      text: e.line }));
    z.appendChild(offer(s, [{ id: 'reconnect', label: e.button || tp('pt.reco_btn') }, ...(s.removable ? [REMOVE()] : [])]));
  } else if (e.view === 'lien') {
    z.appendChild(h('p', { class: 'pt-compact-line' },
      e.code ? '1. ' : '', tp('pt.reco_open_intro'),
      h('a', { href: s.stream?.url, target: '_blank', rel: 'noopener noreferrer', class: 'pt-reco-link',
        text: tp('pt.reco_open_link') })));
    if (s.stream?.user_code) {
      z.appendChild(h('p', { class: 'pt-compact-line' }, tp('pt.reco_type_code'),
        h('code', { text: s.stream?.user_code })));
    }
    if (e.code) {
      const field = h('input', { type: 'text', class: 'pt-reco-code', autocomplete: 'off',
        spellcheck: 'false', autocapitalize: 'off', 'aria-label': tp('pt.reco_code_aria'),
        placeholder: tp('pt.reco_code_ph'), maxlength: '600' });
      field.value = s.code;
      const send = () => {
        const code = field.value;
        s.code = '';
        field.value = '';
        if (!code.trim()) return;
        actionReco(s, () => api('POST', `/api/v3/ui/reconnects/${flowId(s)}/code`,
          { code }));
      };
      field.addEventListener('input', () => { s.code = field.value; });
      field.addEventListener('keydown', (ev: KeyboardEvent) => { if (ev.key === 'Enter') send(); });
      z.appendChild(h('div', { class: 'pt-compact-actions pt-reco-saisie' },
        h('span', { text: tp('pt.reco_step2') }), field,
        h('button', { class: 'btn primary', type: 'button', text: s.inFlight ? tp('pt.reco_sending') : tp('pt.reco_submit'), disabled: s.inFlight,
          onclick: send })));
    } else if (e.line) {
      z.appendChild(h('p', { class: 'pt-compact-line', text: e.line }));
    }
  } else {
    z.appendChild(h('p', { class: 'pt-compact-line' + (e.view === 'fait' ? ' pt-reco-ok' : ''),
      text: e.line }));
  }
  if (e.cancel) {
    z.appendChild(h('div', { class: 'pt-compact-actions' },
      h('button', { class: 'link', type: 'button', text: tp('common.cancel'), disabled: s.inFlight,
        onclick: () => actionReco(s, () => api('POST',
          `/api/v3/ui/reconnects/${flowId(s)}/cancel`, {})) })));
  }
  if (s.stream && s.stream.expires_on && e.view === 'lien') {
    z.appendChild(h('div', { class: 'pt-qmeta', text: tp('pt.reco_link_until', { time: fmtHM.format(new Date(s.stream.expires_on)) }) }));
  }
  if (s.error && errorStatus(s.error) !== 401) z.appendChild(errorBox(s.error));
  return z;
}

