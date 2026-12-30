
import { api, clear, h } from '../core/core.ts';
import { openDialog } from '../core/dialog.ts';
import { authorName } from '../messages/messages.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  afterForSection, movePath, sectionsPath, sectionBlocks, sectionContent, moveBody,
  SECTION_DESCRIPTION_MAX, SECTION_TITLE_MAX, targetsList, isLiveSection,
  filingRefusal, headerTitle, agentView,
} from './decks-pure.ts';
import { createCorrectDialog } from './decks-screen-correction.ts';
import { shortName } from './decks-screen-shared.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type ScreenBlock = import('./decks-screen-work.ts').ScreenBlock;
export type DeckWords = import('./decks-screen-work.ts').DeckWords;
export type Failure = import('./decks-screen-work.ts').Failure;
export type BlockWrite = import('../../../tests/front/types/api.generated.js').Apiv3BlockResponse;
export type DeckRemark = import('./decks-remarks-pure.ts').DeckRemark;

export type WindowBody = (box: HTMLElement, say: (message: string) => void) => (Node | null | undefined)[];

export type DialogsContext = {
   state: DeckState, tid: number, docId: number, win: HTMLElement, canWrite: () => boolean,
   canFile: () => boolean, canCorrect: (block: ScreenBlock) => boolean,
   block: (id: number) => ScreenBlock | null, words: () => DeckWords,
   draw: (force?: boolean) => void, read: () => Promise<boolean>, showBlock: (id: number) => void,
   doSignal: (message: string, tone?: string) => void,
 };

/** The windows of the screen, shared by the dialogs. */
export type ShellContext = DialogsContext & ReturnType<typeof createWindowShell>;

function buildWindowFooter(box: HTMLElement, label: string, act: () => Promise<string | null>, say: (m: string) => void, onCancel: () => void) {
  const ok = h('button', { class: 'btn primary', type: 'submit', text: label });
  const no = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  no.addEventListener('click', onCancel);
  box.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (ok.disabled) return;
    ok.disabled = true;
    say('');
    const refusal = await act();
    if (refusal) { ok.disabled = false; say(refusal); }
  });
  return h('div', { class: 'trv-fen-a' }, no, ok);
}

function openDeckModalForm(win: HTMLElement, panel: HTMLElement, labelledBy: string, onClose: () => void) {
  clear(win).append(panel);
  return openDialog({
    panelEl: panel,
    backdropEl: win,
    role: 'dialog',
    modal: true,
    labelledBy,
    onClose,
  });
}

function createWindowShell({ state, docId, win }: DialogsContext) {
  let dialogCtrl: ReturnType<typeof openDialog> | null = null;

  function openWindow(title: string, body: WindowBody, cssClass = '') {
    if (dialogCtrl && dialogCtrl.isOpen()) dialogCtrl.close({ restoreFocus: false });
    state.windowOpen = true;
    const t = h('h2', { id: `trv-fen-t${docId}`, text: title });
    const err = h('p', { class: 'trv-fen-err', role: 'alert', hidden: true });
    const say = (m: string | null | undefined) => { err.textContent = m || ''; err.hidden = !m; };
    const f = h('form', { class: `trv-fen-b${cssClass ? ` ${cssClass}` : ''}` }, t);
    f.append(...body(f, say));
    f.insertBefore(err, f.lastChild);
    dialogCtrl = openDeckModalForm(win, f, t.id, () => {
      state.windowOpen = false;
      dialogCtrl = null;
      clear(win);
    });
  }

  function closeWindow(restoreFocus = true) {
    if (dialogCtrl) {
      dialogCtrl.close({ restoreFocus });
      return;
    }
    state.windowOpen = false;
    win.hidden = true;
    clear(win);
  }

  function windowFooter(
    box: HTMLElement, label: string,
    act: () => Promise<string | null>, say: (m: string) => void,
  ) {
    return buildWindowFooter(box, label, act, say, () => closeWindow());
  }

  return { openWindow, closeWindow, windowFooter };
}

function createFilingDialogs({ state, tid, docId, canFile, block, words, read, showBlock, openWindow, closeWindow, windowFooter }: ShellContext) {
  const hereBlock = () => (state.sectionHeader !== null ? state.sectionHeader : state.current);

  function agentDialog(f: { block?: number | null, remarks: Parameters<typeof agentView>[0][] }) {
    const b0 = f.block != null ? block(f.block) : null;
    const who = b0 ? b0.author : state.doc && state.doc.owner;
    openWindow(tp('tm.agent_view'), (box) => {
      box.addEventListener('submit', (ev) => ev.preventDefault());
      const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
      close.addEventListener('click', () => closeWindow());
      return [
        h('p', { class: 'faint trv-agent-p', text: tp('te.agent_view_desc', { auteur: f.block != null ? tp('te.block_author_cap') : tp('te.doc_author_cap', { du: words().du }), qui: who ? `, ${authorName(who)},` : '', le: words().le }) }),
        h('span', { class: 'trv-kicker', text: `odea doc ${tid} ${docId}` }),
        h('pre', { class: 'trv-fen-pre trv-agent', text: f.remarks.map((r) => agentView(r).join('\n')).join('\n\n') }),
        h('div', { class: 'trv-fen-a' }, close)];
    }, 'large');
  }

  function sectionDialog() {
    if (!canFile()) return;
    const aliveList = state.blocks.filter((b) => !b.archived);
    const here = hereBlock();
    openWindow(tp('te.add_sec_title'), (box, say) => {
      const title = h('input', { type: 'text', maxlength: String(SECTION_TITLE_MAX), required: true, autocomplete: 'off',
        placeholder: tp('te.sec_title_ph') });
      const desc = h('textarea', { rows: '3', maxlength: String(SECTION_DESCRIPTION_MAX),
        placeholder: tp('te.sec_desc_ph') });
      const or = h('select', {}, [...aliveList.map((b) => h('option', { value: String(b.id), text: tp('te.before_block', { id: b.id, nom: shortName(b) }) })),
        h('option', { value: '', text: tp('te.at_end_of', { du: words().du }) })]);
      or.value = aliveList.some((b) => b.id === here) ? String(here) : '';
      const footer = windowFooter(box, tp('te.add_btn'), async () => {
        const c = sectionContent(title.value, desc.value);
        if ('error' in c) { title.focus(); return c.error; }
        const after = afterForSection(state.blocks, or.value ? Number(or.value) : null);
        try {
          const r: BlockWrite = await api('POST', sectionsPath(tid, docId), { content: c.content, after });
          closeWindow();
          await read();
          const id = r && r.id;
          if (id) showBlock(id);
          return null;
        } catch (e) {
          return filingRefusal((e as Failure)) || tp('te.sec_add_failed');
        }
      }, say);
      return [h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_title') }), title),
        h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_desc') }), desc),
        h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_place') }), or), footer];
    });
  }

  function moveDialog(id: number) {
    const b = block(id);
    if (!b || !canFile() || b.archived) return;
    const section = isLiveSection(b);
    const count = section ? sectionBlocks(state.blocks, id).length : 0;
    openWindow(section ? tp('te.move_sec_title', { titre: headerTitle(b) }) : tp('te.move_block_title', { id, nom: shortName(b) }), (box, say) => {
      const or = h('select', {});
      const fill = (withIt: boolean) => {
        clear(or);
        const positioned = targetsList(state.blocks, id, withIt, (x) => shortName(x));
        for (const p of positioned) {
          or.appendChild(h('option', { value: String(p.after), disabled: p.current,
            text: p.current ? tp('te.current_place', { lib: p.label }) : p.label }));
        }
        const free = positioned.find((p) => !p.current);
        if (free) or.value = String(free.after);
      };
      let withIt = section && count > 0;
      const withChoice = section && count > 0 ? h('fieldset', { class: 'trv-fen-r' }, h('legend', { text: tp('te.what_moves') }),
        ...(([[true, tn('te.sec_with_blocks', count)], [false, tp('te.title_only')]] as [boolean, string][])).map(([v, lib]) => {
          const r = h('input', { type: 'radio', name: `trv-avec${docId}`, value: String(v), checked: v === withIt });
          r.addEventListener('change', () => { if (r.checked) { withIt = v; fill(withIt); } });
          return h('label', {}, r, h('span', { text: lib }));
        })) : null;
      fill(withIt);
      const footer = windowFooter(box, tp('te.move_btn'), async () => {
        if (!or.value || or.selectedOptions[0].disabled) return tp('te.pick_other_place');
        const refusal = await file(id, Number(or.value), withIt);
        if (!refusal) closeWindow();
        return refusal;
      }, say);
      return [withChoice, h('label', { class: 'trv-fen-l' }, h('span', { text: tp('docs.dismiss') }), or), footer].filter(Boolean);
    });
  }

  async function file(id: number, after: number, withBlocks: boolean) {
    const b = block(id);
    if (!b || !canFile()) return null;
    try {
      await api('POST', movePath(tid, id), moveBody(b, after, withBlocks));
      await read();
      showBlock(id);
      return null;
    } catch (err) {
      const e = (err as Failure);
      if (e && e.body && e.body.error === 'stale_version') read();
      return filingRefusal(e) || tp('te.move_failed');
    }
  }

  return { agentDialog, sectionDialog, moveDialog, file };
}

export function createDeckDialogs(ctx: DialogsContext) {
  const shell = createWindowShell(ctx);
  const linked = { ...ctx, ...shell };
  const { agentDialog, sectionDialog, moveDialog, file } = createFilingDialogs(linked);
  const correctDialog = createCorrectDialog(linked);
  const { openWindow, closeWindow } = shell;
  return {
    openWindow,
    closeWindow,
    windowFooter: shell.windowFooter,
    sectionDialog,
    moveDialog,
    file,
    agentDialog,
    correctDialog,
  };
}
