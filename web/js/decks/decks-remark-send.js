/*
 * Odea v2 — the user's interface, decks-remark-send.js: the sending of a remark from the deck
 * screen (on a block, on a passage, or on the whole document), the refusal it may get, and
 * the text of a block body as the passages of a card read it. Pure rules: decks-pure.js.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, errorBox, h } from '../core/core.js';
import { archivedDocumentMessage } from '../documents/documents-pure.js';
import { remarkPath, remarkBody, remarkList, replaceBlock, mergeBlockRemark, segmentsText } from './decks-pure.js';
import { roundAfterRemark } from './decks-round-pure.js';
import { onVersion } from './decks-version-pure.js';

const TEXT_BLOCKS = 'p, li, td, th, h1, h2, h3, h4, h5, h6, pre, blockquote, dt, dd, tr, div, figcaption, summary';
const OUTSIDE_TEXT = 'svg, style, script, button, .trv-rpr, .trv-withdrawal';

/**
 * The screen state the sending reads and writes: the blocks, the remarks and the deck
 * (`doc`), plus `demonte` once the screen has been unmounted.
 * @typedef {Record<string, any>} SendState
 */

/**
 * the sending of a remark of the deck screen, and the text model of a block body.
 * @param {{ state: SendState, tid: number | string, docId: number | string, block: (id: number) => any, read: () => unknown, words: () => any }} deps
 */
export function createRemarkSend({ state, tid, docId, block, read, words }) {
  /**
   * The rendered text of a block body: its text nodes (outside diagrams, buttons and
   * markers) and their place in the text (decks-pure).
   * @param {Element} body
   */
  function textModel(body) {
    /** @type {Text[]} */
    const nodeList = [];
    /** @type {{ t: string, jump: boolean }[]} */
    const segs = [];
    /** @type {Element | null} */
    let parent = null;
    const w = document.createTreeWalker(body, NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => (n.parentElement && n.parentElement.closest(OUTSIDE_TEXT) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
    });
    for (let n = w.nextNode(); n; n = w.nextNode()) {
      const tn = /** @type {Text} */ (n), b = /** @type {Element} */ (tn.parentElement).closest(TEXT_BLOCKS);
      segs.push({ t: tn.data, jump: b !== parent });
      parent = b;
      nodeList.push(tn);
    }
    return { ...segmentsText(segs), nodes: nodeList };
  }

  /**
   * @param {Element} err the element that shows the refusal
   * @param {any} e the refusal as the API returned it
   */
  function showRefusal(err, e) {
    const light = archivedDocumentMessage(e, words());
    clear(err).appendChild(light ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
    if (light) read();
  }

  /**
   * A remark leaves: on the block (with the targeted passage) or on the whole document. In
   * silent mode (`silent: true`), it is recorded without waking the agent at each note;
   * the "Send my feedback to the thread" button sends the single summary.
   */
  /**
   * @param {number | null} [blockId] the block the remark is on, or null for the document
   * @param {any} [anchor] the passage the remark targets, if any
   * @param {string} [text]
   * @param {{ silent?: boolean, auto_resume?: boolean } | null} [opts]
   */
  async function sendRemark(blockId, anchor, text, opts = null) {
    const body = remarkBody(text, anchor, /** @type {any} */ ({ silent: true, ...(opts || {}) }));
    const r = await api('POST', onVersion(remarkPath(tid, docId, blockId), state.doc?.round), body);
    if (state.unmounted || !r || !r.remark) return r;
    const x = blockId ? block(blockId) : null;
    const updated = mergeBlockRemark(x, r.block || null, r.remark);
    if (updated) state.blocks = replaceBlock(state.blocks, updated);
    state.remarks = [...(state.remarks || []), remarkList(r.remark)];
    if (state.doc) state.doc = roundAfterRemark(state.doc, r.remark.id);
    return r;
  }

  return { modeleTexte: textModel, montrerRefus: showRefusal, envoyerRemarque: sendRemark };
}
