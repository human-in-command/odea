
import { drafts } from './decks-review-pure.ts';

// Accessing globalThis.localStorage throws in restricted/private contexts.
export function localStorage() { try { return globalThis.localStorage || null; } catch (e) { return null; } }

// Page-scoped singleton so drafts survive unmount/reopen even without storage.
let pageDraftsValue: ReturnType<typeof drafts> | null = null;
export function pageDrafts() { return pageDraftsValue || (pageDraftsValue = drafts(localStorage())); }
