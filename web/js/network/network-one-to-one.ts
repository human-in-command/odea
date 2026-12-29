
import { $, HUMAN_TYPE, all, api, clear, doSessionName, errorBox, h, navigate, sessionAddress } from '../core/core.ts';
import { openDialog } from '../core/dialog.ts';
import { current } from '../shell/state.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { hideTip } from './network-tips.ts';
import { humLabel } from './network-names.ts';
import { oneToOneRequest } from './network-one-to-one-pure.ts';
import { noticeText, tp } from '../i18n/i18n-pure.ts';
import type { Reply, UiOverviewSession } from '../../../tests/front/types/api.generated.js';

type ThreadListReply = Reply<'GET /api/v3/threads'>;
export type OneToOneSession = Partial<UiOverviewSession> & { agent_handle: string };

const graph = sharedGraph as unknown as { humains?: Array<Parameters<typeof humLabel>[0]> };

let oneDialogCtrl: ReturnType<typeof openDialog> | null = null;

export function closeDialogOneForOne() {
  if (!oneDialogCtrl) return;
  const ctrl = oneDialogCtrl;
  oneDialogCtrl = null;
  ctrl.close({ restoreFocus: true });
}

// One-shot read of open threads; Network only tracks the active period.
async function oneToOneThread(s: OneToOneSession) {
  const r = await all('/api/v3/threads?state=open') as { items: ThreadListReply['items'] };
  return (r.items || []).find((t) => {
    const ps = t.participants || [];
    return ps.length === 2
      && ps.some((p) => p.agent_type === HUMAN_TYPE)
      && ps.some((p) => p.agent_type !== HUMAN_TYPE && p.handle === s.agent_handle
        && (s.code ? p.session_code === s.code : !p.session_code));
  }) || null;
}

let oneForProgressInOne = false;
// Unreadable thread list must not block opening the dialog; server still validates.
export async function oneProposeForOne(s: OneToOneSession | null | undefined) {
  if (!s || !s.agent_handle || oneForProgressInOne) return;
  oneForProgressInOne = true;
  let existing = null;
  try { existing = await oneToOneThread(s); }
  catch (err) {
    const e = err as { status?: number };
    if (e.status === 401) { oneForProgressInOne = false; return; }
  }
  oneForProgressInOne = false;
  if (current !== 'reseau') return;
  if (existing) { navigate(`/threads/${existing.id}`); return; }
  openDialogOneForOne(s);
}

function openDialogOneForOne(s: OneToOneSession) {
  closeDialogOneForOne();
  dispatchEvent(new Event('odea:network-one2one'));
  const name = doSessionName(s);
  const address = sessionAddress(s);
  const terminated = s.state === 'ended';
  const status = h('div', { class: 'cmp-stat', role: 'status' });
  const input = h('input', { class: 'close-text', type: 'text', maxlength: '200',
    value: `${humLabel((graph.humains || [])[0]) || tp('net.me')} ↔ ${name}`,
    placeholder: tp('net.one2one_ph'), 'aria-label': tp('net.one2one_aria') }) as HTMLInputElement;
  const open = h('button', { class: 'btn primary', type: 'button', text: tp('net.open_thread_btn') }) as HTMLButtonElement;
  const cancel = h('button', { class: 'btn', type: 'button', text: tp('presets.cancel') }) as HTMLButtonElement;
  if (terminated) { open.disabled = true; input.disabled = true; }
  const card = h('div', { class: 'one2one card' },
    h('div', { class: 'section-title' }, h('span', { text: tp('net.one2one_title', { nom: name }) }),
      h('span', { class: 'sub', text: tp('net.one2one_len') })),
    input,
    terminated ? h('div', { class: 'warn-line',
      text: tp('net.one2one_ended') })
      : s.warning_code ? h('div', { class: 'warn-line', text: noticeText(s.warning_code) }) : null,
    h('div', { class: 'cmp-act' },
      terminated ? null : h('span', { class: 'cmp-hint', text: tp('net.one2one_hint', { adresse: address }) }),
      h('span', { class: 'pt-fill' }), cancel, open),
    status);
  // Dismiss tap tooltip so it does not linger under the dialog card.
  hideTip();
  oneDialogCtrl = openDialog({
    role: 'dialog',
    modal: false,
    label: tp('net.one2one_dlg_aria', { nom: name }),
    mountTo: $('#graph-wrap'),
    panelEl: card,
    closeOnOutsideClick: false,
    initialFocus: null,
    onClose: () => { oneDialogCtrl = null; },
  });
  if (!terminated) { input.focus(); input.select(); } else cancel.focus();
  cancel.addEventListener('click', closeDialogOneForOne);
  input.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter') { ev.preventDefault(); open.click(); }
  });
  open.addEventListener('click', async () => {
    if (open.disabled) return;
    const subject = input.value.trim();
    // Guard programmatic paste beyond maxlength.
    if (subject.length < 3 || subject.length > 200) {
      clear(status).appendChild(h('div', { class: 'error-line', role: 'alert',
        text: subject ? tp('net.one2one_too_long')
          : tp('net.one2one_too_short') }));
      input.focus();
      return;
    }
    open.disabled = true;
    try {
      const view = await api('POST', '/api/v3/ui/threads', oneToOneRequest(subject, address)) as Reply<'POST /api/v3/ui/threads'>;
      closeDialogOneForOne();
      navigate(`/threads/${view.id}`);
    } catch (err) {
      const e = err as { status?: number };
      if (e.status !== 401) clear(status).appendChild(errorBox(err));
      open.disabled = false;
    }
  });
}
