import { appendAll, clear, h } from '../core/core-dom.ts';
import { overview } from './structure-view-pure.ts';
import type { Box, Camera, Size } from './structure-zoom-pure.ts';

const FRAME: Size = { width: 156, height: 96 };

function place(box: HTMLElement, frame: Box): void {
  box.style.setProperty('left', `${frame.x - frame.width / 2}px`);
  box.style.setProperty('top', `${frame.y - frame.height / 2}px`);
  box.style.setProperty('width', `${frame.width}px`);
  box.style.setProperty('height', `${frame.height}px`);
}

export function paintMini(mini: HTMLElement, nodes: readonly (Box & { id: string })[], camera: Camera, view: Size, selected: string | null): void {
  const small = overview(nodes, camera, view, FRAME);
  clear(mini);
  appendAll(mini, small.boxes.map((frame, index) => {
    const dot = h('i', { class: nodes[index]?.id === selected ? 'me' : '' });
    place(dot as HTMLElement, frame);
    return dot;
  }));
  const seen = h('b') as HTMLElement;
  place(seen, small.window);
  mini.appendChild(seen);
}
