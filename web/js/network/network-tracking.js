/*
 * Odea v2 — the user's interface, network-tracking.js:
 * the state of the electrons of the Network view: delivery log, queue, causal ignition (which
 * column lights up), reread debounce, waiting list. One object; owner of
 * each field = the electrons module (writes) and the session-works helpers (read the ignition).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { createDeliveries, createIgnition, createQueue, createReread, createWaiter } from './network-pure.js';

export const tracking = {
  deliveries: /** @type {ReturnType<typeof createDeliveries>|null} */ (null), // createDeliveries: null before the first read
  file: createQueue(),
  allumage: createIgnition(), // causal synchronization electron -> column
  relecture: createReread(),
  waiter: /** @type {{ items: Array<{ e: import('./network-electrons-pure.js').PendingElectronEvent, expire: number }> }} */ (createWaiter()),
};
