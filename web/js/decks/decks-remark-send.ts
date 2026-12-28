
import { api, clear, errorBox, h } from '../core/core.ts';
import { archivedDocumentMessage } from '../documents/documents-pure.ts';
import { remarkPath, remarkBody, remarkList, replaceBlock, mergeBlockRemark, segmentsText } from './decks-pure.ts';
import { roundAfterRemark } from './decks-round-pure.ts';
import { readerGesture } from './decks-answer-pure.ts';
import { onVersion } from './decks-version-pure.ts';

const TEXT_BLOCKS = 'p, li, td, th, h1, h2, h3, h4, h5, h6, pre, blockquote, dt, dd, tr, div, figcaption, summary';
const OUTSIDE_TEXT = 'svg, style, script, button, .trv-rpr, .trv-withdrawal';

export type SendState = Record<string, any>;

export function createRemarkSend({ state, tid, docId, block, read, words }: { state: SendState, tid: number | string, docId: number | string, block: (id: number) => any, read: () => unknown, words: () => any }) {
  function textModel(body: Element) {
    const nodeList: Text[] = [];
    const segs: { t: string, jump: boolean }[] = [];
    let parent: Element | null = null;
    const w = document.createTreeWalker(body, NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => (n.parentElement && n.parentElement.closest(OUTSIDE_TEXT) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
    });
    for (let n = w.nextNode(); n; n = w.nextNode()) {
      const tn = (n as Text), b = (tn.parentElement as Element).closest(TEXT_BLOCKS);
      segs.push({ t: tn.data, jump: b !== parent });
      parent = b;
      nodeList.push(tn);
    }
    return { ...segmentsText(segs), nodes: nodeList };
  }

  function showRefusal(err: Element, e: any) {
    const light = archivedDocumentMessage(e, words());
    clear(err).appendChild(light ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
    if (light) read();
  }

  // Silent mode records remarks without waking the agent until the summary is sent.
  async function sendRemark(blockId?: number | null, anchor?: any, text?: string, opts: { silent?: boolean, auto_resume?: boolean } | null = null) {
    const body = remarkBody(text, anchor, ({ silent: true, ...(opts || {}) } as any));
    const r = await readerGesture((state as import('./decks-answer-pure.ts').ReaderSync), read,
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
