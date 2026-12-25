
import { sessionAddress, ago, clear, errorBox, h, navigate, doSessionName, now } from '../core/core.js';
import { lengthWarning, forPicker, presetsBus, loadPresets } from '../composer/composer.js';
import { replyFileEl } from '../messages/reply-file.js';
import { presetsPanel } from '../composer/presets-ui.js';
import { bindMenu } from '../core/menu.js';
import { PROGRESS_CHECK, placePresets } from '../composer/shortcuts-pure.js';
import { threadDraft, sectionHeader, unreadThread, keepThread, waitingLine, newPill, pin,
  foldedSection } from '../threads/thread-cards.js';
import { classifyThreads, brandOf } from '../threads/thread-sections-pure.js';
import { openNewThread } from '../participants/participants.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { compareKeys, threadSignature, readableExcerpt, forYouThreadWorking,
  forYouThreadBackgroundJob, forYouThreadTakesPart } from './for-you-pure.js';
import { threadHasWorking, threadWorkingState, threadHasBackgroundJob, threadBackgroundJobState } from '../activity/activity.js';
import { workingDiamondLabel, backgroundJobLabel } from '../activity/activity-threads-pure.js';
import { forYouPill } from '../wakeups/wakeups-display.js';
import { t } from '../i18n/i18n.js';
import { ptState, forYouCorner, excerptAge, excerptAuthor } from './for-you-shared.js';
import { ptPost } from './for-you-post.js';
import { FRIEZE_QUERY, shownThreads } from './for-you-frieze-pure.js';
import { correctionBox } from './auto-answers.js';
import { automaticExcerpt } from './auto-answers-pure.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */
/** @typedef {import('./for-you-sections-pure.js').ForYouThread} ForYouThread */
/** @typedef {NonNullable<import('../../../tests/front/types/api.generated.js').Routes['GET /api/v3/admin/presets']['items']>[number]} Preset */
/** @typedef {HTMLElement & {drawPresets: (items: unknown) => void}} PresetRow */
/**
 * @typedef {object} CardContext
 * @property {ForYouThread} f
 * @property {HTMLElement} status
 * @property {ReturnType<typeof forPicker>} forWhom
 */

// Subscribe lazily at first card; cards are replaced often.
let trackedPresets = false;
function followPresets() {
  if (trackedPresets) return;
  trackedPresets = true;
  presetsBus.subscribe((/** @type {unknown} */ items) => {
    for (const el of document.querySelectorAll('.pt-presets')) /** @type {PresetRow} */ (el).drawPresets(items);
  });
}

/**
 * @param {CardContext} ctx
 * @param {string} content
 * @param {string} done
 * @param {string | null} [to]
 */
async function postFromCard({ f, status }, content, done, to) {
  const sent = await ptPost(f.thread_id, content, status, null, to);
  if (sent) clear(status).appendChild(h('div', { class: 'ok-line', text: done }));
  return !!sent;
}

/**
 * @param {CardContext} ctx
 */
function threadComposer(ctx) {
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
  box.addEventListener('click', (/** @type {Event} */ ev) => ev.stopPropagation());
  const write = h('button', { class: 'btn small', type: 'button', text: tp('pt.write') });
  write.addEventListener('click', (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    box.hidden = !box.hidden;
    if (!box.hidden) ta.focus();
  });
  send.addEventListener('click', async (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    const content = ta.value.trim();
    if (!content) { ta.focus(); return; }
    send.disabled = true;
    if (await postFromCard(ctx, content, tp('pt.sent'), forWhom.sel.value)) {
      ta.value = '';
      keepThread(f.thread_id, '');
      warning.refresh();
      box.hidden = true;
    }
    send.disabled = false;
  });
  return { box, write };
}

/**
 * @param {CardContext} ctx
 */
function statusButton(ctx) {
  const whereAt = h('button', { class: 'btn small', type: 'button', text: t('threads.status_prompt'),
    title: t('threads.status_prompt') });
  whereAt.addEventListener('click', async (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    whereAt.disabled = true;
    await postFromCard(ctx, PROGRESS_CHECK, tp('pt.asked_in_thread'));
    whereAt.disabled = false;
  });
  return whereAt;
}

/**
 * @param {CardContext} ctx
 * @param {boolean} takesPart
 */
function presetRow(ctx, takesPart) {
  const buttons = /** @type {PresetRow} */ (h('span', { class: 'pt-presets' }));
  buttons.drawPresets = (items) => {
    clear(buttons);
    for (const it of placePresets(items, 'for_you')) {
      const b = h('button', { class: 'btn small pt-preset', type: 'button', text: it.label,
        title: it.label });
      b.addEventListener('click', async (/** @type {Event} */ ev) => {
        ev.stopPropagation();
        b.disabled = true;
        await postFromCard(ctx, /** @type {string} */ (it.content), tp('pt.preset_sent'), ctx.forWhom.sel.value);
        b.disabled = false;
      });
      buttons.appendChild(b);
    }
  };
  followPresets();
  if (takesPart) loadPresets().then(buttons.drawPresets, () => { /* "+" says the error */ });
  return buttons;
}

/**
 * @param {CardContext} ctx
 */
function presetMenu(ctx) {
  const more = h('button', { class: 'btn small pt-more', type: 'button', text: '+',
    'aria-label': tp('pt.presets_aria'), 'aria-haspopup': 'menu',
    title: tp('pt.presets_tip') });
  const pmenu = h('div', { class: 'pt-pmenu', role: 'menu', hidden: true,
    'aria-label': tp('pt.presets_aria') });
  pmenu.addEventListener('click', (/** @type {Event} */ ev) => ev.stopPropagation());
  const management = presetsPanel();
  const panel = management.panel;
  const closePmenu = () => pmenuCtrl.close(false);
  const openManagement = () => { closePmenu(); management.open(); };
  const manageItem = () => h('button', { class: 'pt-pitem pt-manage', type: 'button', role: 'menuitem',
    text: tp('pt.manage_presets'), onclick: openManagement });
  async function sendPreset(/** @type {Preset} */ p) {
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
  function drawPmenu(/** @type {Preset[]} */ items) {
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
      loadPresets().then((/** @type {Preset[]} */ items) => {
        drawPmenu(items);
        if (pmenuCtrl.isOpen()) pmenuCtrl.focusFirst();
      }, (/** @type {Parameters<typeof errorBox>[0] & {status?: number}} */ e) => {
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

/**
 * @param {ForYouThread} f
 */
function threadActivity(f) {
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

/**
 * @param {ForYouThread} f
 * @param {ReturnType<typeof threadActivity>} act
 * @param {() => void} open
 * @param {boolean} wide
 */
function threadTitle(f, { isWorking, workLabel, isBgJob, bgLabel }, open, wide) {
  return h('button', { class: 'pt-fsub', type: 'button', title: tp('pt.open_thread'),
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); open(); } },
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

/**
 * @param {ForYouThread} f
 */
function threadExcerpts(f) {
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

/**
 * Check selection at both mousedown and click because completing a selection collapses it before click.
 * @param {HTMLElement} card
 * @param {() => void} open
 */
function armOpen(card, open) {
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

/**
 * @param {boolean} wide
 * @param {HTMLElement} whereAt
 * @param {HTMLElement} presets
 */
function shortcuts(wide, whereAt, presets) {
  if (!wide) return [whereAt, presets];
  const line = h('span', { class: 'pt-shortcuts' }, whereAt, presets);
  const trim = () => hideWrapped(line);
  new ResizeObserver(trim).observe(line);
  new MutationObserver(trim).observe(presets, { childList: true });
  return line;
}

/**
 * Clipped wrapped buttons remain keyboard-reachable unless hidden.
 * @param {HTMLElement} line
 */
function hideWrapped(line) {
  const { height, bottom } = line.getBoundingClientRect();
  if (!height) return;
  for (const button of /** @type {NodeListOf<HTMLElement>} */ (line.querySelectorAll('button'))) {
    button.style.visibility = button.getBoundingClientRect().top < bottom - 2 ? '' : 'hidden';
  }
}

/**
 * @param {ForYouThread} f
 * @returns {HTMLElement}
 */
function ptThread(f) {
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

/**
 * @param {ForYouThread[]} threads
 */
function threadsCards(threads) {
  const wantedOnes = threads.map((f) => ({ key: f.thread_id,
    sig: threadSignature(f, unreadThread(f.thread_id, f)) }));
  const before = new Map([...ptState.threadsEls].map(([tid, c]) => [tid, c.sig]));
  const d = compareKeys(before, wantedOnes);
  for (const tid of d.removed) ptState.threadsEls.delete(tid);
  const kept = new Set(d.kept);
  const sigs = new Map(wantedOnes.map((v) => [v.key, v.sig]));
  /** @type {Map<number, HTMLElement>} */
  const out = new Map();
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

/** @param {Element} parent @param {(Node | null | undefined)[]} wanted */
export function place(parent, wanted) {
  const nodes = /** @type {Node[]} */ (wanted.filter(Boolean));
  const keep = new Set(nodes);
  for (const node of [...parent.childNodes]) if (!keep.has(node)) parent.removeChild(node);
  nodes.forEach((node, i) => {
    if (parent.childNodes[i] !== node) parent.insertBefore(node, parent.childNodes[i] || null);
  });
}

function grid(/** @type {HTMLElement} */ bottom, /** @type {string} */ key, /** @type {(HTMLElement | undefined)[]} */ cards) {
  const drawn = [...bottom.children].find((c) => /** @type {HTMLElement} */ (c).dataset?.grid === key);
  const box = drawn || h('div', { class: 'pt-threads', dataset: { grid: key } });
  place(box, cards);
  return box;
}

/**
 * @param {HTMLElement} bottom
 * @param {Pick<ForYouData, 'threads'>} data
 */
export function ptThreadsReplies(bottom, data) {
  const focused = /** @type {HTMLElement | null} */ (document.activeElement);
  drawThreads(bottom, data);
  if (focused && focused !== document.activeElement && focused.isConnected) focused.focus({ preventScroll: true });
}

function drawThreads(/** @type {HTMLElement} */ bottom, /** @type {Pick<ForYouData, 'threads'>} */ data) {
  const newOnes = data.threads.filter((f) => unreadThread(f.thread_id, f)).length;
  /** @type {Node[]} */
  const parts = [];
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
    const few = shownThreads(/** @type {ForYouThread[]} */ (data.threads), (/** @type {ForYouThread} */ f) => brandOf(f) === 'epingle',
      (/** @type {ForYouThread} */ f) => forYouThreadTakesPart(f));
    const cards = threadsCards(few);
    parts.push(grid(bottom, 'few', few.map((f) => cards.get(f.thread_id))),
      h('button', { class: 'link pt-fr-allthreads', type: 'button', text: tp('frise.all_threads'),
        onclick: () => navigate('/threads') }));
    place(bottom, parts);
    return;
  }
  const sections = classifyThreads(data.threads, { nowMs: now(), takesPart: (/** @type {ForYouThread} */ f) => forYouThreadTakesPart(f),
    isUnread: (/** @type {ForYouThread} */ f) => unreadThread(f.thread_id, f) });
  // Only build/diff cards for unfolded sections; folded threads stay out of DOM cache.
  /** @type {ForYouThread[]} */
  const visible = [];
  for (const s of sections) {
    if (!foldedSection(s, 'pourtoi')) visible.push(.../** @type {ForYouThread[]} */ (s.items));
  }
  const cards = threadsCards(visible);
  for (const s of sections) {
    parts.push(sectionHeader(s, 'pourtoi', () => ptState.callbacks.redrawThreads(true)));
    if (foldedSection(s, 'pourtoi')) continue;
    parts.push(grid(bottom, s.key, /** @type {ForYouThread[]} */ (s.items).map((f) => cards.get(f.thread_id))));
  }
  place(bottom, parts);
}
