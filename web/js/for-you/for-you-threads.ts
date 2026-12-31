
import { sessionAddress, ago, clear, errorBox, h, navigate, doSessionName, now } from '../core/core.ts';
import { lengthWarning, forPicker, presetsBus, loadPresets } from '../composer/composer.ts';
import { replyFileEl } from '../messages/reply-file.ts';
import { presetsPanel } from '../composer/presets-ui.ts';
import { bindMenu } from '../core/menu.ts';
import { PROGRESS_CHECK, placePresets } from '../composer/shortcuts-pure.ts';
import { threadDraft, sectionHeader, unreadThread, keepThread, waitingLine, newPill, pin,
  foldedSection } from '../threads/thread-cards.ts';
import { classifyThreads, brandOf } from '../threads/thread-sections-pure.ts';
import { openNewThread } from '../participants/participants.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { compareKeys, threadSignature, readableExcerpt, forYouThreadWorking,
  forYouThreadBackgroundJob, forYouThreadTakesPart } from './for-you-pure.ts';
import { threadHasWorking, threadWorkingState, threadHasBackgroundJob, threadBackgroundJobState } from '../activity/activity.ts';
import { workingDiamondLabel, backgroundJobLabel } from '../activity/activity-threads-pure.ts';
import { forYouPill } from '../wakeups/wakeups-display.ts';
import { t } from '../i18n/i18n.ts';
import { ptState, forYouCorner, excerptAge, excerptAuthor } from './for-you-shared.ts';
import { ptPost } from './for-you-post.ts';
import { FRIEZE_QUERY, shownThreads } from './for-you-frieze-pure.ts';
import { correctionBox } from './auto-answers.ts';
import { automaticExcerpt } from './auto-answers-pure.ts';
import { sendStep } from '../threads/thread-send-gestures-pure.ts';

export type ForYouData = import('./for-you-sections-pure.ts').ForYouData;
export type ForYouThread = import('./for-you-sections-pure.ts').ForYouThread;
export type Preset = NonNullable<import('../../../tests/front/types/api.generated.js').Routes['GET /api/v3/admin/presets']['items']>[number];
export type PresetRow = HTMLElement & {drawPresets: (items: unknown) => void};
export type CardContext = {
  f: ForYouThread;
  status: HTMLElement;
  forWhom: ReturnType<typeof forPicker>;
};

// Subscribe lazily at first card; cards are replaced often.
let trackedPresets = false;
function followPresets() {
  if (trackedPresets) return;
  trackedPresets = true;
  presetsBus.subscribe((items: unknown) => {
    for (const el of document.querySelectorAll('.pt-presets')) (el as PresetRow).drawPresets(items);
  });
}

async function postFromCard({ f, status }: CardContext, content: string, done: string, to?: string | null) {
  const sent = await ptPost(f.thread_id, content, status, null, to);
  if (sent) clear(status).appendChild(h('div', { class: 'ok-line', text: done }));
  return !!sent;
}

function threadComposer(ctx: CardContext) {
  const { f, forWhom } = ctx;
  const ta = h('textarea', { class: 'pt-text', rows: '3',
    placeholder: tp('pt.message_ph') });
  ta.value = threadDraft(f.thread_id);
  ta.addEventListener('input', () => keepThread(f.thread_id, ta.value));
  const send = h('button', { class: 'btn primary', type: 'button', text: t('pt.send') });
  const warning = lengthWarning(ta);
  const box = h('div', { class: 'pt-write', hidden: true }, ta, warning,
    h('div', { class: 'actions' }, forWhom, send));
  box.hidden = !ta.value;
  box.addEventListener('click', (ev: Event) => ev.stopPropagation());
  const write = h('button', { class: 'btn small', type: 'button', text: tp('pt.write') });
  write.addEventListener('click', (ev: Event) => {
    ev.stopPropagation();
    box.hidden = !box.hidden;
    if (!box.hidden) ta.focus();
  });
  send.addEventListener('click', async (ev: Event) => {
    ev.stopPropagation();
    const content = ta.value.trim();
    if (!content) { ta.focus(); return; }
    send.disabled = true;
    const response = await postFromCard(ctx, content, tp('pt.sent'), forWhom.sel.value);
    const field = ta.isConnected ? ta.value : threadDraft(f.thread_id);
    if (sendStep({ type: 'direct_returned', response, keepDraft: false, typed: content, field }, null).length) {
      ta.value = '';
      keepThread(f.thread_id, '');
      warning.refresh();
      box.hidden = true;
    }
    send.disabled = false;
  });
  return { box, write };
}

function statusButton(ctx: CardContext) {
  const whereAt = h('button', { class: 'btn small', type: 'button', text: t('threads.status_prompt'),
    title: t('threads.status_prompt') });
  whereAt.addEventListener('click', async (ev: Event) => {
    ev.stopPropagation();
    whereAt.disabled = true;
    await postFromCard(ctx, PROGRESS_CHECK, tp('pt.asked_in_thread'));
    whereAt.disabled = false;
  });
  return whereAt;
}

function presetRow(ctx: CardContext, takesPart: boolean) {
  const buttons = (h('span', { class: 'pt-presets' }) as PresetRow);
  buttons.drawPresets = (items) => {
    clear(buttons);
    for (const it of placePresets(items, 'for_you')) {
      const b = h('button', { class: 'btn small pt-preset', type: 'button', text: it.label,
        title: it.label });
      b.addEventListener('click', async (ev: Event) => {
        ev.stopPropagation();
        b.disabled = true;
        await postFromCard(ctx, (it.content as string), tp('pt.preset_sent'), ctx.forWhom.sel.value);
        b.disabled = false;
      });
      buttons.appendChild(b);
    }
  };
  followPresets();
  if (takesPart) loadPresets().then(buttons.drawPresets, () => { /* "+" says the error */ });
  return buttons;
}

function presetMenu(ctx: CardContext) {
  const more = h('button', { class: 'btn small pt-more', type: 'button', text: '+',
    'aria-label': tp('pt.presets_aria'), 'aria-haspopup': 'menu',
    title: tp('pt.presets_tip') });
  const pmenu = h('div', { class: 'pt-pmenu', role: 'menu', hidden: true,
    'aria-label': tp('pt.presets_aria') });
  pmenu.addEventListener('click', (ev: Event) => ev.stopPropagation());
  const management = presetsPanel();
  const panel = management.panel;
  const closePmenu = () => pmenuCtrl.close(false);
  const openManagement = () => { closePmenu(); management.open(); };
  const manageItem = () => h('button', { class: 'pt-pitem pt-manage', type: 'button', role: 'menuitem',
    text: tp('pt.manage_presets'), onclick: openManagement });
  async function sendPreset(p: Preset) {
    closePmenu();
    more.disabled = true;
    await postFromCard(ctx, p.content, tp('pt.preset_sent'), ctx.forWhom.sel.value);
    more.disabled = false;
  }
  // Beside the frieze the shortcut line may wrap; menu always keeps it.
  async function askWhereAt() {
    closePmenu();
    await postFromCard(ctx, PROGRESS_CHECK, tp('pt.asked_in_thread'));
  }
  function drawPmenu(items: Preset[]) {
    clear(pmenu);
    if (window.matchMedia(FRIEZE_QUERY).matches) {
      pmenu.appendChild(h('button', { class: 'pt-pitem', type: 'button', role: 'menuitem',
        text: t('threads.status_prompt'), onclick: askWhereAt }));
    }
    if (!items.length) {
      pmenu.appendChild(h('button', { class: 'pt-pitem vide', type: 'button', role: 'menuitem',
        text: tp('pt.no_preset_manage'), onclick: openManagement }));
      return;
    }
    for (const p of items) {
      pmenu.appendChild(h('button', { class: 'pt-pitem', type: 'button', role: 'menuitem',
        text: p.title, title: tp('pt.send_preset_tip'),
        onclick: () => sendPreset(p) }));
    }
    pmenu.appendChild(manageItem());
  }
  const pmenuCtrl = bindMenu({
    trigger: more,
    panel: pmenu,
    label: tp('pt.presets_aria'),
    outsideIgnore: '.pt-pmenu, .pt-more',
    focusOnOpen: false,
    onOpen: () => {
      panel.hidden = true; // Prevent management panel and menu from overlapping.
      clear(pmenu).appendChild(h('div', { class: 'pt-pcharg faint', text: tp('common.loading') }));
      loadPresets().then((items: Preset[]) => {
        drawPmenu(items);
        if (pmenuCtrl.isOpen()) pmenuCtrl.focusFirst();
      }, (e: Parameters<typeof errorBox>[0] & {status?: number}) => {
        if (e.status !== 401) {
          clear(pmenu).appendChild(errorBox(e));
          pmenu.appendChild(manageItem());
          if (pmenuCtrl.isOpen()) pmenuCtrl.focusFirst();
        }
      });
    },
  });
  return { more, pmenu, panel };
}

function threadActivity(f: ForYouThread) {
  const wInfo = forYouThreadWorking(f);
  const liveInfo = threadWorkingState(f.thread_id);
  const isWorking = threadHasWorking(null, f.thread_id, wInfo.active);
  const workLabel = (liveInfo ? workingDiamondLabel(liveInfo) : wInfo.label) || tp('act.thread_working');
  const bgInfo = forYouThreadBackgroundJob(f);
  const liveBg = threadBackgroundJobState(f.thread_id);
  const isBgJob = !isWorking && threadHasBackgroundJob(null, f.thread_id, bgInfo.active);
  const bgLabel = (liveBg ? backgroundJobLabel(liveBg) : bgInfo.label) || tp('act.thread_bg_job');
  return { wInfo, bgInfo, isWorking, workLabel, isBgJob, bgLabel };
}

function threadTitle(f: ForYouThread, { isWorking, workLabel, isBgJob, bgLabel }: ReturnType<typeof threadActivity>, open: () => void, wide: boolean) {
  return h('button', { class: 'pt-fsub', type: 'button', title: tp('pt.open_thread'),
    onclick: (ev: Event) => { ev.stopPropagation(); open(); } },
  h('span', { class: 'dz actif pt-work-dz', role: 'img', hidden: !isWorking,
    'aria-label': workLabel, title: workLabel }),
  h('span', { class: 'pt-bgjob-dots', role: 'img', hidden: !isBgJob,
    'aria-label': bgLabel, title: bgLabel },
  h('i'), h('i'), h('i')),
  h('span', { class: 'pt-fsubj', text: f.subject || tp('pt.thread_num', { id: f.thread_id }) }),
  newPill(f.thread_id, f, true),
  wide ? null : forYouPill(f.next_wakeup),
  wide && !brandOf(f) ? null : pin(f.thread_id, f),
  forYouCorner(f, h('span', { class: 'pt-fage', text: (f.followed ? tp('pt.followed_prefix') : '') + ago(f.last_activity_at) })));
}

function threadExcerpts(f: ForYouThread) {
  const latest = (f.excerpts || [])[0];
  // Search all excerpts for automatic answer because a human reply/correction may be newer.
  const autoEx = automaticExcerpt(f.excerpts);
  return [latest ? h('div', { class: 'pt-x' },
    h('span', { class: 'pt-xh', title: sessionAddress(excerptAuthor(latest)) }, doSessionName(excerptAuthor(latest)),
      excerptAge(latest)),
    h('div', { class: 'pt-xt', text: readableExcerpt(latest.excerpt) || '—' }),
    latest.reply_to && latest.reply_to_file
      ? replyFileEl(f.thread_id, latest.reply_to, latest.reply_to_file, { answerable: false }) : null,
    autoEx === latest ? correctionBox(autoEx) : null) : null,
  autoEx && autoEx !== latest ? h('div', { class: 'pt-x pt-x-older' },
    h('span', { class: 'pt-xh' }, tp('aa.older'), excerptAge(autoEx)),
    h('div', { class: 'pt-xt', text: readableExcerpt(autoEx.excerpt) || '—' }),
    correctionBox(autoEx)) : null];
}

/** Check selection at both mousedown and click because completing a selection collapses it before click. */
function armOpen(card: HTMLElement, open: () => void) {
  let bottomAtSel = '';
  card.addEventListener('mousedown', () => { bottomAtSel = String(window.getSelection() || ''); });
  card.addEventListener('click', () => {
    const sel = String(window.getSelection() || '');
    if (sel || bottomAtSel) { bottomAtSel = ''; return; }
    open();
  });
  // Only open on Enter when the card itself is focused, not inner inputs.
  card.addEventListener('keydown', (ev) => {
    if (ev.target !== card || ev.key !== 'Enter') return;
    open();
  });
}

function shortcuts(wide: boolean, whereAt: HTMLElement, presets: HTMLElement) {
  if (!wide) return [whereAt, presets];
  const line = h('span', { class: 'pt-shortcuts' }, whereAt, presets);
  const trim = () => hideWrapped(line);
  new ResizeObserver(trim).observe(line);
  new MutationObserver(trim).observe(presets, { childList: true });
  return line;
}

/** Clipped wrapped buttons remain keyboard-reachable unless hidden. */
function hideWrapped(line: HTMLElement) {
  const { height, bottom } = line.getBoundingClientRect();
  if (!height) return;
  for (const button of (line.querySelectorAll('button') as NodeListOf<HTMLElement>)) {
    button.style.visibility = button.getBoundingClientRect().top < bottom - 2 ? '' : 'hidden';
  }
}

function ptThread(f: ForYouThread): HTMLElement {
  const wide = window.matchMedia(FRIEZE_QUERY).matches;
  const wake = wide ? forYouPill(f.next_wakeup) : null;
  const loosePin = wide && !brandOf(f) ? pin(f.thread_id, f) : null;
  // Omit action row when user does not participate; they join from the thread page.
  const takesPart = forYouThreadTakesPart(f);
  const ctx = { f, status: h('div', { role: 'status' }), forWhom: forPicker(f.thread_id) };
  const { box, write } = threadComposer(ctx);
  const whereAt = statusButton(ctx);
  const buttons = presetRow(ctx, takesPart);
  const { more, pmenu, panel } = presetMenu(ctx);
  const open = () => { navigate(`/threads/${f.thread_id}`); };
  const act = threadActivity(f);
  const card = h('div', { class: 'card pt-thread' + (act.isWorking ? ' is-working' : '') + (act.isBgJob ? ' is-bg-job' : ''), role: 'link', tabindex: 0,
    dataset: { tid: String(f.thread_id) } },
    threadTitle(f, act, open, wide),
    waitingLine(f, 'pt-waiting'),
    f.goal ? h('div', { class: 'pt-goal' }, h('span', { class: 'k', text: tp('pt.goal') }), f.goal)
      : h('div', { class: 'pt-goal none', text: tp('pt.no_goal') }),
    threadExcerpts(f),
    takesPart ? h('div', { class: 'pt-fact' }, shortcuts(wide, whereAt, buttons), write, more, pmenu, wake, loosePin) : null,
    box, panel, ctx.status);
  armOpen(card, open);
  card.__serverWorking = act.wInfo.active;
  card.__workingLabel = act.workLabel;
  card.__serverBgJob = act.bgInfo.active;
  card.__bgJobLabel = act.bgLabel;
  return card;
}

function threadsCards(threads: ForYouThread[]) {
  const wantedOnes = threads.map((f) => ({ key: f.thread_id,
    sig: threadSignature(f, unreadThread(f.thread_id, f)) }));
  const before = new Map([...ptState.threadsEls].map(([tid, c]) => [tid, c.sig]));
  const d = compareKeys(before, wantedOnes);
  for (const tid of d.removed) ptState.threadsEls.delete(tid);
  const kept = new Set(d.kept);
  const sigs = new Map(wantedOnes.map((v) => [v.key, v.sig]));
  const out: Map<number, HTMLElement> = new Map();
  for (const f of threads) {
    let drawn = ptState.threadsEls.get(f.thread_id);
    if (!drawn || !kept.has(f.thread_id)) {
      drawn = { sig: sigs.get(f.thread_id) ?? '', el: ptThread(f) };
      ptState.threadsEls.set(f.thread_id, drawn);
    }
    out.set(f.thread_id, drawn.el);
  }
  return out;
}

export function place(parent: Element, wanted: (Node | null | undefined)[]) {
  const nodes = (wanted.filter(Boolean) as Node[]);
  const keep = new Set(nodes);
  for (const node of [...parent.childNodes]) if (!keep.has(node)) parent.removeChild(node);
  nodes.forEach((node, i) => {
    if (parent.childNodes[i] !== node) parent.insertBefore(node, parent.childNodes[i] || null);
  });
}

function grid(bottom: HTMLElement, key: string, cards: (HTMLElement | undefined)[]) {
  const drawn = [...bottom.children].find((c) => (c as HTMLElement).dataset?.grid === key);
  const box = drawn || h('div', { class: 'pt-threads', dataset: { grid: key } });
  place(box, cards);
  return box;
}

export function ptThreadsReplies(bottom: HTMLElement, data: Pick<ForYouData, 'threads'>) {
  const focused = (document.activeElement as HTMLElement | null);
  drawThreads(bottom, data);
  if (focused && focused !== document.activeElement && focused.isConnected) focused.focus({ preventScroll: true });
}

function drawThreads(bottom: HTMLElement, data: Pick<ForYouData, 'threads'>) {
  const newOnes = data.threads.filter((f) => unreadThread(f.thread_id, f)).length;
  const parts: Node[] = [];
  parts.push(h('div', { class: 'pt-threadshead titre' },
    h('span', { class: 'pt-filstete-t', text: t('pt.your_threads') }),
    h('span', { class: 'sub', text: tn('threads.count', data.threads.length) }),
    newOnes ? h('span', { class: 'pt-filsnv', text: tn('pt.threads_new', newOnes) }) : null,
    h('button', {
      class: 'btn primary small nf-button pt-nf-btn', type: 'button',
      text: tp('threads.new_btn'),
      title: tp('threads.new_title'),
      onclick: () => openNewThread(),
    })));
  if (!data.threads.length) {
    threadsCards([]);
    parts.push(h('div', { class: 'empty', text: tp('pt.no_thread') }));
    place(bottom, parts);
    return;
  }
  if (window.matchMedia(FRIEZE_QUERY).matches) {
    const few = shownThreads((data.threads as ForYouThread[]), (f: ForYouThread) => brandOf(f) === 'epingle',
      (f: ForYouThread) => forYouThreadTakesPart(f));
    const cards = threadsCards(few);
    parts.push(grid(bottom, 'few', few.map((f) => cards.get(f.thread_id))),
      h('button', { class: 'link pt-fr-allthreads', type: 'button', text: tp('frise.all_threads'),
        onclick: () => navigate('/threads') }));
    place(bottom, parts);
    return;
  }
  const sections = classifyThreads(data.threads, { nowMs: now(), takesPart: (f: ForYouThread) => forYouThreadTakesPart(f),
    isUnread: (f: ForYouThread) => unreadThread(f.thread_id, f) });
  // Only build/diff cards for unfolded sections; folded threads stay out of DOM cache.
  const visible: ForYouThread[] = [];
  for (const s of sections) {
    if (!foldedSection(s, 'pourtoi')) visible.push(...(s.items as ForYouThread[]));
  }
  const cards = threadsCards(visible);
  for (const s of sections) {
    parts.push(sectionHeader(s, 'pourtoi', () => ptState.callbacks.redrawThreads(true)));
    if (foldedSection(s, 'pourtoi')) continue;
    parts.push(grid(bottom, s.key, (s.items as ForYouThread[]).map((f) => cards.get(f.thread_id))));
  }
  place(bottom, parts);
}
