import { h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { isDrag } from './structure-view-pure.ts';
import type { Point } from './structure-zoom-pure.ts';

export interface Toolbar { bar: HTMLElement; setLinking(picked: number | null): void }

export function toolbar(stage: HTMLElement, addSeat: (at: Point | null) => void, toggleLinking: () => void): Toolbar {
  let from: Point | null = null;
  let dropped = false;
  const seat = h('button', { type: 'button', class: 'btn small st-tool', dataset: { tool: 'seat' }, text: tp('structures.tool_seat') }) as HTMLElement;
  seat.addEventListener('pointerdown', (event: PointerEvent) => {
    from = { x: event.clientX, y: event.clientY };
    dropped = false;
    seat.setPointerCapture?.(event.pointerId);
  });
  seat.addEventListener('pointerup', (event: PointerEvent) => {
    if (!from || !isDrag(from, { x: event.clientX, y: event.clientY })) return;
    const frame = stage.getBoundingClientRect();
    dropped = true;
    addSeat({ x: event.clientX - frame.left, y: event.clientY - frame.top });
  });
  seat.addEventListener('click', () => {
    if (!dropped) addSeat(null);
    dropped = false;
  });
  const thread = h('button', { type: 'button', class: 'btn small st-tool', dataset: { tool: 'thread' }, 'aria-pressed': 'false',
    text: tp('structures.tool_thread'), onclick: toggleLinking }) as HTMLElement;
  const hint = h('span', { class: 'st-hint', role: 'status' }) as HTMLElement;
  return {
    bar: h('div', { class: 'st-tools' }, seat, thread, hint) as HTMLElement,
    setLinking: (picked) => {
      thread.setAttribute('aria-pressed', String(picked !== null));
      hint.textContent = picked === null ? '' : tp(picked ? 'structures.link_second' : 'structures.link_first');
    },
  };
}
