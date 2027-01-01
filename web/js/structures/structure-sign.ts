import { $, $$, h, navigate } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { seatMark, seatOfAuthor, seatsBySession, signsSig, structureChipTipKey,
  type SignAuthor, type SignedThread, type SignOrigin, type SignSeat, type SignCrew } from './structure-sign-pure.ts';

type Author = SignAuthor | null | undefined;

const ICON_PATHS = ['M9 3h6v5H9z', 'M3 16h6v5H3z', 'M15 16h6v5h-6z', 'M12 8v4M6 16v-4h12v4'];

let crew: SignCrew | undefined;
let seats = new Map<string | number, SignSeat>();
let held = '';
let heldThread: number | undefined;

export function holdSigns(thread: object): boolean {
  const signed = thread as SignedThread & { id?: number };
  heldThread = signed.id;
  crew = signed.crew;
  seats = seatsBySession(signed);
  const sig = signsSig(signed);
  const changed = sig !== held;
  held = sig;
  return changed;
}

function signIcon(): SVGElement {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [name, value] of [['viewBox', '0 0 24 24'], ['width', '14'], ['height', '14'],
    ['aria-hidden', 'true'], ['class', 'ic ic-structure']]) svg.setAttribute(name, value);
  for (const shape of ICON_PATHS) {
    const path = document.createElementNS(NS, 'path');
    for (const [name, value] of [['d', shape], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', '1.8'], ['stroke-linecap', 'round'], ['stroke-linejoin', 'round']]) path.setAttribute(name, value);
    svg.appendChild(path);
  }
  return svg;
}

function signEl(tip: string, label: string, pressable: boolean): HTMLElement {
  const sign = h('span', { class: label ? 'st-sign st-named' : 'st-sign', title: tip, role: 'img', 'aria-label': tip, 'data-tip': tip,
    tabindex: pressable ? '0' : null },
  signIcon(), label ? h('span', { class: 'st-sign-label', text: label }) : null);
  if (pressable) sign.addEventListener('click', (event: Event) => { event.stopPropagation(); sign.focus(); });
  return sign;
}

export function seatSign(author: Author, shownName: string, threadId = heldThread): HTMLElement | null {
  if (threadId !== heldThread) return null;
  const seat = seatOfAuthor(seats, author);
  if (!seat || !crew) return null;
  const mark = seatMark(seat, crew.structure_name, shownName);
  return signEl(mark.tip, mark.label, true);
}

export function originSign(owner: object, pressable = true): HTMLElement | null {
  const origin = (owner as { structure_origin?: SignOrigin }).structure_origin;
  if (!origin) return null;
  const tip = crew?.structure_id === origin.structure_id
    ? tp('fil.structure_chip', { name: crew.structure_name }) : tp('fil.structure_word');
  return signEl(tip, '', pressable);
}

export function creatorWithoutAuthor(thread: object): string {
  return (thread as SignedThread).structure_origin?.kind === 'thread' ? tp('fil.structure_creator') : '—';
}

async function openDrawing(followed: SignCrew): Promise<void> {
  const screen = await import('./structures.ts');
  screen.aimStructure(followed.structure_id, followed.crew_id);
  navigate('/structures');
}

export function structureChip(thread: object): HTMLElement | null {
  const signed = thread as SignedThread;
  const followed = signed.crew;
  if (!followed) return null;
  const tipKey = structureChipTipKey(signed);
  return h('div', { class: 'th-structure' },
    h('button', { class: 'st-chip', type: 'button', title: tipKey ? tp(tipKey) : null,
      onclick: () => void openDrawing(followed) },
    signIcon(), h('span', { text: tp('fil.structure_chip', { name: followed.structure_name }) })));
}

export function repaintMessageSigns(box: HTMLElement, authorOf: (id: number) => Author, nameOf: (author: Author) => string): void {
  for (const card of $$('.msg[data-mid]', box) as HTMLElement[]) {
    const name = $('.msg-who .msg-name', card);
    if (!name) continue;
    $('.msg-who .st-sign', card)?.remove();
    const author = authorOf(Number(card.dataset.mid));
    const sign = seatSign(author, nameOf(author));
    if (sign) name.after(sign);
    $('.msg-head', card)?.classList.toggle('st-seated', !!sign?.classList.contains('st-named'));
  }
}
