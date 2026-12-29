import { api, clear, errorBox, h, when } from '../core/core.ts';
import { renderText } from '../messages/messages.ts';
import { compare, nodeSlice } from './decks-anchors-pure.ts';
import { textModel } from './decks-remark-send.ts';
import { archivedDocumentMessage } from '../documents/documents-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import {
  CAPTION_MAX, blockChoices, correctionBody, correctionPath, correctionRefusal, isCaptionCorrection,
  isSection, mergeConflict, recentVersions, replaceBlock, responseVersions, textToCorrect,
  headerTitle, versionHasAttachment, versionLine, versionsPath,
} from './decks-pure.ts';
import { ic, nameIt, windowName } from './decks-screen-shared.ts';
import { screenBlock } from './decks-screen-work.ts';
import type { ScreenBlock } from './decks-screen-work.ts';
import type { ShellContext } from './decks-screen-dialogs.ts';

type Routes = import('../../../tests/front/types/api.generated.js').Routes;
type Corrected = Routes['PATCH /api/v3/ui/threads/{thread_id}/blocks/{block_id}'];

export type HistoryContext = Pick<import('./decks-screen-shared.ts').DeckDeps, 'tid' | 'block' | 'openWindow' | 'closeWindow'>;

const correctFocusKey = (id: number) => `edit${id}`;

export function createCorrectDialog({ state, tid, block, words, canCorrect, draw, read, doSignal, openWindow, closeWindow, windowFooter }: ShellContext) {
  return function correctDialog(id: number) {
    const b0 = block(id);
    if (!b0 || !canCorrect(b0)) return;
    let base: ScreenBlock = b0;
    const caption = isCaptionCorrection(b0);
    openWindow(tp('te.edit_dlg_title', { name: windowName(b0) }), (box, say) => {
      const input = caption
        ? h('input', { type: 'text', maxlength: String(CAPTION_MAX), autocomplete: 'off', placeholder: tp('te.caption_ph') })
        : h('textarea', { rows: isSection(b0) ? '5' : '12', class: 'trv-fen-text' });
      input.value = textToCorrect(b0);
      const current = h('div', { class: 'trv-fen-current', hidden: true });
      const showCurrent = (b: ScreenBlock) => {
        const takeBack = h('button', { class: 'btn small', type: 'button', text: tp('te.reset_current') });
        takeBack.addEventListener('click', () => { input.value = textToCorrect(b); input.focus(); });
        clear(current).append(h('div', { class: 'trv-fen-current-h' }, h('span', { text: tp('te.current_text_v') }), takeBack),
          h('pre', { class: 'trv-fen-pre', text: textToCorrect(b) || tp('te.empty_paren') }));
        current.hidden = false;
      };
      const footer = windowFooter(box, tp('te.apply_edit'), async () => {
        const c = correctionBody(base, input.value);
        if ('error' in c) { input.focus(); return c.error; }
        try {
          const r: Corrected = await api('PATCH', correctionPath(tid, id), c.body);
          state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), screenBlock(r)));
          closeWindow();
          state.focus = { f: correctFocusKey(id) };
          doSignal(tp('te.edit_applied', { v: tp('te.block_now_v', { id }) }), 'ok');
          draw(true);
          read();
          return null;
        } catch (err) {
          const e = (err as import('./decks-screen-work.ts').Failure);
          if (e?.body?.error === 'stale_version') {
            await read();
            const now = block(id);
            if (!now) return correctionRefusal(e, words());
            base = now;
            showCurrent(now);
            return tp('te.edit_conflict', { who: nameIt(now.modified_by) || tp('trv.someone_cap') });
          }
          if (archivedDocumentMessage(e)) read();
          return correctionRefusal(e, words());
        }
      }, say);
      return [h('p', { class: 'trv-fen-notice', text: tp('te.edit_notice') }),
        h('label', { class: 'trv-fen-l' }, h('span', { text: caption ? tp('te.lbl_caption') : isSection(b0) ? tp('te.lbl_title_desc') : tp('te.lbl_text_md') }), input),
        current, footer];
    }, 'large');
  };
}

export function historyDialogOf({ tid, block, openWindow, closeWindow }: HistoryContext, id: number) {
  const b0 = block(id);
  if (!b0) return;
  openWindow(tp('te.hist_dlg_title', { name: windowName(b0) }), (box) => {
    box.addEventListener('submit', (ev) => ev.preventDefault());
    const list = h('ol', { class: 'trv-hist' }, h('li', { class: 'faint', text: tp('common.loading') }));
    const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
    close.addEventListener('click', () => closeWindow());
    api('GET', versionsPath(tid, id)).then((r: Routes['GET /api/v3/ui/threads/{thread_id}/blocks/{block_id}/versions']) => {
      if (!list.isConnected) return;
      const versionItems = responseVersions((r as { versions?: import('../../../tests/front/types/api.generated.js').Apiv3BlockVersionItem[] }));
      clear(list).append(...recentVersions(versionItems).map((v) => {
        const l = versionLine(v, nameIt, blockChoices(b0));
        const hasAttachment = versionHasAttachment(v);
        const text = ['add', 'edit'].includes(v.operation) ? (hasAttachment ? v.caption : v.content) : null;
        return h('li', { class: `trv-hist-l${l.proposal ? ' prop' : ''}` },
          h('span', { class: 'trv-hist-v', text: `v${v.version}` }),
          h('div', { class: 'trv-hist-c' },
            h('div', { class: 'trv-hist-q' }, h('b', { text: l.what }), h('span', { class: 'faint', text: when(v.at) })),
            l.proposal ? h('span', { class: 'trv-hist-p' }, ic('proposition'), l.proposal) : null,
            text ? h('details', { class: 'trv-hist-d' }, h('summary', { text: hasAttachment ? tp('te.see_caption') : tp('te.see_text') }),
              h('pre', { class: 'trv-fen-pre', text: text })) : null));
      }));
    }, (e) => { if (list.isConnected) clear(list).append(h('li', {}, errorBox(e))); });
    return [list, h('div', { class: 'trv-fen-a' }, close)];
  }, 'large');
}

export function markCorrected(el: HTMLElement, before: string) {
  const base = h('div', {}, renderText(before));
  const now = textModel(el);
  const { marks } = compare(textModel(base), now);
  // Split text nodes right-to-left so earlier character offsets remain valid.
  for (let k = marks.length - 1; k >= 0; k--) {
    for (let i = now.nodes.length - 1; i >= 0; i--) {
      const n = now.nodes[i];
      const cut = nodeSlice(now.starts[i], n.data.length, marks[k].start, marks[k].end);
      if (!cut || !/\S/.test(n.data.slice(cut.from, cut.to))) continue;
      if (cut.to < n.data.length) n.splitText(cut.to);
      const mid = cut.from > 0 ? n.splitText(cut.from) : n;
      const mark = h('mark', { class: 'trv-corr', title: tp('te.corrected_tip') });
      (mid.parentNode as ParentNode).insertBefore(mark, mid);
      mark.appendChild(mid);
    }
  }
}

export function correctButton(b: ScreenBlock, canCorrect: (b: ScreenBlock) => boolean, correctDialog: (id: number) => void): HTMLElement | null {
  if (!canCorrect(b)) return null;
  const label = isSection(b) ? tp('te.edit_sec_aria', { title: headerTitle(b) }) : tp('te.edit_block_aria', { id: b.id });
  const button = h('button', { class: 'trv-edit', type: 'button', dataset: { f: correctFocusKey(b.id) }, title: tp('te.edit_tip'),
    'aria-label': label, text: tp('te.edit_btn') });
  button.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); correctDialog(b.id); });
  return button;
}
