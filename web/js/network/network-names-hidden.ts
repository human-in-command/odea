import { $, h } from '../core/core.ts';
import { hideNames, namesHidden, showNames, takeHeldView } from '../core/names-hidden.ts';
import type { NameMask } from '../core/names-hidden-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { showBoard } from './network-circuit-threads.ts';
import { networkFilter, restoreFilter } from './network-filter.ts';
import { graph } from './network-graph.ts';
import { packView, unpackView } from './network-names-hidden-pure.ts';
import type { CarriedView, PackedView } from './network-names-hidden-pure.ts';
import { partitionProject, restorePartitionProject } from './network-partition.ts';
import { replayCut, resetReplay } from './network-timeline.ts';
import { filteredOverview } from './network-view-state.ts';

const scene = graph as unknown as Pick<CarriedView, 'seats' | 'rim' | 'framedDistance'> & { circuitBoard?: CarriedView['board'] };

function shownView(): CarriedView {
  const at = graph.G?.camera().position, to = graph.G?.controls().target;
  return {
    seats: scene.seats, rim: scene.rim, board: scene.circuitBoard, framedDistance: scene.framedDistance, filter: [...networkFilter()], cut: replayCut(), chosenProject: partitionProject(),
    camera: at && to && graph.framed
      ? { position: { x: at.x, y: at.y, z: at.z }, target: { x: to.x, y: to.y, z: to.z }, userMoved: true } : null,
  };
}

const toInvented = (mask: NameMask) => {
  mask.masked(filteredOverview());
  return packView(shownView(), { project: (name) => mask.text('repo', name), key: mask.key, person: (name) => mask.text('person', name) });
};
const toReal = ({ original }: NameMask) => packView(shownView(), { project: original, key: original, person: original });

export function toggleNames(): void {
  if (namesHidden()) showNames(toReal); else void hideNames(toInvented);
}

export function namesButton(): HTMLElement {
  const on = namesHidden();
  return h('button', { class: `gtool gtool-names${on ? ' on' : ''}`, type: 'button', 'aria-pressed': String(on),
    text: tr('names.hide'), title: tp(on ? 'names.show_tip' : 'names.hide_tip'), onclick: toggleNames });
}

function showSign() {
  $('header.top').append(h('div', { class: 'names-hidden-sign', role: 'status' },
    h('span', { text: tr('names.sign') }),
    h('button', { class: 'btn small', type: 'button', text: tr('names.show'), title: tp('names.show_tip'), onclick: toggleNames })));
}

function carryOver() {
  const packed = takeHeldView() as PackedView | null;
  if (!packed) return;
  const view = unpackView(packed);
  if (view.seats) scene.seats = view.seats;
  if (view.rim) scene.rim = view.rim;
  if (view.camera) { graph.keptView = view.camera; graph.framed = true; scene.framedDistance = view.framedDistance; }
  if (view.board) showBoard('', view.board);
  restoreFilter(view.filter);
  resetReplay(view.cut);
  restorePartitionProject(view.chosenProject ?? null);
}

carryOver();
if (namesHidden()) showSign();
