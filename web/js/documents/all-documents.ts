
import {
  UNDO_MS, GROUPS, PERIODS, VIEWS, lineHelp, cancellation, actionTargets, documentDims,
  viewPath, viewCount, nextCursor, viewState, groupOf, filterBy, fileAllLabel, activeFilter, batchActions,
  groupUp, checkedLabel, doneItemLabel, emptyLabel, line, lineMeta,
  range as filed, archiveQuestion, fileable, pinnable, regroupCopiedVersions, actionRequests,
  unfiltered, pruneDocumentFilters, lineSignature, batchPath,
} from './all-documents-pure.ts';
import { missedTick } from '../core/core-pure.ts';
import { resetUnread, unreadLineFor } from './all-documents-unread.ts';
import { buildDocumentCard, cardIcon } from './document-card.ts';
import { pinIcon } from '../attachments/attachments.ts';
import { pinPath } from './documents-paths-pure.ts';
import { choiceChips, createFilterBar } from '../core/filter-bar.ts';
import { t } from '../i18n/i18n.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { el, fill, readMemory, writeMemory } from './all-documents-view.ts';
import { wireEvents } from './all-documents-events.ts';

export type DocItem = import('./all-documents-basics-pure.ts').DocItem;
export type ViewInput = import('./all-documents-basics-pure.ts').ViewInput;
export type View = import('./all-documents-view.ts').View;
export type Page = import('./all-documents-view.ts').Page;
export type Banner = import('./all-documents-view.ts').Banner;
export type MountOptions = import('./all-documents-view.ts').MountOptions;
export type LineView = import('./all-documents-view.ts').LineView;

const PAGES_MAX = 20;

export function chipList(accounts: Record<string, unknown> | null): [string, string, string?][] {
  return VIEWS.map((v) => [v.cle, t('docs.vue_' + v.cle) || v.libelle, viewCount(accounts, v.cle)]);
}

function docSignTrad(l: LineView | null | undefined): string {
  if (!l || !l.signe) return '';
  const map: Record<string, string> = { nouveau: 'docs.state_nouveau', ouvert: 'docs.state_ouvert', fermé: 'docs.state_ferme',
    modifié: 'docs.state_modifie', lu: 'docs.state_lu', rangé: 'docs.state_range', note: 'docs.state_note' };
  if (map[l.signe]) return t(map[l.signe]);
  const m = /^(\d+) à trancher$/.exec(l.signe);
  if (m) return t('docs.state_a_trancher', { n: m[1] });
  return l.signe;
}

function tradUnderDoc(under: string | undefined): string | undefined {
  if (!under) return under;
  return under.replace(/ · ouvert\b/, ` · ${t('docs.state_ouvert')}`).replace(/ · fermé\b/, ` · ${t('docs.state_ferme')}`);
}

/** Non-leaving items. */
function contextItems(v: View) {
  return v.items.filter((i) => !v.leaving.has(i.id));
}

/** Map by id. */
function byId(v: View) {
  return new Map(v.items.map((i) => [i.id, i]));
}

/** Visible items. */
function visible(v: View) {
  return filterBy(contextItems(v), v.e, v.clock());
}

/** Build view. */
function createView(root: Element, opts: MountOptions): View {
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
  const v: View = {
    root, read: opts.read, send: opts.send, onAccounts: opts.onAccounts,
    clock: opts.now || (() => new Date()),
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

// Redraw only when signature changes so polling preserves focus.
/** Redraw zone. */
function redraw(zone: HTMLElement, sig: string, build: () => Array<Node | string | null | false | undefined>) {
  if (zone.dataset.sig === sig) return;
  zone.dataset.sig = sig;
  fill(zone, ...build());
}

/** View chips. */
function drawChips(v: View) {
  const list = chipList(v.accounts);
  redraw(v.chips, JSON.stringify([v.e.vue, list]), () => [
    choiceChips(list, v.e.vue, (vue) => choose(v, { ...v.e, vue }), tp('dt.aria_tabs'))]);
  // Keep active chip scrolled into view on mobile.
  const seg = v.chips.firstElementChild;
  const on = seg && seg.querySelector('.on');
  if (seg && on instanceof HTMLElement && on.offsetLeft + on.offsetWidth > seg.clientWidth) seg.scrollLeft = on.offsetLeft;
}

function drawFilters(v: View) {
  // Filter options depend on the chip only, not the search query, so controls stay put.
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

/** Sort bar. */
function drawSort(v: View, n: number) {
  v.sortEl.hidden = !n;
  if (!n) return;
  redraw(v.sortEl, JSON.stringify([n, groupOf(v.e), tp('dt.flt_group')]), () => [
    el('span', { class: 'docs-sort-n', text: tn('docs.n_documents', n) }),
    choiceChips(GROUPS.map((g) => [g.cle, t('docs.groupe_' + g.cle)]), groupOf(v.e),
      (groupe) => choose(v, { ...v.e, groupe }), tp('dt.flt_group'))]);
}

/** Batch bar. */
function drawBatch(v: View) {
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

function lineNode(v: View, item: DocItem, l: LineView, underCopy: boolean): HTMLElement {
  const checked = v.checkedList.has(item.id);
  const slotEl = el('input', { type: 'checkbox', class: 'docs-r-case', 'aria-label': tp('dt.check_aria', { titre: l.titre }) });
  slotEl.checked = checked;
  const pinAction = l.pinnable
    ? el('button', {
      class: `doc-l-pin${l.pinned ? ' on' : ''}`,
      type: 'button',
      'aria-pressed': String(l.pinned),
      title: l.pinned ? tp('docs.pin_on_tip') : tp('docs.pin_off_tip'),
      'aria-label': tp(l.pinned ? 'docs.unpin_aria' : 'docs.pin_aria', { titre: l.titre }),
      'data-pin': item.id,
    }, pinIcon(l.pinned, 13))
    : null;
  const fileAction = l.rangeable
    ? el('button', { class: 'docs-r-file', type: 'button', title: tp('dt.file_tip'), 'aria-label': t('docs.dismiss'), 'data-ranger': item.id },
      cardIcon('check', 14), el('span', { class: 'docs-r-file-l', text: t('docs.dismiss') }))
    : (!pinAction ? el('span', { class: 'docs-r-file-empty' }) : null);
  return buildDocumentCard({
    id: Number(item.id),
    threadId: l.filId,
    title: l.titre,
    tooltip: lineHelp(l),
    href: l.chemin,
    isNew: l.nouveau,
    showDot: false, // NEW badge and bold title already mark unread.
    isSingleDoc: item.nature !== 'decide',
    checked,
    cursor: v.cursor === item.id,
    pinned: l.pinned,
    filed: false,
    underCopy,
    versionMax: l.versionMax,
    round: l.round,
    draft: l.draft,
    inPreparation: l.inPreparation,
    signLabel: docSignTrad(l),
    signClass: l.classe,
    extraBadges: [l.nextVersionBadge, l.roleBadge, l.attachedBadge].filter((b): b is NonNullable<typeof b> => Boolean(b)),
    excerpt: l.excerpt,
    previewIds: l.previewIds || [],
    metaParts: lineMeta(l, groupOf(v.e)),
    whatsNew: l.nouveautes,
    progress: l.progress,
    leading: l.inPreparation ? null : el('label', { class: 'docs-r-cc' }, slotEl),
    actions: [pinAction, fileAction],
  });
}

function drawList(v: View) {
  const moment = v.clock();
  // Surface unread spaces so failed reads do not look empty; update only on text change for screen readers.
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
    const groupKey = g.cle;
    const prepGroup = groupKey === 'tpreparation';
    const section = el('section', { class: `docs-g${prepGroup ? ' is-preparation' : ''}`, 'data-groupe': groupKey },
      el('div', { class: 'docs-g-h' },
        prepGroup ? null : el('label', { class: 'docs-r-cc' }, gSlot),
        title,
        g.sous ? el('span', { class: `docs-g-s${/fermé|closed/i.test(g.sous) ? ' ferme' : ''}`, text: tradUnderDoc(g.sous) }) : null,
        el('span', { class: 'docs-g-n', text: String(g.items.length) }),
        everyOne ? el('button', { class: 'chip ghost docs-g-file', type: 'button', 'data-tout': g.cle, text: everyOne }) : null));
    const list = el('div', { class: 'docs-g-l', role: 'list' });
    const renderItem = (item: DocItem, underCopy: boolean = false) => {
      const l = line(item, moment);
      const progSig = l.progress ? `${l.progress.decided}/${l.progress.total}` : '';
      const sig = `${lineSignature(l, groupOf(v.e), v.checkedList.has(item.id), v.cursor === item.id)}|${l.versionMax || ''}|${l.round || ''}|${l.draft ? 1 : 0}|${progSig}|${underCopy ? 1 : 0}|${(l.previewIds || []).join(',')}|${l.excerpt || ''}`;
      const already = v.lines.get(item.id);
      let node: HTMLElement;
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
    if (prepGroup) {
      section.appendChild(el('p', { class: 'docs-g-hint', text: t('docs.tour_preparation_hint') }));
    }
    return section;
  });
  for (const id of [...v.lines.keys()]) if (!views.has(id)) v.lines.delete(id);
  const end: HTMLElement[] = [];
  if (v.error) end.push(el('p', { class: 'docs-all-err', role: 'alert', text: t('docs.error') }));
  fill(v.body, unreadLine, ...groups, ...end);
}

/** Toast banner. */
function drawToast(v: View) {
  v.toast.hidden = !v.banner;
  if (!v.banner) { fill(v.toast); return; }
  v.toast.classList.toggle('erreur', !!v.banner.erreur);
  fill(v.toast, el('span', { text: v.banner.texte }),
    v.banner.annuler ? el('button', { class: 'docs-toast-undo', type: 'button', text: t('common.cancel') }) : null);
}

/** Draw view. */
function draw(v: View) {
  if (v.loadValue) v.e = pruneDocumentFilters(v.e, contextItems(v));
  drawChips(v);
  drawFilters(v);
  drawBatch(v);
  drawList(v);
  drawToast(v);
}

async function load(v: View, opts?: unknown, silent?: boolean) {
  const g = ++v.generation;
  if (!silent) resetUnread(v);
  if (!silent) {
    v.loadValue = false;
    v.error = false;
    draw(v);
  }
  const received: DocItem[] = [];
  const unread: any[] = [];
  let page: Page | undefined;
  let after: string | null = null;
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
    // Do not report missed poll ticks as errors; keep existing list.
    if (!missedTick((err as Parameters<typeof missedTick>[0]))) v.error = true;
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

function announce(v: View, b: Banner | null) {
  if (v.bannerMinute) clearTimeout(v.bannerMinute);
  v.banner = b;
  drawToast(v);
  if (b) v.bannerMinute = setTimeout(() => { v.banner = null; drawToast(v); }, b.annuler ? UNDO_MS : UNDO_MS / 2);
}

function announceError(v: View, text: string) {
  announce(v, { texte: text, erreur: true });
}

async function action(v: View, key: string, chosenList: Array<DocItem | null | undefined>) {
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
      // Batch count excludes unknown IDs (already-filed docs count as done).
      ok += r.corps && r.corps.ids ? r.corps.ids.length - ((rep && rep.unknown) || []).length : 1;
    } catch (err) {}
  }
  const rate = ids.length - Math.min(ok, ids.length);
  const done = Math.min(ok, ids.length);
  const inverse = cancellation(key);
  if (rate) announceError(v, `${done ? `${doneItemLabel(key, done)} ; ` : ''}${tp('dt.batch_failed_n', { n: rate })}`);
  else announce(v, { texte: doneItemLabel(key, done), annuler: inverse ? () => cancel(v, inverse, ids) : null });
  await load(v, undefined, true);
}

async function cancel(v: View, key: string, ids: unknown[]) {
  announce(v, null);
  try { await v.send(String(batchPath(key)), { ids }); } catch (err) {
    announceError(v, tp('dt.undo_failed'));
  }
  await load(v, undefined, true);
}

async function pinOne(v: View, item: DocItem, btn: HTMLButtonElement) {
  if (!pinnable(item) || !v.send || btn.disabled) return;
  const tid = Number(item.thread_id);
  const docId = Number(item.id);
  if (!Number.isInteger(tid) || tid <= 0 || !Number.isInteger(docId) || docId <= 0) return;
  const action = item.pinned_at ? 'unpin' : 'pin';
  btn.disabled = true;
  try {
    await v.send(pinPath(tid, 'travail', docId, action), undefined);
    await load(v, undefined, true);
  } catch (err) {
    announceError(v, tp('docs.pin_failed'));
  } finally {
    btn.disabled = false;
  }
}

function shownOrder(v: View) {
  return [...v.body.querySelectorAll('.docs-r[data-id]')].map((n) => Number(n.getAttribute('data-id')));
}

function toggleChecked(v: View, id: number, withUpdate: boolean) {
  if (withUpdate && v.anchor != null) {
    const wants = !v.checkedList.has(id);
    for (const x of filed(shownOrder(v), v.anchor, id)) (wants ? v.checkedList.add(x) : v.checkedList.delete(x));
  } else if (v.checkedList.has(id)) v.checkedList.delete(id);
  else v.checkedList.add(id);
  v.anchor = id;
  drawBatch(v);
  drawList(v);
}

function setCursor(v: View, id: number) {
  v.cursor = id;
  drawList(v);
  const n = v.body.querySelector(`.docs-r[data-id="${id}"]`);
  if (n && n.scrollIntoView) n.scrollIntoView({ block: 'nearest' });
}

function choose(v: View, newItem: ViewInput | null | undefined) {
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

function onColumnClick(v: View, ev: MouseEvent) {
  const target = ev.target instanceof Element ? ev.target : null;
  const of = (s: string) => (target ? target.closest(s) : null);
  const m = byId(v);
  let b: Element | null;
  if ((b = of('[data-serie]'))) {
    const k = String(b.getAttribute('data-serie'));
    if (v.expandedSeries.has(k)) v.expandedSeries.delete(k); else v.expandedSeries.add(k);
    return drawList(v);
  }
  if ((b = of('[data-ranger]'))) {
    const it = m.get(Number(b.getAttribute('data-ranger')));
    return it && action(v, 'ranger', [it]);
  }
  if ((b = of('[data-pin]'))) {
    const it = m.get(Number(b.getAttribute('data-pin')));
    return it && pinOne(v, it, b as HTMLButtonElement);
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
  // Shift+click on a line selects a range instead of opening the link.
  const r = of('.docs-r');
  if (r && ev.shiftKey && v.anchor != null) {
    ev.preventDefault();
    return toggleChecked(v, Number(r.getAttribute('data-id')), true);
  }
  if (r) v.cursor = Number(r.getAttribute('data-id'));
}

export function mount(root: Element, opts: MountOptions) {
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
  return { relire: (o: unknown) => load(v, o, true) };
}
