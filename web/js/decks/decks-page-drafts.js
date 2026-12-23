// @ts-check
/*
 * Odea v2 — decks-page-drafts.js: the one memory of the remark drafts of a page, shared by the
 * deck screen and the deck cards of "For You".
 */

import { drafts } from './decks-review-pure.js';

/** The browser storage, or null if refused (merely accessing it can raise). */
export function localStorage() { try { return globalThis.localStorage || null; } catch (e) { return null; } }

// Remark drafts live for the life of the page, not of the screen mount: closing then
// reopening the document finds them again, even when the browser refuses storage.
/** @type {ReturnType<typeof drafts> | null} */
let pageDraftsValue = null;
export function pageDrafts() { return pageDraftsValue || (pageDraftsValue = drafts(localStorage())); }
