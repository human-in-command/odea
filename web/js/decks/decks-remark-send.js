
import { api, clear, errorBox, h } from '../core/core.js';
import { archivedDocumentMessage } from '../documents/documents-pure.js';
import { remarkPath, remarkBody, remarkList, replaceBlock, mergeBlockRemark, segmentsText } from './decks-pure.js';
import { roundAfterRemark } from './decks-round-pure.js';
import { readerGesture } from './decks-answer-pure.js';
import { onVersion } from './decks-version-pure.js';

const TEXT_BLOCKS = 'p, li, td, th, h1, h2, h3, h4, h5, h6, pre, blockquote, dt, dd, tr, div, figcaption, summary';
const OUTSIDE_TEXT = 'svg, style, script, button, .trv-rpr, .trv-withdrawal';

/** @typedef {Record<string, any>} SendState */

/** @param {{ state: SendState, tid: number | string, docId: number | string, block: (id: number) => any, read: () => unknown, words: () => any }} deps */
export function createRemarkSend({ state, tid, docId, block, read, words }) {
  /** @param {Element} body */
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
   * @param {Element} err
   * @param {any} e
   */
  function showRefusal(err, e) {
    const light = archivedDocumentMessage(e, words());
    clear(err).appendChild(light ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
    if (light) read();
  }

  // Silent mode records remarks without waking the agent until the summary is sent.
  /**
   * @param {number | null} [blockId]
   * @param {any} [anchor]
   * @param {string} [text]
   * @param {{ silent?: boolean, auto_resume?: boolean } | null} [opts]
   */
  async function sendRemark(blockId, anchor, text, opts = null) {
    const body = remarkBody(text, anchor, /** @type {any} */ ({ silent: true, ...(opts || {}) }));
    const r = await readerGesture(/** @type {import('./decks-answer-pure.js').ReaderSync} */ (state), read,
      () => api('POST', onVersion(remarkPath(tid, docId, blockId), state.doc?.round), body));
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
