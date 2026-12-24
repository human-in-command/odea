/*
 * Odea v2 — all-documents.js: the rendering of the Documents view of all threads. Five
 * exclusive chips with their count, the shared filter bar (search, period, content type,
 * project, author, thread: filter-bar.js), three groupings (by thread, by date, by author); file in one click, per group or in batch, with
 * "Annuler" for a few seconds; keyboard and touch are in all-documents-events.js. The logic is in all-documents-pure.js.
 *
 * The module does not talk to the network: `monter` receives `lire(chemin, opts)` (the GET)
 * and `envoyer(chemin, corps)` (the POST of an action). Opening a line is a link to the
 * screen already in place (/threads/<id>/doc/t<id>). Updates happen in place: an unchanged line
 * keeps its node, a reread never goes back through "Chargement…".
 *
 * The state of a view is one object (`View`, all-documents-view.js), passed first.
 */

import {
  UNDO_MS, GROUPS, PERIODS, VIEWS, lineHelp, cancellation, actionTargets, documentDims,
  viewPath, viewCount, nextCursor, viewState, groupOf, filterBy, fileAllLabel, activeFilter, batchActions,
  groupUp, checkedLabel, doneItemLabel, emptyLabel, line, lineMeta,
  range as filed, archiveQuestion, fileable, regroupCopiedVersions, actionRequests,
  unfiltered, pruneDocumentFilters, lineSignature, batchPath,
} from './all-documents-pure.js';
import { missedTick } from '../core/core-pure.js';
import { resetUnread, unreadLineFor } from './all-documents-unread.js';
import { buildDocumentCard, cardIcon } from './document-card.js';
import { choiceChips, createFilterBar } from '../core/filter-bar.js';
import { t } from '../i18n/i18n.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { el, fill, readMemory, writeMemory } from './all-documents-view.js';
import { wireEvents } from './all-documents-events.js';

/**
 * @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem
 * @typedef {import('./all-documents-basics-pure.js').ViewInput} ViewInput
 * @typedef {import('./all-documents-view.js').View} View
 * @typedef {import('./all-documents-view.js').Page} Page
 * @typedef {import('./all-documents-view.js').Banner} Banner
 * @typedef {import('./all-documents-view.js').MountOptions} MountOptions
 * @typedef {import('./all-documents-view.js').LineView} LineView
 */

const PAGES_MAX = 20;

/**
 * The five chips of the views: key, label and count, read at each draw.
 * @param {Record<string, unknown> | null} accounts
 * @returns {[string, string, string?][]}
 */
export function chipList(accounts) {
  return VIEWS.map((v) => [v.cle, t('docs.vue_' + v.cle) || v.libelle, viewCount(accounts, v.cle)]);
}

/**
 * The state word of a line, translated; its raw sign when no word is known.
 * @param {LineView | null | undefined} l
 * @returns {string}
 */
function docSignTrad(l) {
  if (!l || !l.signe) return '';
  /** @type {Record<string, string>} */ const map = { nouveau: 'docs.state_nouveau', ouvert: 'docs.state_ouvert', fermé: 'docs.state_ferme',
    modifié: 'docs.state_modifie', lu: 'docs.state_lu', rangé: 'docs.state_range', note: 'docs.state_note' };
  if (map[l.signe]) return t(map[l.signe]);
  const m = /^(\d+) à trancher$/.exec(l.signe);
  if (m) return t('docs.state_a_trancher', { n: m[1] });
  return l.signe;
}

/**
 * The "open" and "closed" words of a sub-title, translated.
 * @param {string | undefined} under
 * @returns {string | undefined}
 */
function tradUnderDoc(under) {
  if (!under) return under;
  return under.replace(/ · ouvert\b/, ` · ${t('docs.state_ouvert')}`).replace(/ · fermé\b/, ` · ${t('docs.state_ferme')}`);
}

/** The lines not just filed (they wait hidden until the reread). @param {View} v */
function contextItems(v) {
  return v.items.filter((i) => !v.leaving.has(i.id));
}

/** The lines by id. @param {View} v */
function byId(v) {
  return new Map(v.items.map((i) => [i.id, i]));
}

/** The lines the chosen view and filters keep. @param {View} v */
function visible(v) {
  return filterBy(contextItems(v), v.e, v.clock());
}

/** Builds the elements and the state of the view under `root`. @param {Element} root @param {MountOptions} opts @returns {View} */
function createView(root, opts) {
  const column = el('div', { class: 'docs-all' });
  const head = el('div', { class: 'docs-tete' });
  const chips = el('div', { class: 'docs-views' });
  const bar = createFilterBar({
    onChange: (filters) => choose(v, { ...v.e, filters }),
    onFind: (query) => choose(v, { ...v.e, query }),
    onClear: () => choose(v, unfiltered(v.e)),
  });
  const sortEl = el('div', { class: 'docs-sort' });
  const batch = el('div', { class: 'docs-batch', role: 'toolbar', 'aria-label': tp('dt.aria_batch'), hidden: true });
  const body = el('div', { class: 'docs-corps' });
  const toast = el('div', { class: 'docs-toast', role: 'status', 'aria-live': 'polite', hidden: true });
  /** @type {View} */
  const v = {
    root, read: opts.lire, send: opts.envoyer, onAccounts: opts.surComptes,
    clock: opts.maintenant || (() => new Date()),
    e: viewState(readMemory()), items: [], accounts: null, loadValue: false, error: false, generation: 0,
    checkedList: new Set(), leaving: new Set(), expandedSeries: new Set(),
    cursor: null, anchor: null, confirmation: null, banner: null, bannerMinute: null,
    lines: new Map(), column, head, chips, bar, sortEl, batch, body, toast, finger: null,
    listUnread: [], lastUnreadText: null, unreadLine: null,
  };
  head.append(el('h1', { class: 'pt-h1 docs-all-h', text: t('docs.title') }), chips, bar.el, sortEl);
  column.append(head, batch, body, toast);
  root.appendChild(column);
  return v;
}

/** Redraws a zone only when what it shows changed: a poll leaves the focus where it is. @param {HTMLElement} zone @param {string} sig @param {() => Array<Node | string | null | false | undefined>} build */
function redraw(zone, sig, build) {
  if (zone.dataset.sig === sig) return;
  zone.dataset.sig = sig;
  fill(zone, ...build());
}

/** The chips of the views, with their counts. @param {View} v */
function drawChips(v) {
  const list = chipList(v.accounts);
  redraw(v.chips, JSON.stringify([v.e.vue, list]), () => [
    choiceChips(list, v.e.vue, (vue) => choose(v, { ...v.e, vue }), tp('dt.aria_tabs'))]);
  // On a phone the chips scroll: the chosen one stays in sight.
  const seg = v.chips.firstElementChild;
  const on = seg && seg.querySelector('.on');
  if (seg && on instanceof HTMLElement && on.offsetLeft + on.offsetWidth > seg.clientWidth) seg.scrollLeft = on.offsetLeft;
}

/**
 * The filter bar: its controls follow the chip, not what is typed.
 * @param {View} v
 */
function drawFilters(v) {
  // Which controls show depends on the chip, not on what is typed: they do not move.
  const every = filterBy(contextItems(v), { vue: v.e.vue }, v.clock());
  v.bar.update({
    find: v.e.query,
    lead: every.length ? choiceChips(PERIODS.map((p) => [p.cle, t('docs.periode_' + p.cle)]), v.e.periode,
      (periode) => choose(v, { ...v.e, periode }), tp('dt.flt_period')) : null,
    dims: documentDims(every), every, rows: filterBy(contextItems(v), { ...v.e, filters: {} }, v.clock()), state: v.e.filters,
    narrowed: activeFilter(v.e),
  });
  v.bar.el.hidden = v.loadValue && !every.length && !activeFilter(v.e);
}

/** The sort bar: the count and the grouping. @param {View} v @param {number} n */
function drawSort(v, n) {
  v.sortEl.hidden = !n;
  if (!n) return;
  redraw(v.sortEl, JSON.stringify([n, groupOf(v.e), tp('dt.flt_group')]), () => [
    el('span', { class: 'docs-sort-n', text: tn('docs.n_documents', n) }),
    choiceChips(GROUPS.map((g) => [g.cle, t('docs.groupe_' + g.cle)]), groupOf(v.e),
      (groupe) => choose(v, { ...v.e, groupe }), tp('dt.flt_group'))]);
}

/** The batch bar: the chosen lines and their actions, or the archive confirmation. @param {View} v */
function drawBatch(v) {
  const m = byId(v);
  const chosenList = [...v.checkedList].map((id) => m.get(id)).filter(Boolean);
  v.batch.hidden = !chosenList.length && !v.confirmation;
  if (v.batch.hidden) { fill(v.batch); return; }
  if (v.confirmation) {
    fill(v.batch, el('div', { class: 'confirm docs-confirm' },
      el('span', { text: archiveQuestion(v.confirmation.cibles.length) }),
      el('button', { class: 'chip danger', type: 'button', 'data-confirmer': '1', text: t('docs.archive_all') }),
      el('button', { class: 'chip ghost', type: 'button', 'data-renoncer': '1', text: t('common.cancel') })));
    return;
  }
  fill(v.batch,
    el('span', { class: 'docs-batch-n', text: checkedLabel(chosenList.length) }),
    ...batchActions(v.e.vue, chosenList).map((g) => el('button', {
      class: `chip${g.danger ? ' danger' : ''}${g.cle === 'ranger' ? ' docs-batch-file' : ''}`,
      type: 'button', 'data-geste': g.cle, text: g.libelle,
    })),
    el('button', { class: 'chip ghost', type: 'button', 'data-decocher': '1', text: t('docs.uncheck') }));
}

/**
 * The card of one line, with its checkbox and its file action.
 * @param {View} v
 * @param {DocItem} item
 * @param {LineView} l
 * @param {boolean} underCopy
 * @returns {HTMLElement}
 */
function lineNode(v, item, l, underCopy) {
  const checked = v.checkedList.has(item.id);
  const slotEl = el('input', { type: 'checkbox', class: 'docs-r-case', 'aria-label': tp('dt.check_aria', { titre: l.titre }) });
  slotEl.checked = checked;
  const fileAction = l.rangeable
    ? el('button', { class: 'docs-r-file', type: 'button', title: tp('dt.file_tip'), 'aria-label': t('docs.dismiss'), 'data-ranger': item.id },
      cardIcon('check', 14), el('span', { class: 'docs-r-file-l', text: t('docs.dismiss') }))
    : el('span', { class: 'docs-r-file-empty' });
  return buildDocumentCard({
    id: Number(item.id),
    threadId: l.filId,
    title: l.titre,
    tooltip: lineHelp(l),
    href: l.chemin,
    isNew: l.nouveau,
    showDot: false,          // the NEW badge and the bold title say it
    isSingleDoc: l.genre === 'document',
    checked,
    cursor: v.cursor === item.id,
    underCopy,
    versionMax: l.versionMax,
    round: l.round,
    draft: l.draft,
    signLabel: docSignTrad(l),
    signClass: l.classe,
    extraBadges: l.attachedBadge ? [l.attachedBadge] : [],
    excerpt: l.excerpt,
    previewIds: l.previewIds || [],
    metaParts: lineMeta(l, groupOf(v.e)),
    whatsNew: l.nouveautes,
    progress: l.progress,
    leading: el('label', { class: 'docs-r-cc' }, slotEl),
    actions: [fileAction],
  });
}

/**
 * The list of the lines, by group; an unchanged line keeps its node.
 * @param {View} v
 */
function drawList(v) {
  const moment = v.clock();
  // Name what could not be read: a failed read hides documents under a space filter, and the
  // list says so instead of passing the hidden documents off as absent. The line is only
  // rewritten when its text changes, so a screen reader is not disturbed on every redraw.
  const unreadLine = unreadLineFor(v);
  if (!v.loadValue && !v.error) {
    drawSort(v, 0);
    fill(v.body, unreadLine, el('p', { class: 'docs-all-empty', text: t('docs.loading') }));
    v.lines.clear();
    return;
  }
  const xs = visible(v);
  drawSort(v, xs.length);
  if (!xs.length) {
    fill(v.body, unreadLine,
      v.error ? el('p', { class: 'docs-all-err', role: 'alert', text: t('docs.error') })
        : el('p', { class: 'docs-all-empty', text: emptyLabel(v.e.vue, activeFilter(v.e)) }));
    v.lines.clear();
    return;
  }
  const views = new Set();
  const groups = groupUp(xs, groupOf(v.e), moment).map((g) => {
    const fileableValue = g.items.filter(fileable);
    const checkedAll = g.items.every((i) => v.checkedList.has(i.id));
    const gSlot = el('input', { type: 'checkbox', class: 'docs-g-case', 'aria-label': tp('dt.check_all_aria', { titre: g.titre }) });
    gSlot.checked = checkedAll;
    gSlot.indeterminate = !checkedAll && g.items.some((i) => v.checkedList.has(i.id));
    const title = g.filId
      ? el('a', { class: 'docs-g-t', href: `/threads/${g.filId}`, text: g.titre })
      : el('span', { class: 'docs-g-t', text: g.titre });
    const everyOne = fileAllLabel(fileableValue.length);
    const section = el('section', { class: 'docs-g', 'data-groupe': g.cle },
      el('div', { class: 'docs-g-h' },
        el('label', { class: 'docs-r-cc' }, gSlot),
        title,
        g.sous ? el('span', { class: `docs-g-s${/fermé|closed/i.test(g.sous) ? ' ferme' : ''}`, text: tradUnderDoc(g.sous) }) : null,
        el('span', { class: 'docs-g-n', text: String(g.items.length) }),
        everyOne ? el('button', { class: 'chip ghost docs-g-file', type: 'button', 'data-tout': g.cle, text: everyOne }) : null));
    const list = el('div', { class: 'docs-g-l', role: 'list' });
    const renderItem = (/** @type {DocItem} */ item, /** @type {boolean} */ underCopy = false) => {
      const l = line(item, moment);
      const progSig = l.progress ? `${l.progress.decided}/${l.progress.total}` : '';
      const sig = `${lineSignature(l, groupOf(v.e), v.checkedList.has(item.id), v.cursor === item.id)}|${l.versionMax || ''}|${l.round || ''}|${l.draft ? 1 : 0}|${progSig}|${underCopy ? 1 : 0}|${(l.previewIds || []).join(',')}|${l.excerpt || ''}`;
      const already = v.lines.get(item.id);
      /** @type {HTMLElement} */ let node;
      if (already && already.sig === sig) node = already.node;
      else {
        node = lineNode(v, item, l, underCopy);
        v.lines.set(item.id, { sig, node });
      }
      views.add(item.id);
      list.appendChild(node);
    };
    for (const { principal: main, precedents: previousValue } of regroupCopiedVersions(g.items)) {
      renderItem(main, false);
      if (previousValue.length) {
        const keyS = `${v.e.vue}|${main.id}`;
        const opened = v.expandedSeries.has(keyS);
        const btnS = el('button', {
          class: `docs-serie-b${opened ? ' on' : ''}`, type: 'button', 'data-serie': keyS,
          'aria-expanded': opened ? 'true' : 'false',
          text: tn(opened ? 'dt.hide_prev_ver' : 'dt.show_prev_ver', previousValue.length),
        });
        list.appendChild(btnS);
        if (opened) for (const previous of previousValue) renderItem(previous, true);
      }
    }
    section.appendChild(list);
    return section;
  });
  for (const id of [...v.lines.keys()]) if (!views.has(id)) v.lines.delete(id);
  /** @type {HTMLElement[]} */ const end = [];
  if (v.error) end.push(el('p', { class: 'docs-all-err', role: 'alert', text: t('docs.error') }));
  fill(v.body, unreadLine, ...groups, ...end);
}

/** The toast: the last action's result, with its "Cancel" while it can be undone. @param {View} v */
function drawToast(v) {
  v.toast.hidden = !v.banner;
  if (!v.banner) { fill(v.toast); return; }
  v.toast.classList.toggle('erreur', !!v.banner.erreur);
  fill(v.toast, el('span', { text: v.banner.texte }),
    v.banner.annuler ? el('button', { class: 'docs-toast-undo', type: 'button', text: t('common.cancel') }) : null);
}

/** Redraws every zone of the view. @param {View} v */
function draw(v) {
  if (v.loadValue) v.e = pruneDocumentFilters(v.e, contextItems(v));
  drawChips(v);
  drawFilters(v);
  drawBatch(v);
  drawList(v);
  drawToast(v);
}

/**
 * Reads the pages of the chosen view (up to PAGES_MAX), then redraws. A silent read keeps the
 * list on screen; a failed one is reported, a missed tick is not.
 * @param {View} v
 * @param {unknown} [opts]
 * @param {boolean} [silent]
 */
async function load(v, opts, silent) {
  const g = ++v.generation;
  if (!silent) resetUnread(v);
  if (!silent) {
    v.loadValue = false;
    v.error = false;
    draw(v);
  }
  /** @type {DocItem[]} */ const received = [];
  /** @type {any[]} */ const unread = [];
  /** @type {Page | undefined} */ let page;
  /** @type {string | null} */ let after = null;
  try {
    for (let n = 0; n < PAGES_MAX; n++) {
      page = await v.read(viewPath(v.e.vue, after ? { after: after } : {}), opts);
      if (g !== v.generation) return;
      if (page && Array.isArray(page.items)) received.push(...page.items);
      const pageUnread = page && page.unread;
      if (Array.isArray(pageUnread)) {
        for (const part of pageUnread) if (!unread.includes(part)) unread.push(part);
      }
      after = nextCursor(page);
      if (!after) break;
    }
  } catch (err) {
    if (g !== v.generation) return;
    // A missed tick is not reported as an error: the list stays.
    if (!missedTick(err)) v.error = true;
    v.loadValue = v.loadValue || !silent;
    draw(v);
    return;
  }
  if (g !== v.generation) return;
  v.listUnread = unread;
  v.items = received;
  v.accounts = (page && page.counts) || v.accounts;
  v.loadValue = true;
  v.error = false;
  v.leaving.clear();
  const ids = new Set(v.items.map((i) => i.id));
  for (const id of [...v.checkedList]) if (!ids.has(id)) v.checkedList.delete(id);
  if (v.cursor != null && !ids.has(v.cursor)) v.cursor = null;
  if (v.onAccounts && v.accounts) v.onAccounts(v.accounts);
  draw(v);
}

/**
 * Shows the toast with `b` (or hides it), for as long as its undo allows.
 * @param {View} v
 * @param {Banner | null} b
 */
function announce(v, b) {
  if (v.bannerMinute) clearTimeout(v.bannerMinute);
  v.banner = b;
  drawToast(v);
  if (b) v.bannerMinute = setTimeout(() => { v.banner = null; drawToast(v); }, b.annuler ? UNDO_MS : UNDO_MS / 2);
}

/**
 * Sends an action to the targets of `chosenList`, then reports it and rereads.
 * @param {View} v
 * @param {string} key
 * @param {Array<DocItem | null | undefined>} chosenList
 */
async function action(v, key, chosenList) {
  const targets = actionTargets(key, chosenList);
  if (!targets.length || !v.send) return;
  const requests = actionRequests(key, targets);
  const ids = targets.map((i) => i.id);
  const cache = key === 'ranger' || (key === 'deranger' && v.e.vue === 'ranges')
    || (key === 'archiver' || key === 'restaurer')
    || (key === 'note' && v.e.vue === 'pour_moi') || (key === 'pour_moi' && v.e.vue === 'notes');
  if (cache) for (const id of ids) v.leaving.add(id);
  for (const id of ids) v.checkedList.delete(id);
  v.confirmation = null;
  drawBatch(v);
  drawList(v);
  let ok = 0;
  for (const r of requests) {
    try {
      const rep = await v.send(r.chemin, r.corps);
      // In batch: everything except unknown ones (already filed counts as done).
      ok += r.corps && r.corps.ids ? r.corps.ids.length - ((rep && rep.unknown) || []).length : 1;
    } catch (err) { /* counted further down */ }
  }
  const rate = ids.length - Math.min(ok, ids.length);
  const done = Math.min(ok, ids.length);
  const inverse = cancellation(key);
  announce(v, rate
    ? { texte: `${done ? `${doneItemLabel(key, done)} ; ` : ''}${tp('dt.batch_failed_n', { n: rate })}`, erreur: true }
    : { texte: doneItemLabel(key, done), annuler: inverse ? () => cancel(v, inverse, ids) : null });
  await load(v, undefined, true);
}

/**
 * Undoes an action on `ids`; a failure is reported in the toast.
 * @param {View} v
 * @param {string} key
 * @param {unknown[]} ids
 */
async function cancel(v, key, ids) {
  announce(v, null);
  try { await v.send(String(batchPath(key)), { ids }); } catch (err) {
    announce(v, { texte: tp('dt.undo_failed'), erreur: true });
  }
  await load(v, undefined, true);
}

/**
 * The ids of the shown lines, in the order on screen.
 * @param {View} v
 */
function shownOrder(v) {
  return [...v.body.querySelectorAll('.docs-r[data-id]')].map((n) => Number(n.getAttribute('data-id')));
}

/**
 * Checks or unchecks a line; with Shift, the range from the last one touched.
 * @param {View} v
 * @param {number} id
 * @param {boolean} withUpdate
 */
function toggleChecked(v, id, withUpdate) {
  if (withUpdate && v.anchor != null) {
    const wants = !v.checkedList.has(id);
    for (const x of filed(shownOrder(v), v.anchor, id)) (wants ? v.checkedList.add(x) : v.checkedList.delete(x));
  } else if (v.checkedList.has(id)) v.checkedList.delete(id);
  else v.checkedList.add(id);
  v.anchor = id;
  drawBatch(v);
  drawList(v);
}

/**
 * Moves the keyboard cursor to line `id` and keeps it in sight.
 * @param {View} v
 * @param {number} id
 */
function setCursor(v, id) {
  v.cursor = id;
  drawList(v);
  const n = v.body.querySelector(`.docs-r[data-id="${id}"]`);
  if (n && n.scrollIntoView) n.scrollIntoView({ block: 'nearest' });
}

/**
 * Applies a new choice of view, grouping or filter: a new view rereads from the start.
 * @param {View} v
 * @param {ViewInput | null | undefined} newItem
 */
function choose(v, newItem) {
  const before = v.e.vue;
  v.e = viewState(newItem);
  writeMemory(v.e);
  if (v.e.vue !== before) {
    v.checkedList.clear();
    v.cursor = null;
    v.anchor = null;
    v.confirmation = null;
    v.items = [];
    load(v);
    return;
  }
  draw(v);
}

/**
 * A click in the view: the series, the file actions, the batch buttons, the group and line
 * checkboxes, and the cursor on a line.
 * @param {View} v
 * @param {MouseEvent} ev
 */
function onColumnClick(v, ev) {
  const target = ev.target instanceof Element ? ev.target : null;
  const of = (/** @type {string} */ s) => (target ? target.closest(s) : null);
  const m = byId(v);
  /** @type {Element | null} */ let b;
  if ((b = of('[data-serie]'))) {
    const k = String(b.getAttribute('data-serie'));
    if (v.expandedSeries.has(k)) v.expandedSeries.delete(k); else v.expandedSeries.add(k);
    return drawList(v);
  }
  if ((b = of('[data-ranger]'))) {
    const it = m.get(Number(b.getAttribute('data-ranger')));
    return it && action(v, 'ranger', [it]);
  }
  if ((b = of('[data-tout]'))) {
    const g = groupUp(visible(v), groupOf(v.e), v.clock()).find((x) => x.cle === (b ? b.getAttribute('data-tout') : null));
    return g && action(v, 'ranger', g.items);
  }
  if ((b = of('[data-geste]'))) {
    const key = String(b.getAttribute('data-geste'));
    const chosenList = [...v.checkedList].map((id) => m.get(id)).filter(Boolean);
    if (key === 'archiver') {
      v.confirmation = { cle: key, cibles: actionTargets(key, chosenList) };
      return drawBatch(v);
    }
    return action(v, key, chosenList);
  }
  if (of('[data-confirmer]') && v.confirmation) {
    return action(v, v.confirmation.cle, v.confirmation.cibles);
  }
  if (of('[data-renoncer]')) { v.confirmation = null; return drawBatch(v); }
  if (of('[data-decocher]')) { v.checkedList.clear(); drawBatch(v); return drawList(v); }
  if (of('.docs-toast-undo') && v.banner && v.banner.annuler) return v.banner.annuler();
  if (target && target.classList.contains('docs-g-case')) {
    const sec = of('.docs-g');
    const g = sec && groupUp(visible(v), groupOf(v.e), v.clock()).find((x) => x.cle === sec.getAttribute('data-groupe'));
    if (!g) return;
    const all = g.items.every((i) => v.checkedList.has(i.id));
    for (const i of g.items) (all ? v.checkedList.delete(i.id) : v.checkedList.add(i.id));
    drawBatch(v);
    return drawList(v);
  }
  if (target && target.classList.contains('docs-r-case')) {
    const r = of('.docs-r');
    return r && toggleChecked(v, Number(r.getAttribute('data-id')), ev.shiftKey);
  }
  // Shift+click on a line: a range of checkboxes, not an opened link.
  const r = of('.docs-r');
  if (r && ev.shiftKey && v.anchor != null) {
    ev.preventDefault();
    return toggleChecked(v, Number(r.getAttribute('data-id')), true);
  }
  if (r) v.cursor = Number(r.getAttribute('data-id'));
}

/**
 * Mounts the view in `racine`. `lire(chemin, opts)` returns the page `{items, has_more,
 * next_cursor, counts}`; `envoyer(chemin, corps)` does the POST of an action;
 * `surComptes(counts)` receives the counts at each read (the tab badge). `maintenant`
 * freezes the clock (tests).
 * @param {Element} root
 * @param {MountOptions} opts
 */
export function mount(root, opts) {
  const v = createView(root, opts);
  v.column.addEventListener('click', (ev) => onColumnClick(v, ev));
  wireEvents(v, {
    act: (key, list) => action(v, key, list),
    toggle: (id, withUpdate) => toggleChecked(v, id, withUpdate),
    setCursor: (id) => setCursor(v, id),
    shown: () => shownOrder(v),
    byId: () => byId(v),
    drawBatch: () => drawBatch(v),
    drawList: () => drawList(v),
  });
  load(v);
  addEventListener('odea:context-filter', () => load(v, undefined, true));
  return { relire: (/** @type {unknown} */ o) => load(v, o, true) };
}
