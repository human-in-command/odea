
import { $, $$, clear, h } from '../core/core.ts';
import { attachmentsZone, wireRepo } from '../attachments/attachments.ts';
import { pendingAttachments, readableSize, SIZE_MAX } from '../attachments/attachments-pure.ts';
import type { PendingFile } from '../attachments/attachments-composer.ts';
import { forAgents, forPicker, forTargets, forValue, lengthWarning, loadPresets,
  presetsBus, zoneEmojis } from '../composer/composer.ts';
import { t as tr } from '../i18n/i18n.ts';
import { noticeText, tp } from '../i18n/i18n-pure.ts';
import { presetsPanel } from '../composer/presets-ui.ts';
import { resolveReplyTarget, withQuote } from '../composer/quote-pure.ts';
import { zoneSecret } from '../messages/secret.ts';
import { clearDraftAfter, rowSignature, shortcutRow } from '../composer/shortcuts-pure.ts';
import { sketchZone } from '../composer/sketch.ts';
import { ic, keepThread, threadDraft } from './thread-prefs.ts';
import { replyBanner } from './thread-quote.ts';
import { postFromComposer } from './thread-send.ts';


export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type SendContext = import('./thread-send.ts').SendContext;
export type Participant = NonNullable<ThreadDetail['participants']>[number];
export type Author = Parameters<typeof resolveReplyTarget>[0];
export type ComposerZone = HTMLElement & {
  __layout: () => void,
  __adjust: () => void,
  __dropFiles: (files: FileList|File[]) => void,
  __updateReply: () => void,
  __targetAuthor: (author: Author) => void,
  __updateParticipants: (participants: Participant[]|null) => void,
};
export type Shortcut = ReturnType<typeof shortcutRow>[number];

const composerWaiting = pendingAttachments<PendingFile>();

function draftArea(t: ThreadDetail) {
  const ta = (h('textarea', { class: 'cmp-text', rows: '1',
    'aria-label': tp('fil.message_aria') }) as HTMLTextAreaElement);
  ta.value = threadDraft(t.id);
  const warning = lengthWarning(ta);
  const adjust = () => {
    if (!ta.isConnected) return;
    if (!ta.value) {
      if (ta.style.height) ta.style.height = '';
      return;
    }
    ta.style.height = 'auto';
    ta.style.height = `${Math.min(ta.scrollHeight + 2, Math.round(innerHeight * 0.4))}px`;
  };
  ta.addEventListener('input', () => { keepThread(t.id, ta.value); adjust(); });
  return { ta, warning, adjust };
}

function targetPicker(t: ThreadDetail) {
  let currentParticipants = t.participants || [];
  const activeTargets = () => (
    forTargets(currentParticipants) as Array<Participant & {ended_at?: string|null, departed_at?: string|null}>).filter((p) => !p.session_ended_at && !p.ended_at && !p.departed_at);
  forAgents.set(t.id, Promise.resolve(activeTargets()));
  const forWhom = forPicker(t.id);
  const warningBox = h('div', { class: 'cmp-warning', role: 'note' });
  const updateWarning = () => {
    const v = forWhom.sel.value;
    const lines = activeTargets()
      .filter((p) => p.warning_code && (!v || forValue(p) === v))
      .map((p) => h('div', { text: `⚠ ${noticeText(p.warning_code || '')}` }));
    clear(warningBox).append(...lines);
  };
  forWhom.sel.addEventListener('change', updateWarning);
  updateWarning();
  const targetAuthor = (author: Author) => {
    const targets = activeTargets();
    if (forWhom.refill) forWhom.refill(targets);
    const chosen = resolveReplyTarget(author, targets.map(forValue));
    if (forWhom.choose) forWhom.choose(chosen);
    updateWarning();
  };
  const targetsSig = (targets: Participant[]) => JSON.stringify(targets.map((p) => [
    forValue(p), p.name || '', p.session_role || '', p.repo || '', p.warning_code || '',
  ]));
  let lastTargetsSig = targetsSig(activeTargets());
  const updateParticipants = (participants: Participant[]|null) => {
    currentParticipants = participants || [];
    const targets = activeTargets();
    const nextSig = targetsSig(targets);
    if (nextSig === lastTargetsSig) return;
    lastTargetsSig = nextSig;
    forAgents.set(t.id, Promise.resolve(targets));
    if (forWhom.refill) forWhom.refill(targets);
    updateWarning();
  };
  return { forWhom, warningBox, targetAuthor, updateParticipants };
}

function composerTools(t: ThreadDetail, ta: HTMLTextAreaElement, status: HTMLElement) {
  let sketch: ReturnType<typeof sketchZone>|null = null;
  const attachments = attachmentsZone(status, null, {
    onEditImage: (entry) => { if (sketch) sketch.editPending(entry); },
    pending: composerWaiting.of(t.id),
  });
  sketch = sketchZone({ attachments, focusText: () => ta.focus() });
  return { attachments, sketch, secret: zoneSecret(t.id) };
}

function shortcutsRow(management: ReturnType<typeof presetsPanel>, send: (content: string, btn: HTMLButtonElement, keepDraft: boolean) => void) {
  const row = h('div', { class: 'cmp-shortcuts', role: 'group', 'aria-label': tp('fil.shortcuts') });
  let fingerprint = '';
  const moreButton = () => {
    const more = h('button', { class: 'btn small pt-more', type: 'button', text: '+',
      'aria-label': tp('fil.presets_aria'), 'aria-expanded': String(!management.panel.hidden),
      title: tp('fil.presets_tip') });
    more.addEventListener('click', () => {
      if (management.panel.hidden) management.open(); else management.close();
      more.setAttribute('aria-expanded', String(!management.panel.hidden));
    });
    return more;
  };
  const shortcutButton = (it: Shortcut) => {
    const b = (h('button', { class: 'btn small cmp-rac', type: 'button',
      text: it.label,
      title: tp('fil.send_preset_tip') }) as HTMLButtonElement);
    b.addEventListener('click', () => send(it.content || '', b, !clearDraftAfter()));
    return b;
  };
  const drawRow = (presets: unknown) => {
    const items = shortcutRow(presets);
    const sig = rowSignature(items);
    if (sig === fingerprint) return;
    fingerprint = sig;
    clear(row);
    for (const it of items) row.appendChild(it.type === 'plus' ? moreButton() : shortcutButton(it));
  };
  drawRow([]);
  let seen = false;
  const quit = presetsBus.subscribe((items: unknown) => {
    if (row.isConnected) seen = true; else if (seen) { quit(); return; }
    drawRow(items);
  });
  loadPresets().then(drawRow, () => {});
  return row;
}

function wireSend(ctx: SendContext, send: HTMLButtonElement, { sketch, attachments }: ReturnType<typeof composerTools>, reply: ReturnType<typeof replyBanner>) {
  const { t, ta } = ctx;
  send.addEventListener('click', async () => {
    if (sketch && sketch.hasUnsentContent()) {
      send.disabled = true;
      try { await sketch.attach(); } finally { send.disabled = false; }
    }
    const c = ta.value.trim();
    if (!c && !attachments.count()) { ta.focus(); return; }
    if (attachments.count()) {
      send.disabled = true;
      const ok = await attachments.send(t.id);
      send.disabled = false;
      if (!ok) return;
    }
    if (c) {
      const r = reply.current();
      const content = r && r.citation != null ? withQuote(r.citation, c) : c;
      postFromComposer(ctx, content, { btn: send, keepDraft: false, typed: c, replyTo: r && r.message_id,
        keepPosition: !!(r && r.citation != null) }).then((ok) => {
        if (ok && r) reply.drop();
      });
    }
  });
  ta.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); send.click(); }
  });
}

function moreTray(zoneOf: () => HTMLElement) {
  const more = h('button', { class: 'cmp-more', type: 'button', 'aria-expanded': 'false',
    'aria-label': tp('fil.more_aria'),
    title: tp('fil.more_tip') }, ic('plus'));
  const tray = h('div', { class: 'cmp-tray', hidden: true });
  const toggle = (open: boolean) => {
    tray.hidden = !open;
    zoneOf().classList.toggle('more-open', open);
    more.setAttribute('aria-expanded', String(open));
  };
  more.addEventListener('click', () => toggle(tray.hidden));
  return { more, tray, toggle };
}

const THUMB_INPUT = '(max-width: 899px)';
const thumbMq = matchMedia(THUMB_INPUT);
thumbMq.addEventListener('change', () => {
  ($$('.composer') as ComposerZone[]).forEach((z) => { if (z.__layout) z.__layout(); });
});

function composerLayout({ ta, send, row, forWhom, tools, emojis, more, management }: { ta: HTMLTextAreaElement, send: HTMLElement, row: HTMLElement, forWhom: HTMLElement, tools: ReturnType<typeof composerTools>, emojis: ReturnType<typeof zoneEmojis>, more: ReturnType<typeof moreTray>, management: ReturnType<typeof presetsPanel> }) {
  const { attachments, sketch, secret } = tools;
  const manageRac = h('button', { class: 'cmp-tool cmp-rac-manage', type: 'button',
    title: tp('fil.presets_tip') }, ic('eclair'), h('span', { text: tr('threads.shortcuts') }));
  manageRac.addEventListener('click', () => { if (management.panel.hidden) management.open(); else management.close(); });
  const kbd = h('span', { class: 'cmp-kbd', text: 'Ctrl ⏎', title: 'Ctrl + Enter' });
  const topRac = h('div', { class: 'cmp-rac-top' });
  const bar = h('div', { class: 'cmp-bar' });
  const box = h('div', { class: 'cmp-box' });
  const thumb = () => {
    clear(topRac);
    clear(more.tray).append(h('div', { class: 'cmp-pl-l' }, forWhom),
      h('div', { class: 'cmp-pl-g' }, attachments.button, sketch.button, secret.bouton),
      h('div', { class: 'cmp-pl-r' }, h('span', { class: 'cmp-kicker', text: tr('threads.shortcuts') }), row));
    clear(bar);
    clear(box).append(more.more, emojis.wrap, ta, send, attachments.list);
    ta.placeholder = tr('threads.compose_ph_short');
  };
  const desktop = () => {
    more.toggle(false);
    clear(more.tray);
    clear(topRac).append(row);
    clear(bar).append(forWhom, emojis.wrap, attachments.button, sketch.button, secret.bouton, manageRac,
      h('span', { class: 'pt-fill' }), kbd, send);
    clear(box).append(ta, attachments.list, bar);
    ta.placeholder = tr('threads.compose_ph');
  };
  return { topRac, box, place: () => { if (thumbMq.matches) thumb(); else desktop(); } };
}

export function compose(t: ThreadDetail, { getTrackingThread, goAtBottom }: Pick<SendContext, 'getTrackingThread'|'goAtBottom'>): ComposerZone {
  const status = h('div', { class: 'cmp-stat', role: 'status' });
  const { ta, warning, adjust } = draftArea(t);
  const send = (h('button', { class: 'btn primary cmp-send', type: 'button',
    'aria-label': tr('pt.send'), title: `${tr('pt.send')} (Ctrl + Enter)` },
  ic('envoi'), h('span', { class: 'cmp-send-t', text: tr('pt.send') })) as HTMLButtonElement);
  const { forWhom, warningBox, targetAuthor, updateParticipants } = targetPicker(t);
  const tools = composerTools(t, ta, status);
  const { attachments, sketch, secret } = tools;
  const reply = replyBanner(t.id, ta);
  let zone: ComposerZone;
  const more = moreTray(() => zone);
  const ctx: SendContext = { t, ta, status, warning, adjust, target: forWhom.sel, getTrackingThread, goAtBottom,
    toggleTray: more.toggle };
  const management = presetsPanel();
  const row = shortcutsRow(management, (content, btn, keepDraft) => postFromComposer(ctx, content, { btn, keepDraft }));
  wireSend(ctx, send, tools, reply);
  const emojis = zoneEmojis(ta, () => { keepThread(t.id, ta.value); warning.refresh(); adjust(); });
  const layout = composerLayout({ ta, send, row, forWhom, tools, emojis, more, management });
  zone = (h('div', { class: 'composer', dataset: { fil: String(t.id) } }, more.tray,
    management.panel, reply.el, layout.topRac, sketch.envelope, layout.box, secret.panneau, warning, warningBox,
    status, attachments.input) as ComposerZone);
  zone.__layout = () => {
    emojis.close();
    layout.place();
    adjust();
  };
  zone.__layout();
  attachments.wire(ta, zone);
  zone.__dropFiles = (files) => attachments.add(files, false);
  zone.__updateReply = reply.update;
  zone.__targetAuthor = targetAuthor;
  zone.__adjust = adjust;
  zone.__updateParticipants = updateParticipants;
  reply.update();
  return zone;
}

function openThreadInput(): ComposerZone|null {
  const z = ($('#view-threads.on #thread-main .composer') as ComposerZone|null);
  return z && !z.closest('[inert]') ? z : null;
}
const threadVeil = h('div', { class: 'start-veil', hidden: true, 'aria-hidden': 'true' },
  h('div', { class: 'start-veil-c' }, ic('ajout'), h('b', { class: 'dep-voile-t' }),
    h('span', { text: tp('fil.any_file', { taille: readableSize(SIZE_MAX) }) })));
wireRepo({
  veil: threadVeil,
  accept: () => openThreadInput(),
  describe: (z) => {
    if (z === true) return;
    $('.dep-voile-t', threadVeil).textContent = tp('fil.drop_to_attach', { n: z.dataset.fil });
  },
  deposit: (z, files: File[]) => { if (z !== true) z.__dropFiles(files); },
});
