/*
 * Odea v2 — decks-screen-upload.js: direct file dropzone, paste capture, and upload
 * tray for review decks, extracted from decks-screen.js.
 */

import { clear, sendFile, h } from '../core/core.js';
import { wireRepo, icon } from '../attachments/attachments.js';
import { fileKind, pasteName, readableSize } from '../attachments/attachments-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import {
  ACK_MS, fileDepositPath, withPanels, CAPTION_MAX, addLabel, progression,
  refusalBeforeDeposit, depositRefusal, replaceBlock,
} from './decks-pure.js';
import { readDataUrl } from './decks-screen-shared.js';
import { screenBlock } from './decks-screen-work.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').Failure} Failure */
/**
 * @template {keyof import('../../../tests/front/types/api.generated').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated').Routes[R]} Reply
 */

/**
 * A file of the tray, as the send reads it: its file, its name and caption, its state (waiting,
 * sending, added, refused), its refusal, the block it became (once added) and its tray line.
 * @typedef {{ line: HTMLElement, input: HTMLInputElement, status: HTMLElement, remove: HTMLElement }} TrayLine
 * @typedef {{ file: File, name: string, caption: string, state: string, error: string | null, before?: boolean, block?: number, el: TrayLine | null }} DepositFile
 */

/**
 * The files waiting to leave, whether they are leaving, and the timer that withdraws the tray.
 * @typedef {{ items: DepositFile[], sending: boolean, timer: ReturnType<typeof setTimeout> | undefined }} Deposit
 */

/**
 * The head of the tray, made once.
 * @typedef {{ title: HTMLElement, progress: HTMLElement, list: HTMLElement, close: HTMLButtonElement, send: HTMLButtonElement }} TrayHead
 */

/**
 * @typedef {{
 *   state: DeckState, tid: number, docId: number, hostName: HTMLElement, frameCenter: HTMLElement,
 *   center: HTMLElement, box: HTMLElement, tray: HTMLElement, veil: HTMLElement,
 *   entry: HTMLInputElement, canWrite: () => boolean, draw: (force?: boolean) => void,
 *   choose: (id: number, scroll: boolean) => void, read: () => Promise<boolean>,
 * }} UploadContext
 */

/**
 * The tray on screen: its lines, its head, and what withdraws them.
 * @param {UploadContext} ctx
 * @param {Deposit} repo
 * @param {() => void} sendRepo
 */
function createTrayView({ hostName, tray }, repo, sendRepo) {
  function withdrawRepo(/** @type {(x: DepositFile) => boolean} */ what) {
    for (const x of repo.items.filter(what)) if (x.el) x.el.line.remove();
    repo.items = repo.items.filter((x) => !what(x));
  }

  function closeRepo() {
    if (repo.sending) return;
    clearTimeout(repo.timer);
    withdrawRepo(() => true);
    drawRepo();
  }

  /**
   * The line of a tray file: thumbnail, name and size, caption, state (sending, added,
   * refusal in plain words), remove.
   */
  function repoLine(/** @type {DepositFile} */ x) {
    const kind = fileKind(x.file);
    const thumb = kind === 'image' ? h('img', { class: 'trv-repo-img', alt: '' })
      : h('span', { class: 'trv-repo-ic', 'aria-hidden': 'true' }, kind === 'pdf' ? 'PDF' : icon(kind === 'archive' ? 'archive' : 'fichier', '20'));
    if (kind === 'image' && x.state !== 'refus') readDataUrl(x.file).then((u) => { thumb.src = String(u); }, () => {});
    const leg = h('input', { class: 'trv-repo-leg', type: 'text', maxlength: String(CAPTION_MAX), placeholder: tp('te.caption_opt_ph'),
      'aria-label': tp('te.caption_aria', { nom: x.name }), autocomplete: 'off' });
    leg.addEventListener('input', () => { x.caption = leg.value; });
    leg.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
      if (ev.key === 'Enter') { ev.preventDefault(); sendRepo(); }
    });
    const withdraw = h('button', { class: 'cmp-attachment-x', type: 'button', text: '×', 'aria-label': tp('te.remove_file_aria', { nom: x.name }), title: tp('disp.remove_btn') });
    withdraw.addEventListener('click', () => { withdrawRepo((y) => y === x); drawRepo(); });
    const status = h('div', { class: 'trv-repo-st' });
    const line = h('li', { class: 'trv-repo-l' }, thumb,
      h('div', { class: 'trv-repo-c' },
        h('div', { class: 'trv-repo-n' }, h('span', { class: 'trv-repo-name', text: x.name, title: x.name }),
          h('span', { class: 'faint', text: readableSize(x.file.size || 0) })),
        leg, status),
      withdraw);
    x.el = { line, input: leg, status, remove: withdraw };
    return line;
  }

  function updateLineRepo(/** @type {DepositFile} */ x) {
    const { line, input: leg, status, remove: withdraw } = /** @type {TrayLine} */ (x.el);
    line.dataset.etat = x.state;
    leg.hidden = x.state === 'refus' && !leg.value;
    leg.disabled = x.state !== 'attente' || repo.sending;
    withdraw.hidden = x.state === 'envoi' || x.state === 'ok' || repo.sending;
    clear(status);
    status.removeAttribute('role');
    if (x.state === 'envoi') status.textContent = tp('te.uploading');
    else if (x.state === 'ok') status.textContent = x.block ? tp('te.added_to_deck_block', { id: x.block }) : tp('te.added_to_deck');
    else if (x.state === 'refus') { status.setAttribute('role', 'alert'); status.textContent = x.error; }
  }

  let head = /** @type {TrayHead | null} */ (null);
  function drawRepo() {
    tray.hidden = !repo.items.length;
    hostName.classList.toggle('trv-depot-ouvert', !!repo.items.length);
    if (!repo.items.length) { clear(tray); head = null; return; }
    if (!head) {
      const close = h('button', { class: 'btn small trv-depot-fermer', type: 'button' });
      close.addEventListener('click', () => closeRepo());
      const send = h('button', { class: 'btn small primary trv-depot-envoyer', type: 'button' });
      send.addEventListener('click', () => sendRepo());
      head = { title: h('b', { text: tp('te.tray_title') }), progress: h('span', { class: 'faint trv-repo-prog', role: 'status' }),
        list: h('ul', { class: 'trv-repo-list' }), close, send };
      clear(tray).append(h('div', { class: 'trv-repo-h' }, head.title, head.progress), head.list,
        h('div', { class: 'trv-repo-b' }, close, send));
    }
    for (const x of repo.items) {
      if (!x.el) head.list.appendChild(repoLine(x));
      updateLineRepo(x);
    }
    const p = progression(repo.items);
    head.progress.textContent = p.text;
    head.send.textContent = repo.sending ? tp('te.uploading') : addLabel(p.waiting);
    head.send.hidden = !p.waiting && !repo.sending;
    head.send.disabled = repo.sending || !p.waiting;
    head.close.textContent = tp(p.waiting ? 'common.cancel' : 'common.close');
    head.close.disabled = repo.sending;
  }

  return { withdrawRepo, closeRepo, drawRepo };
}

/**
 * The send: one file after the other, each added block taking its place.
 * @param {UploadContext} ctx
 * @param {Deposit} repo
 * @param {ReturnType<typeof createTrayView>} view
 */
function createSender({ state, tid, docId, canWrite, draw, choose, read }, repo, { closeRepo, drawRepo }) {
  /**
   * An added block takes its place right away (the following reread restores the server
   * order).
   */
  function setBlock(/** @type {ScreenBlock} */ b) {
    state.blocks = state.blocks.some((x) => x.id === b.id) ? replaceBlock(state.blocks, b) : withPanels([...state.blocks, b]);
    draw();
  }

  /**
   * Sends, one by one and in order, the waiting files. A closed thread, a vanished document
   * or an ended session stop the send: the following ones do not leave, and say so.
   */
  async function sendRepo() {
    if (repo.sending || !canWrite()) return;
    const batch = repo.items.filter((x) => x.state === 'attente');
    if (!batch.length) return;
    repo.sending = true;
    let first = null;
    let stop = null;
    for (const x of batch) {
      if (state.unmounted) return;
      if (stop) { x.state = 'refus'; x.error = depositRefusal(stop, x.name); continue; }
      x.state = 'envoi';
      drawRepo();
      try {
        /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/files'>} */
        const r = await sendFile(fileDepositPath(tid, docId, x.name, x.caption), x.file);
        x.state = 'ok';
        if (r && r.block) {
          x.block = r.block.id;
          if (first === null) first = r.block.id;
          if (!state.unmounted) setBlock(screenBlock(r.block));
        }
      } catch (err) {
        const e = /** @type {Failure} */ (err);
        x.state = 'refus';
        x.error = depositRefusal(e, x.name, x.file.size);
        if ([401, 404].includes(Number(e.status)) || (e.body && e.body.error === 'thread_closed')) stop = e;
      }
    }
    if (state.unmounted) return;
    repo.sending = false;
    drawRepo();
    if (first !== null) { choose(first, true); read(); }
    // all gone: the tray withdraws by itself, the count says the result
    if (progression(repo.items).finished && !repo.items.some((x) => x.state === 'refus')) {
      repo.timer = setTimeout(() => { if (!state.unmounted && !repo.sending) closeRepo(); }, ACK_MS);
    }
  }

  return sendRepo;
}

/** @param {UploadContext} ctx */
export function createUploadTray(ctx) {
  const { state, hostName, frameCenter, center, box, tray, veil, entry, canWrite } = ctx;
  // Each file: { file, name, caption, state: attente | envoi | ok | refus, error, el, before };
  // `el`, its tray line, made once (the caption input keeps focus when another's state
  // changes).
  const repo = /** @type {Deposit} */ ({ items: [], sending: false, timer: undefined });
  const view = createTrayView(ctx, repo, () => sendRepo());
  const sendRepo = createSender(ctx, repo, view);
  const { withdrawRepo, closeRepo, drawRepo } = view;

  function chooseFiles() { if (canWrite()) entry.click(); }
  entry.addEventListener('change', () => { addFiles([...(entry.files || [])], false); entry.value = ''; });

  /**
   * Puts files in the tray; what is refused in advance (type, size, empty) is said there,
   * without leaving.
   */
  function addFiles(/** @type {File[]} */ files, /** @type {boolean} */ paste) {
    if (!canWrite() || !files.length) return;
    clearTimeout(repo.timer);
    // a finished, successful send gives way to new ones
    if (!repo.sending && progression(repo.items).finished) withdrawRepo((x) => x.state !== 'attente');
    const date = new Date();
    for (const f of files) {
      const name = paste || !f.name ? pasteName(f, date) : f.name;
      const refusal = refusalBeforeDeposit({ name, type: f.type, size: f.size });
      // `avant`: refused before sending, outside the "n / N sent" count
      repo.items.push({ file: f, name, caption: '', state: refusal ? 'refus' : 'attente', error: refusal, before: !!refusal, el: null });
    }
    drawRepo();
    const firstOne = repo.items.find((x) => x.state === 'attente' && x.el);
    if (firstOne && state.mode === 'bureau') /** @type {TrayLine} */ (firstOne.el).input.focus({ preventScroll: true });
  }

  /**
   * The tray: on desktop, at the head of the block column; on phones, a sheet at the bottom.
   */
  function placeTray() {
    if (state.mode === 'bureau') frameCenter.insertBefore(tray, center);
    else hostName.insertBefore(tray, box);
  }

  // drag and drop on the block column (desktop): the shared enlarged drop zone: the overlay
  // says where the file lands, and withdraws cleanly (leave, drop, Escape).
  wireRepo({
    host: frameCenter,
    veil,
    accept: () => canWrite() || null, describe: null,
    deposit: (/** @type {unknown} */ _, /** @type {File[]} */ files) => addFiles(files, false),
  });

  // paste an image (Ctrl+V), outside input: an input keeps its paste
  const onPaste = (/** @type {ClipboardEvent} */ ev) => {
    if (!canWrite() || state.unmounted || !hostName.isConnected) return;
    const t = /** @type {HTMLElement | null} */ (ev.target);
    // the caption of a tray file does not take images: the paste goes to the tray
    if (t && t.closest && t.closest('input, textarea, select, [contenteditable="true"]') && !tray.contains(t)) return;
    const files = [...((ev.clipboardData && ev.clipboardData.files) || [])];
    if (!files.length) return;
    ev.preventDefault();
    addFiles(files, true);
  };
  document.addEventListener('paste', onPaste);

  const canEscapeUpload = () => !!(repo.items.length && !repo.sending);

  function stopUpload() {
    clearTimeout(repo.timer);
    document.removeEventListener('paste', onPaste);
  }

  return { chooseFiles, addFiles, closeRepo, canEscapeUpload, placeTray, stopUpload };
}
