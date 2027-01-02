import { tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { archivedLines, chooseStructure } from './structure-catalog-pure.ts';
import type { StructureLine } from './structure-catalog-pure.ts';
import type { Shelf } from './structure-catalog.ts';
import { source } from './structure-source.ts';

export interface ShelfHost {
  editable(): boolean;
  reload(): Promise<void>;
  opened(): void;
}

let open = false;
let failure = '';
let reasons: Record<number, string> = {};
let aimed: number | null = null;

export function aimShelf(id: number): void {
  aimed = id;
}

export function unfoldAimed(): ((repaint: () => void, host: HTMLElement) => void) | null {
  const target = aimed;
  aimed = null;
  if (!archivedLines().some((line) => line.id === target)) return null;
  open = true;
  return (repaint, host) => void readReasons().then(() => {
    repaint();
    host.querySelector(`[data-archived="${target}"]`)?.scrollIntoView?.({ block: 'nearest' });
  });
}

export function forgetReason(id: number): void {
  delete reasons[id];
}

async function readReasons(): Promise<void> {
  const missing = archivedLines().filter((line) => reasons[line.id] === undefined);
  const read = await Promise.all(missing.map((line) => source.archiveReason(line.id).then((why) => [line.id, why] as const, () => null)));
  reasons = { ...reasons, ...Object.fromEntries(read.filter((entry) => !!entry)) };
}

async function duplicate(line: StructureLine, host: ShelfHost): Promise<void> {
  const copy = await source.duplicate(line.id, tp('structures.copy_name', { name: line.name }).slice(0, 100));
  chooseStructure(copy.id);
  host.opened();
}

export function shelfOf(host: ShelfHost, repaint: () => void): Shelf {
  const act = (gesture: () => Promise<unknown>): void => {
    failure = '';
    void gesture().then(() => host.reload()).catch((error: unknown) => { failure = flawOf(error).why; }).then(repaint);
  };
  return {
    lines: archivedLines(),
    reasons,
    open,
    failure,
    toggle: () => {
      open = !open;
      repaint();
      if (open) void readReasons().then(repaint);
    },
    restore: host.editable() ? (id) => act(() => source.restore(id)) : null,
    duplicate: host.editable() ? (line) => act(() => duplicate(line, host)) : null,
  };
}
