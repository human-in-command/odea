import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import {
  STRUCTURE_LAYER_KEY,
  normalizeStructureLayer,
  readStructureLayer,
  structureLayerShown,
  writeStructureLayer,
} from './network-structure-layer-pure.ts';

const ICON_PATHS = ['M9 3h6v5H9z', 'M3 16h6v5H3z', 'M15 16h6v5h-6z', 'M12 8v4M6 16v-4h12v4'];

function storage() {
  try { return window.localStorage; } catch { return null; }
}

const PHONE = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
  ? window.matchMedia('(max-width: 899px)')
  : null;

let layerOn = readStructureLayer(storage());
const controls: HTMLElement[] = [];

function htmlAll(root: ParentNode, sel: string): HTMLElement[] {
  return [...root.querySelectorAll(sel)] as HTMLElement[];
}

function htmlClosest(el: EventTarget | null, sel: string): HTMLElement | null {
  const target = el as { closest?: (selector: string) => Element | null } | null;
  return target && typeof target.closest === 'function' ? target.closest(sel) as HTMLElement | null : null;
}

function syncControls(): void {
  const chosen = layerOn ? 'on' : 'off';
  for (const box of controls) {
    for (const btn of htmlAll(box, '[data-structures-choice]')) {
      const on = btn.dataset.structuresChoice === chosen;
      btn.classList.toggle('on', on);
      btn.setAttribute('aria-checked', on ? 'true' : 'false');
    }
  }
}

function updateControlLabels(): void {
  const title = tp('net.layer_structures');
  for (const box of controls) {
    box.setAttribute('aria-label', title);
    const heading = box.querySelector('.menu-theme-t');
    if (heading) heading.textContent = title;
    const seg = box.querySelector('.seg-structures');
    if (seg) seg.setAttribute('aria-label', title);
    for (const btn of htmlAll(box, '[data-structures-choice]')) {
      btn.textContent = tp(btn.dataset.structuresChoice === 'on' ? 'net.layer_structures_on' : 'net.layer_structures_off');
    }
  }
}

function emitChange(): void {
  if (typeof dispatchEvent === 'function') {
    dispatchEvent(new CustomEvent('odea:network-structures', { detail: { on: layerOn } }));
  }
}

export function isStructureLayerOn(): boolean {
  return layerOn;
}

function isPhoneViewport(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    && !!window.matchMedia('(max-width: 899px)').matches;
}

export function structureLayerActive(): boolean {
  return structureLayerShown(layerOn, isPhoneViewport());
}

export function setStructureLayer(on: unknown): boolean {
  const next = normalizeStructureLayer(on);
  const changed = next !== layerOn;
  layerOn = next;
  writeStructureLayer(storage(), layerOn);
  syncControls();
  if (changed) emitChange();
  return changed;
}

export function structureIcon(): SVGElement {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [name, value] of [['viewBox', '0 0 24 24'], ['width', '12'], ['height', '12'],
    ['aria-hidden', 'true'], ['class', 'ic-structure']]) svg.setAttribute(name, value);
  for (const shape of ICON_PATHS) {
    const path = document.createElementNS(NS, 'path');
    for (const [name, value] of [['d', shape], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', '1.8'], ['stroke-linecap', 'round'], ['stroke-linejoin', 'round']]) path.setAttribute(name, value);
    svg.appendChild(path);
  }
  return svg;
}

export function structureSign(tip: string): HTMLElement {
  return h('span', { class: 'gl-structure', title: tip }, structureIcon());
}

export function structureLayerControl(): HTMLElement {
  const title = tp('net.layer_structures');
  const box = h('div', { class: 'menu-theme menu-theme-structures', role: 'group', 'aria-label': title },
    h('span', { class: 'menu-theme-t', text: title }),
    h('div', { class: 'seg seg-structures', role: 'group', 'aria-label': title },
      h('button', { type: 'button', role: 'menuitemradio', dataset: { structuresChoice: 'off' }, text: tp('net.layer_structures_off') }),
      h('button', { type: 'button', role: 'menuitemradio', dataset: { structuresChoice: 'on' }, text: tp('net.layer_structures_on') }))) as HTMLElement;
  box.addEventListener('click', (ev: MouseEvent) => {
    const btn = htmlClosest(ev.target, '[data-structures-choice]');
    if (!btn) return;
    ev.stopPropagation();
    setStructureLayer(btn.dataset.structuresChoice === 'on');
  });
  box.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
    const seg = htmlClosest(document.activeElement, '.seg-structures');
    if (!seg || !box.contains(seg)) return;
    const btns = htmlAll(seg, 'button');
    const i = btns.indexOf(document.activeElement as HTMLButtonElement);
    if (i < 0) return;
    ev.preventDefault();
    ev.stopPropagation();
    const target = btns[(i + 1) % btns.length];
    setStructureLayer(target.dataset.structuresChoice === 'on');
    target.focus();
  });
  controls.push(box);
  syncControls();
  return box;
}

if (typeof addEventListener === 'function') {
  addEventListener('odea:lang', updateControlLabels);
  addEventListener('storage', (ev: StorageEvent) => {
    if (ev.key !== null && ev.key !== STRUCTURE_LAYER_KEY) return;
    const next = readStructureLayer(storage());
    if (next === layerOn) return;
    layerOn = next;
    syncControls();
    emitChange();
  });
}

if (PHONE) {
  const onPhoneChange = () => emitChange();
  if (PHONE.addEventListener) PHONE.addEventListener('change', onPhoneChange);
  else if (PHONE.addListener) PHONE.addListener(onPhoneChange);
}
