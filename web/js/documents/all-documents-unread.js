import { unreadSentence } from '../core/unread-pure.js';
import { el } from './all-documents-view.js';

/**
 * @param {any} v
 */
export function resetUnread(v) {
  v.listUnread = [];
  v.lastUnreadText = null;
  v.unreadLine = null;
}


/**
 * @param {any} v
 */
export function unreadLineFor(v) {
  const text = unreadSentence(v.listUnread);
  if (text !== v.lastUnreadText) {
    v.lastUnreadText = text;
    v.unreadLine = text ? el('div', { class: 'error-line documents-unread', role: 'status', text }) : null;
  }
  return v.unreadLine;
}
