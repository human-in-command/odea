/*
 * Odea v2 — thread-composer.js:
 * Bottom message composer for an open thread: draft persistence, presets shortcuts,
 * emoji/attachment/sketch/secret tools, the "To" selector, the layout for thumb or desktop,
 * and the full-page file drop overlay. Sending lives in thread-send.js, the pending reply in
 * thread-quote.js.
 *
 * Native ES module, no build tool; imports thread-prefs.js, thread-quote.js and
 * thread-send.js only.
 */

import { $, $$, clear, h } from '../core/core.js';
import { attachmentsZone, wireRepo } from '../attachments/attachments.js';
import { pendingAttachments, readableSize, SIZE_MAX } from '../attachments/attachments-pure.js';
import { forAgents, forPicker, forTargets, forValue, lengthWarning, loadPresets,
  presetsBus, zoneEmojis } from '../composer/composer.js';
import { t as tr } from '../i18n/i18n.js';
import { noticeText, tp } from '../i18n/i18n-pure.js';
import { presetsPanel } from '../composer/presets-ui.js';
import { resolveReplyTarget, withQuote } from '../composer/quote-pure.js';
import { zoneSecret } from '../messages/secret.js';
import { clearDraftAfter, rowSignature, shortcutRow } from '../composer/shortcuts-pure.js';
import { sketchZone } from '../composer/sketch.js';
import { ic, keepThread, threadDraft } from './thread-prefs.js';
import { prepareAnswerImage, replyBanner } from './thread-quote.js';
import { postFromComposer } from './thread-send.js';

export { prepareAnswerImage };

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {import('./thread-send.js').SendContext} SendContext */
/** @typedef {NonNullable<ThreadDetail['participants']>[number]} Participant */
/** @typedef {Parameters<typeof resolveReplyTarget>[0]} Author */
/**
 * A composer on screen. What the rest of the thread screen asks of it hangs on the element.
 * @typedef {HTMLElement & {
 *   __layout: () => void,
 *   __adjust: () => void,
 *   __dropFiles: (files: FileList|File[]) => void,
 *   __updateReply: () => void,
 *   __targetAuthor: (author: Author) => void,
 *   __updateParticipants: (participants: Participant[]|null) => void,
 * }} ComposerZone
 */
/**
 * A shortcut as `shortcutRow` builds it.
 * @typedef {ReturnType<typeof shortcutRow>[number]} Shortcut
 */

const composerWaiting = pendingAttachments();

/**
 * The writing area, filled with the prefill left by another screen or the kept draft.
 * @param {ThreadDetail} t
 */
function draftArea(t) {
  const ta = /** @type {HTMLTextAreaElement} */ (h('textarea', { class: 'cmp-text', rows: '1',
    'aria-label': tp('fil.message_aria') }));
  let prefill = '';
  try {
    prefill = sessionStorage.getItem(`odea.prefill.${t.id}`) || '';
    if (prefill) sessionStorage.removeItem(`odea.prefill.${t.id}`);
  } catch (e) {}
  ta.value = prefill || threadDraft(t.id);
  if (prefill) {
    keepThread(t.id, prefill);
    requestAnimationFrame(() => { ta.focus(); ta.setSelectionRange(ta.value.length, ta.value.length); });
  }
  const warning = lengthWarning(ta);
  const adjust = () => {
    if (!ta.isConnected) return;
    ta.style.height = 'auto';
    ta.style.height = `${Math.min(ta.scrollHeight + 2, Math.round(innerHeight * 0.4))}px`;
  };
  ta.addEventListener('input', () => { keepThread(t.id, ta.value); adjust(); });
  return { ta, warning, adjust };
}

/**
 * The "To" selector of the thread, with the warnings of the sessions it designates.
 * @param {ThreadDetail} t
 */
function targetPicker(t) {
  let currentParticipants = t.participants || [];
  const activeTargets = () => /** @type {Array<Participant & {ended_at?: string|null, departed_at?: string|null}>} */ (
    forTargets(currentParticipants)).filter((p) => !p.session_ended_at && !p.ended_at && !p.departed_at);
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
  /** @param {Author} author */
  const targetAuthor = (author) => {
    const targets = activeTargets();
    if (forWhom.maj) forWhom.maj(targets);
    const chosen = resolveReplyTarget(author, targets.map(forValue));
    if (forWhom.choose) forWhom.choose(chosen);
    updateWarning();
  };
  /** @param {Participant[]|null} participants */
  const updateParticipants = (participants) => {
    currentParticipants = participants || [];
    const targets = activeTargets();
    forAgents.set(t.id, Promise.resolve(targets));
    if (forWhom.maj) forWhom.maj(targets);
    updateWarning();
  };
  return { forWhom, warningBox, targetAuthor, updateParticipants };
}

/**
 * The attachment, sketch and secret tools of the writing area.
 * @param {ThreadDetail} t
 * @param {HTMLTextAreaElement} ta
 * @param {HTMLElement} status
 */
function composerTools(t, ta, status) {
  /** @type {ReturnType<typeof sketchZone>|null} */
  let sketch = null;
  const attachments = attachmentsZone(status, null, {
    surEditerImage: (/** @type {unknown} */ entry) => { if (sketch) sketch.editerPieceEnAttente(entry); },
    enAttente: composerWaiting.of(t.id),
  });
  sketch = sketchZone({ pieces: attachments, focusTexte: () => ta.focus() });
  return { attachments, sketch, secret: zoneSecret(t.id) };
}

/**
 * The row of preset shortcuts, kept up to date with the presets.
 * @param {ReturnType<typeof presetsPanel>} management
 * @param {(content: string, btn: HTMLButtonElement, keepDraft: boolean) => void} send
 */
function shortcutsRow(management, send) {
  const row = h('div', { class: 'cmp-shortcuts', role: 'group', 'aria-label': tp('fil.shortcuts') });
  let fingerprint = '';
  const moreButton = () => {
    const more = h('button', { class: 'btn small pt-more', type: 'button', text: '+',
      'aria-label': tp('fil.presets_aria'), 'aria-expanded': String(!management.panel.hidden),
      title: tp('fil.presets_tip') });
    more.addEventListener('click', () => {
      if (management.panel.hidden) management.ouvrir(); else management.fermer();
      more.setAttribute('aria-expanded', String(!management.panel.hidden));
    });
    return more;
  };
  /** @param {Shortcut} it */
  const shortcutButton = (it) => {
    const b = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn small cmp-rac', type: 'button',
      text: it.libelle,
      title: tp('fil.send_preset_tip') }));
    b.addEventListener('click', () => send(it.contenu || '', b, !clearDraftAfter()));
    return b;
  };
  /** @param {unknown} presets */
  const drawRow = (presets) => {
    const items = shortcutRow(presets);
    const sig = rowSignature(items);
    if (sig === fingerprint) return;
    fingerprint = sig;
    clear(row);
    for (const it of items) row.appendChild(it.type === 'plus' ? moreButton() : shortcutButton(it));
  };
  drawRow([]);
  let seen = false;
  const quit = presetsBus.abonner((/** @type {unknown} */ items) => {
    if (row.isConnected) seen = true; else if (seen) { quit(); return; }
    drawRow(items);
  });
  loadPresets().then(drawRow, () => {});
  return row;
}

/**
 * What the Send button and Ctrl + Enter do: the sketch in progress joins the message, the
 * attachments leave first, then the text.
 * @param {SendContext} ctx
 * @param {HTMLButtonElement} send
 * @param {ReturnType<typeof composerTools>} tools
 * @param {ReturnType<typeof replyBanner>} reply
 */
function wireSend(ctx, send, { sketch, attachments }, reply) {
  const { t, ta } = ctx;
  send.addEventListener('click', async () => {
    if (sketch && sketch.aContenuEnCours()) {
      send.disabled = true;
      try { await sketch.joindreAuMessage(); } finally { send.disabled = false; }
    }
    const c = ta.value.trim();
    if (!c && !attachments.nombre()) { ta.focus(); return; }
    if (attachments.nombre()) {
      send.disabled = true;
      const ok = await attachments.envoyer(t.id);
      send.disabled = false;
      if (!ok) return;
    }
    if (c) {
      const r = reply.current();
      const content = r && r.citation != null ? withQuote(r.citation, c) : c;
      postFromComposer(ctx, content, { btn: send, keepDraft: false, replyTo: r && r.message_id,
        keepPosition: !!(r && r.citation != null) }).then((ok) => {
        if (ok && r) reply.drop();
      });
    }
  });
  ta.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); send.click(); }
  });
}

/**
 * The "more" button of the thumb layout and the tray it opens.
 * @param {() => HTMLElement} zoneOf
 */
function moreTray(zoneOf) {
  const more = h('button', { class: 'cmp-more', type: 'button', 'aria-expanded': 'false',
    'aria-label': tp('fil.more_aria'),
    title: tp('fil.more_tip') }, ic('plus'));
  const tray = h('div', { class: 'cmp-tray', hidden: true });
  /** @param {boolean} open */
  const toggle = (open) => {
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
  /** @type {ComposerZone[]} */ ($$('.composer')).forEach((z) => { if (z.__layout) z.__layout(); });
});

/**
 * Places the same controls for a thumb (tools in the tray) or for a desktop (tools in the bar).
 * @param {object} parts the controls of one composer
 * @param {HTMLTextAreaElement} parts.ta
 * @param {HTMLElement} parts.send
 * @param {HTMLElement} parts.row the shortcuts
 * @param {HTMLElement} parts.forWhom
 * @param {ReturnType<typeof composerTools>} parts.tools
 * @param {ReturnType<typeof zoneEmojis>} parts.emojis
 * @param {ReturnType<typeof moreTray>} parts.more
 * @param {ReturnType<typeof presetsPanel>} parts.management
 */
function composerLayout({ ta, send, row, forWhom, tools, emojis, more, management }) {
  const { attachments, sketch, secret } = tools;
  const manageRac = h('button', { class: 'cmp-tool cmp-rac-manage', type: 'button',
    title: tp('fil.presets_tip') }, ic('eclair'), h('span', { text: tr('threads.shortcuts') }));
  manageRac.addEventListener('click', () => { if (management.panel.hidden) management.ouvrir(); else management.fermer(); });
  const kbd = h('span', { class: 'cmp-kbd', text: 'Ctrl ⏎', title: 'Ctrl + Enter' });
  const topRac = h('div', { class: 'cmp-rac-top' });
  const bar = h('div', { class: 'cmp-bar' });
  const box = h('div', { class: 'cmp-box' });
  const thumb = () => {
    clear(topRac);
    clear(more.tray).append(h('div', { class: 'cmp-pl-l' }, forWhom),
      h('div', { class: 'cmp-pl-g' }, attachments.bouton, sketch.bouton, secret.bouton),
      h('div', { class: 'cmp-pl-r' }, h('span', { class: 'cmp-kicker', text: tr('threads.shortcuts') }), row));
    clear(bar);
    clear(box).append(more.more, emojis.wrap, ta, send, attachments.liste);
    ta.placeholder = tr('threads.compose_ph_short');
  };
  const desktop = () => {
    more.toggle(false);
    clear(more.tray);
    clear(topRac).append(row);
    clear(bar).append(forWhom, emojis.wrap, attachments.bouton, sketch.bouton, secret.bouton, manageRac,
      h('span', { class: 'pt-fill' }), kbd, send);
    clear(box).append(ta, attachments.liste, bar);
    ta.placeholder = tr('threads.compose_ph');
  };
  return { topRac, box, place: () => { if (thumbMq.matches) thumb(); else desktop(); } };
}

/**
 * Builds the composer for an open thread where the human participates.
 * @param {ThreadDetail} t
 * @param {Pick<SendContext, 'getTrackingThread'|'goAtBottom'>} screen
 * @returns {ComposerZone}
 */
export function compose(t, { getTrackingThread, goAtBottom }) {
  const status = h('div', { class: 'cmp-stat', role: 'status' });
  const { ta, warning, adjust } = draftArea(t);
  const send = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn primary cmp-send', type: 'button',
    'aria-label': tr('pt.send'), title: `${tr('pt.send')} (Ctrl + Enter)` },
  ic('envoi'), h('span', { class: 'cmp-send-t', text: tr('pt.send') })));
  const { forWhom, warningBox, targetAuthor, updateParticipants } = targetPicker(t);
  const tools = composerTools(t, ta, status);
  const { attachments, sketch, secret } = tools;
  const reply = replyBanner(t.id, ta);
  /** @type {ComposerZone} */
  let zone;
  const more = moreTray(() => zone);
  /** @type {SendContext} */
  const ctx = { t, ta, status, warning, adjust, target: forWhom.sel, getTrackingThread, goAtBottom,
    toggleTray: more.toggle };
  const management = presetsPanel();
  const row = shortcutsRow(management, (content, btn, keepDraft) => postFromComposer(ctx, content, { btn, keepDraft }));
  wireSend(ctx, send, tools, reply);
  const emojis = zoneEmojis(ta, () => { keepThread(t.id, ta.value); warning.maj(); adjust(); });
  const layout = composerLayout({ ta, send, row, forWhom, tools, emojis, more, management });
  zone = /** @type {ComposerZone} */ (h('div', { class: 'composer', dataset: { fil: String(t.id) } }, more.tray,
    management.panel, reply.el, layout.topRac, sketch.enveloppe, layout.box, secret.panneau, warning, warningBox,
    status, attachments.input));
  zone.__layout = () => {
    emojis.fermer();
    layout.place();
    adjust();
  };
  zone.__layout();
  attachments.brancher(ta, zone);
  zone.__dropFiles = (files) => attachments.ajouter(files, false);
  zone.__updateReply = reply.update;
  zone.__targetAuthor = targetAuthor;
  zone.__adjust = adjust;
  zone.__updateParticipants = updateParticipants;
  reply.update();
  return zone;
}

// -- full-page file drop zone for the open thread -----------------------------------------

/** @returns {ComposerZone|null} */
function openThreadInput() {
  const z = /** @type {ComposerZone|null} */ ($('#view-threads.on #thread-main .composer'));
  return z && !z.closest('[inert]') ? z : null;
}
const threadVeil = h('div', { class: 'start-veil', hidden: true, 'aria-hidden': 'true' },
  h('div', { class: 'start-veil-c' }, ic('ajout'), h('b', { class: 'dep-voile-t' }),
    h('span', { text: tp('fil.any_file', { taille: readableSize(SIZE_MAX) }) })));
wireRepo({
  voile: threadVeil,
  accepte: () => openThreadInput(),
  dire: (/** @type {ComposerZone} */ z) => {
    $('.dep-voile-t', threadVeil).textContent = tp('fil.drop_to_attach', { n: z.dataset.fil });
  },
  deposer: (/** @type {ComposerZone} */ z, /** @type {File[]} */ files) => z.__dropFiles(files),
});
