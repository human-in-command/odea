
import { memoryOf, rememberedView } from './all-documents-pure.js';

/**
 * @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem
 * @typedef {import('./all-documents-basics-pure.js').ViewInput} ViewInput
 * @typedef {ReturnType<typeof import('./all-documents-pure.js').line>} LineView
 * @typedef {{ items?: DocItem[] | null, has_more?: boolean, next_cursor?: unknown, counts?: Record<string, unknown> | null, unread?: unknown[] }} Page
 * @typedef {{ cle: string, cibles: DocItem[] }} Confirmation
 * @typedef {{ texte: string, annuler?: (() => void) | null, erreur?: boolean }} Banner
 * @typedef {{ read: (chemin: string, opts?: unknown) => Promise<Page>, send: (chemin: string, corps: unknown) => Promise<{ unknown?: unknown[] } | null | undefined>, onAccounts?: (counts: Record<string, unknown>) => void, now?: () => Date }} MountOptions
 * @typedef {{ r: HTMLElement, id: number, x: number, y: number, dx: number, dy: number, long: boolean, minute?: ReturnType<typeof setTimeout> }} Finger
 * @typedef {object} View
 * @property {Element} root
 * @property {MountOptions['read']} read
 * @property {MountOptions['send']} send
 * @property {MountOptions['onAccounts']} onAccounts
 * @property {() => Date} clock
 * @property {ReturnType<typeof import('./all-documents-basics-pure.js').viewState>} e
 * @property {DocItem[]} items
 * @property {Record<string, unknown> | null} accounts
 * @property {boolean} loadValue
 * @property {boolean} error
 * @property {number} generation
 * @property {Set<unknown>} checkedList
 * @property {Set<unknown>} leaving
 * @property {Set<string>} expandedSeries
 * @property {number | null} cursor
 * @property {number | null} anchor
 * @property {Confirmation | null} confirmation
 * @property {Banner | null} banner
 * @property {ReturnType<typeof setTimeout> | null} bannerMinute
 * @property {Map<unknown, { sig: string, node: HTMLElement }>} lines
 * @property {any[]} listUnread
 * @property {string | null} lastUnreadText
 * @property {HTMLElement | null} unreadLine
 * @property {HTMLElement} column
 * @property {HTMLElement} head
 * @property {HTMLElement} chips
 * @property {ReturnType<typeof import('../core/filter-bar.js').createFilterBar>} bar
 * @property {HTMLElement} sortEl
 * @property {HTMLElement} batch
 * @property {HTMLElement} body
 * @property {HTMLElement} toast
 * @property {Finger | null} finger
 */

const MEMORY_KEY = 'odea.documents.vue';

/**
 * @template {keyof HTMLElementTagNameMap} K
 * @param {K} tag
 * @param {Record<string, unknown> | null | undefined} attrs
 * @param {...(Node | string | number | null | false | undefined)} children
 * @returns {HTMLElementTagNameMap[K]}
 */
export function el(tag, attrs, ...children) {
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

/**
 * @param {Element} node
 * @param {...(Node | string | null | false | undefined)} children
 */
export function fill(node, ...children) {
  node.replaceChildren(...children.filter(/** @param {Node | string | null | false | undefined} c @returns {c is Node | string} */ (c) => c != null && c !== false));
}

// Persist chip and explicit grouping only; never persist filters that would hide pending docs.
export function readMemory() {
  try { return rememberedView(localStorage.getItem(MEMORY_KEY)); } catch (e) { return {}; }
}
/** @param {unknown} e */
export function writeMemory(e) {
  try { localStorage.setItem(MEMORY_KEY, JSON.stringify(memoryOf(e))); } catch (err) {}
}
