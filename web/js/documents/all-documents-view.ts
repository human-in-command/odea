
import { memoryOf, rememberedView } from './all-documents-pure.ts';

export type DocItem = import('./all-documents-basics-pure.ts').DocItem;
export type ViewInput = import('./all-documents-basics-pure.ts').ViewInput;
export type LineView = ReturnType<typeof import('./all-documents-pure.ts').line>;
export type Page = { items?: DocItem[] | null, has_more?: boolean, next_cursor?: unknown, counts?: Record<string, unknown> | null, unread?: unknown[] };
export type Confirmation = { cle: string, cibles: DocItem[] };
export type Banner = { texte: string, annuler?: (() => void) | null, erreur?: boolean };
export type MountOptions = { read: (chemin: string, opts?: unknown) => Promise<Page>, send: (chemin: string, corps: unknown) => Promise<{ unknown?: unknown[] } | null | undefined>, onAccounts?: (counts: Record<string, unknown>) => void, now?: () => Date };
export type Finger = { r: HTMLElement, id: number, x: number, y: number, dx: number, dy: number, long: boolean, minute?: ReturnType<typeof setTimeout> };
export type View = {
  root: Element;
  read: MountOptions['read'];
  send: MountOptions['send'];
  onAccounts: MountOptions['onAccounts'];
  clock: () => Date;
  e: ReturnType<typeof import('./all-documents-basics-pure.ts').viewState>;
  items: DocItem[];
  accounts: Record<string, unknown> | null;
  loadValue: boolean;
  error: boolean;
  generation: number;
  checkedList: Set<unknown>;
  leaving: Set<unknown>;
  expandedSeries: Set<string>;
  cursor: number | null;
  anchor: number | null;
  confirmation: Confirmation | null;
  banner: Banner | null;
  bannerMinute: ReturnType<typeof setTimeout> | null;
  lines: Map<unknown, { sig: string, node: HTMLElement }>;
  listUnread: any[];
  lastUnreadText: string | null;
  unreadLine: HTMLElement | null;
  column: HTMLElement;
  head: HTMLElement;
  chips: HTMLElement;
  bar: ReturnType<typeof import('../core/filter-bar.ts').createFilterBar>;
  sortEl: HTMLElement;
  batch: HTMLElement;
  body: HTMLElement;
  toast: HTMLElement;
  finger: Finger | null;
};

const MEMORY_KEY = 'odea.documents.vue';

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Record<string, unknown> | null | undefined, ...children: ((Node | string | number | null | false | undefined))[]): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') node.className = String(v);
    else if (k === 'text') node.textContent = String(v);
    else if (v === true) node.setAttribute(k, '');
    else node.setAttribute(k, String(v));
  }
  for (const c of children) {
    if (c == null || c === false) continue;
    node.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return node;
}

export function fill(node: Element, ...children: ((Node | string | null | false | undefined))[]) {
  node.replaceChildren(...children.filter((c: Node | string | null | false | undefined): c is Node | string => c != null && c !== false));
}

// Persist chip and explicit grouping only; never persist filters that would hide pending docs.
export function readMemory() {
  try { return rememberedView(localStorage.getItem(MEMORY_KEY)); } catch (e) { return {}; }
}
export function writeMemory(e: unknown) {
  try { localStorage.setItem(MEMORY_KEY, JSON.stringify(memoryOf(e))); } catch (err) {}
}
