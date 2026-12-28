import { $, clear, h } from '../core/core.ts';
import { refNodes, renderText } from '../messages/messages.ts';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.ts';
import { t } from '../i18n/i18n.ts';
import { optionConfidenceText } from '../messages/card-signals-pure.ts';
import { sceneTint } from '../core/tints-pure.ts';
import { formatHourMinute } from '../core/formats-pure.ts';
import { closeNoteOf, ptState } from './for-you-shared.ts';
import { isQuestionParagraph } from './for-you-pure.ts';
import { splitQuestion } from './for-you-frieze-pure.ts';
import { bodySize, cardHeight, textareaAutoHeight, titleSize } from './for-you-shape-pure.ts';
import { imageSpan } from './for-you-images-pure.ts';

export type Row = import('./for-you-frieze-pure.ts').Row;
export type ShapeLayout = import('./for-you-shape-pure.ts').ShapeLayout;

const question = (card: HTMLElement) => ptState.data
  && ptState.data.questions.find((x) => x.request_id === Number(card.dataset.rid));

function headline(card: HTMLElement) {
  const existing = $('.pt-ctitle', card);
  if (existing) {
    if ((existing.textContent || '').length > 90) existing.classList.add('pt-fr-long');
    return;
  }
  const q = question(card);
  const body = $('.pt-cbody', card);
  if (!q || !body) return;
  const { title, body: rest } = splitQuestion(q.content);
  if (!title) return;
  body.before(h('h2', { class: 'pt-ctitle' + (title.length > 90 ? ' pt-fr-long' : '') }, refNodes(title)));
  if (rest) clear(body).append(...h('div', null, renderText(rest)).childNodes);
  else body.remove();
}

function showConfidences(card: HTMLElement) {
  const q = question(card);
  if (!q) return;
  const buttons = ([...card.querySelectorAll('.pt-copt')] as HTMLElement[]);
  const hasConf = !!$('.pt-fr-conf', card);
  buttons.forEach((button, i) => {
    const adv = $('.pt-advice', button);
    const label = $('.pt-copt-l', button);
    if (adv && label && adv.parentElement !== label) label.appendChild(adv);
    if (hasConf) return;
    const text = optionConfidenceText(q.confidences, i, currentAppLanguage());
    if (!text) return;
    const bar = h('i', { style: `--sure:${Number(q.confidences && q.confidences[i]) || 0}%` });
    button.appendChild(h('span', { class: 'pt-fr-conf', title: tp('card.confidence_tip') }, text, bar));
  });
}

function syncFieldSize(card: HTMLElement) {
  const field = ($('.pt-text', card) as HTMLTextAreaElement | null);
  if (!field || !field.style) return;
  const hasOptions = !!card.querySelector('.pt-copt');
  const hasText = Boolean(field.value && field.value.trim().length);
  field.style.height = 'auto';
  const next = textareaAutoHeight({ hasOptions, hasText, scrollHeight: field.scrollHeight || 0 });
  field.style.height = `${next.height}px`;
  field.style.overflowY = next.overflow ? 'auto' : 'hidden';
}

function syncSend(card: HTMLElement) {
  const send = ($('.pt-reply .btn.primary', card) as HTMLButtonElement | null);
  const field = ($('.pt-text', card) as HTMLTextAreaElement | null);
  const travelling = ptState.inFlight.has(Number(card.dataset.rid));
  if (send) send.disabled = travelling || (!$('.pt-opt input:checked', card) && !(field && field.value.trim()));
  syncFieldSize(card);
}

export function armCard(card: HTMLElement) {
  const rid = Number(card.dataset.rid);
  if (closeNoteOf(rid).open) card.classList.add('pt-fr-closing');
  syncSend(card);
  if (card.dataset.armed) return;
  card.dataset.armed = '1';
  for (const type of ['input', 'change', 'reset']) card.addEventListener(type, () => syncSend(card));
  card.addEventListener('click', (ev: MouseEvent) => {
    const close = (ev.target as Element).closest('.pt-close');
    if (!close || !card.closest('.pt-frise, .pt-p2')) return;
    ev.stopPropagation();
    const note = $('.pt-close-note', card);
    if (card.classList.contains('pt-fr-closing')) {
      if (note) note.focus();
      return;
    }
    closeNoteOf(rid).open = true;
    card.classList.add('pt-fr-closing');
    window.dispatchEvent?.(new Event('pt-card-grew'));
    if (note) note.focus();
  }, true);
}

const SIDE = '.pt-copts, .pt-sys-seen, .pt-reconnect, .pt-free, .pt-fr-reply, .pt-fr-no-choice, .pt-fr-open, .pt-dk-panels, .pt-dk-unsent, .pt-dk-open, .pt-fr-open-doc, .pt-qstat';

function markFinalQuestion(card: HTMLElement) {
  const body = $('.pt-cbody', card);
  if (!body) return;
  const blocks = ([...(body.children || [])] as HTMLElement[]).filter((n) => n.nodeType === 1);
  if (!blocks.length) return;
  const hasLead = blocks.length > 1 || !!$('.pt-ctitle', card);
  const last = blocks[blocks.length - 1];
  if (hasLead && last.tagName === 'P' && isQuestionParagraph(last.textContent)) {
    last.classList.add('p2-question-line');
  }
}

function columns(card: HTMLElement) {
  let scrollBody = $(':scope > .p2-scroll-body', card);
  let text = $('.pt-oc-text', scrollBody || card);
  let side = $('.pt-oc-side', card);
  if (!text) {
    scrollBody = h('div', { class: 'p2-scroll-body' });
    text = h('div', { class: 'pt-oc-text' });
    const singleColumn = (card.matches('.pt-fr-past-entry') && !card.querySelector('.pt-fr-open-doc'))
      || (card.matches('.pt-fr-past') && !card.querySelector('.pt-copts, .pt-fr-reply, .pt-fr-no-choice, .pt-fr-open-doc'));
    side = singleColumn ? null : h('div', { class: 'pt-oc-side' });
    for (const child of ([...card.children] as HTMLElement[])) {
      if (child.matches('.pt-stamp, .pt-actions, .pt-autos, .pt-cwho')) continue;
      (side && child.matches(SIDE) ? side : text).appendChild(child);
    }
    text.appendChild(h('div', { class: 'p2-reading-fade', 'aria-hidden': 'true' }));
    scrollBody.append(text);
    card.append(scrollBody);
    if (side && side.children.length) card.append(side);
    else side = null;
  }
  const title = $('.pt-ctitle', card);
  if (title && title.parentElement !== text) text.prepend(title);
  if (side && !card.matches('.pt-fr-past') && (side.querySelector('.pt-copts, .pt-free')) && !$('.p2-dock-head', side)) {
    const dockHead = h('div', { class: 'p2-dock-head' }, h('span', { class: 'p2-eyebrow', text: tp('visio.answer_btn') }));
    const qhead = $('.pt-free .pt-qhead', side);
    if (qhead) dockHead.appendChild(qhead);
    side.prepend(dockHead);
  }
  markFinalQuestion(text);
  const mobile = window.matchMedia('(max-width: 760px)').matches;
  const field = ($('.pt-free .pt-text', card) as HTMLTextAreaElement | null);
  if (field && card.querySelector('.pt-copt')) field.placeholder = mobile ? tp('pt.opt_placeholder_short') : t('pt.opt_placeholder');
}

function gestures(card: HTMLElement) {
  const zone = card.closest('.pt-stack');
  const row = zone && $(':scope > .pt-autos, :scope > .pt-actions', zone);
  if (!row) return;
  for (const old of card.querySelectorAll(':scope > .pt-autos, :scope > .pt-actions')) old.remove();
  card.appendChild(row);
}

function heading(card: HTMLElement, row: Row | undefined) {
  card.style.setProperty('--tint-dark', row?.color || 'var(--muted)');
  card.style.setProperty('--tint-light', (row?.color && sceneTint(row.color, true)) || 'var(--muted)');
  const thread = $('.pt-cfil', card);
  if (thread && thread.textContent?.startsWith('· ')) thread.textContent = thread.textContent.slice(2);
  const who = $(':scope > .pt-cwho', card);
  if (!who || !row?.at) return;
  let hour = $('.pt-tab-time', who);
  if (!hour) who.appendChild(hour = h('time', { class: 'pt-tab-time', datetime: row.at }));
  hour.textContent = formatHourMinute(new Date(row.at), currentAppLanguage());
}

/** Reserve space and mark loading to prevent layout shift on image load. */
function holdImages(card: HTMLElement) {
  for (const img of ([...card.querySelectorAll('.pt-cbody img.msg-img')] as HTMLImageElement[])) {
    if (img.parentElement?.classList.contains('pt-fr-img')) continue;
    const box = h('span', { class: 'pt-fr-img', dataset: { wait: tp('frise.image_loading'), span: img.dataset.span || 'full' } });
    img.before(box);
    box.appendChild(img);
    img.loading = 'eager';
    const arrived = () => box.classList.add('pt-fr-in');
    if (img.complete) arrived(); else for (const name of ['load', 'error']) img.addEventListener(name, arrived, { once: true });
  }
}

function pairImages(card: HTMLElement) {
  const isImage = (n: Node) => n.nodeType === 1 && (n as HTMLElement).dataset.span === 'half'
    && ((n as HTMLElement).classList.contains('pt-fr-img') || (n as HTMLElement).classList.contains('pt-img-missing'));
  const isGap = (n: Node) => n.nodeType === 3 ? !(n.textContent || '').trim() : (n as Element).tagName === 'BR';
  const parents = new Set(([...card.querySelectorAll('.pt-cbody .pt-fr-img[data-span="half"], .pt-cbody .pt-img-missing[data-span="half"]')] as HTMLElement[]).map((w) => w.parentElement));
  for (const parent of parents) {
    if (!parent || parent.classList.contains('pt-img-row')) continue;
    const runs: Node[][] = [];
    let run: Node[] | null = null;
    for (const node of [...parent.childNodes]) {
      if (isImage(node)) {
        if (!run) { run = []; runs.push(run); }
        run.push(node);
      } else if (!(run && isGap(node))) run = null;
    }
    for (const r of runs.filter((x) => x.length > 1)) {
      const last = r[r.length - 1];
      for (let n = r[0].nextSibling; n && n !== last;) {
        const next = n.nextSibling;
        parent.removeChild(n);
        n = next;
      }
      const row = h('span', { class: 'pt-img-row' });
      (r[0] as ChildNode).before(row);
      for (const img of r) row.appendChild(img);
    }
  }
}

const warmed = new Set();

/** Reads the images of a question in advance. */
export function warmImages(content: string) {
  if (!content.includes('![') || warmed.has(content)) return;
  warmed.add(content);
  for (const img of ([...h('div', null, renderText(content)).querySelectorAll('img')] as HTMLImageElement[])) {
    new Image().src = img.src;
  }
}

export function dressCard(card: HTMLElement, row: Row | undefined) {
  headline(card);
  for (const img of ([...card.querySelectorAll('.pt-cbody img.msg-img')] as HTMLImageElement[])) {
    if (img.dataset.arranged) continue;
    img.dataset.arranged = '1';
    const group = img.parentElement;
    img.dataset.span = imageSpan(group ? group.querySelectorAll(':scope > img.msg-img').length : 1);
    const missing = () => (img.closest('.pt-fr-img') || img).replaceWith(h('span', { class: 'pt-img-missing', dataset: { span: img.dataset.span || 'full' }, text: tp('pt.image_missing') }));
    img.addEventListener('error', missing, { once: true });
    if (img.complete && img.naturalWidth === 0) missing();
  }
  if (!card.matches('.pt-fr-past, .pt-fr-sys')) { showConfidences(card); armCard(card); }
  gestures(card);
  columns(card);
  holdImages(card);
  pairImages(card);
  heading(card, row);
  fadeText(card, true);
  const close = $('.pt-close', card);
  if (close && close.textContent === t('pt.close_q')) close.textContent = tp('frise.close');
}

function sizeCard(card: HTMLElement, layout: ShapeLayout): number {
  const title = $('.pt-ctitle', card);
  const body = $('.pt-cbody', card);
  if (title) card.style.setProperty('--title-size', `${titleSize(layout, title.textContent || '', body ? body.textContent || '' : '')}px`);
  card.style.setProperty('--title-top', layout.narrow ? '2px' : '4px');
  card.style.setProperty('--body-size', `${bodySize(layout, body ? body.textContent || '' : '')}px`);
  card.classList.add('pt-oc', 'pt-oc-measure');
  card.style.height = '';
  const natural = card.scrollHeight;
  card.classList.remove('pt-oc-measure');
  const height = cardHeight(layout, { natural, answers: card.querySelectorAll('.pt-copt').length });
  card.style.height = `${height}px`;
  return height;
}

function fadeText(card: HTMLElement, stacked: boolean) {
  const body = stacked ? $('.pt-oc-text', card) || $('.pt-cbody', card) : $('.pt-cbody', card);
  if (!body) return;
  const mark = () => {
    body.classList.toggle('pt-more-below', body.scrollTop + body.clientHeight < body.scrollHeight - 1);
    body.classList.toggle('pt-scrolled', body.scrollTop > 1);
  };
  body.onscroll = mark;
  mark();
}

export function fitCard(card: HTMLElement, layout: ShapeLayout) {
  const holds = `${card.textContent}|${card.childElementCount}|${card.classList.contains('pt-fr-closing')}|${layout.cardWidth}|${layout.zone}|${layout.stacked}|`
    + `${card.querySelectorAll('.pt-copt.chosen, .pt-copt.checked').length}|${document.fonts?.status}`;
  if (card.dataset.holds !== holds && !card.dataset.frozen) {
    card.dataset.holds = holds;
    // Clearing height during measurement resets scrollTop; save and restore it.
    const read = [...card.querySelectorAll('.pt-oc-text, .pt-cbody, .pt-copts')].map((box) => ({ box, top: box.scrollTop }));
    card.dataset.height = String(sizeCard(card, layout));
    card.style.height = `${card.dataset.height}px`;
    for (const { box, top } of read) if (top) box.scrollTop = top;
    requestAnimationFrame(() => fadeText(card, layout.stacked));
  }
  card.classList.add('pt-oc');
  card.style.height = `${card.dataset.height}px`;
  return Number(card.dataset.height);
}
