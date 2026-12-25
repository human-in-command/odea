// @ts-check

import { drafts } from './decks-review-pure.js';

// Accessing globalThis.localStorage throws in restricted/private contexts.
export function localStorage() { try { return globalThis.localStorage || null; } catch (e) { return null; } }

// Page-scoped singleton so drafts survive unmount/reopen even without storage.
/** @type {ReturnType<typeof drafts> | null} */
let pageDraftsValue = null;
export function pageDrafts() { return pageDraftsValue || (pageDraftsValue = drafts(localStorage())); }
