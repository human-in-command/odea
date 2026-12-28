import { unreadSentence } from '../core/unread-pure.js';
import { el } from './all-documents-view.ts';

export function resetUnread(v: any) {
  v.listUnread = [];
  v.lastUnreadText = null;
  v.unreadLine = null;
}


export function unreadLineFor(v: any) {
  const text = unreadSentence(v.listUnread);
  if (text !== v.lastUnreadText) {
    v.lastUnreadText = text;
    v.unreadLine = text ? el('div', { class: 'error-line documents-unread', role: 'status', text }) : null;
  }
  return v.unreadLine;
}
