
import { createDeliveries, createIgnition, createQueue, createReread, createWaiter } from './network-pure.ts';

export const tracking = {
  deliveries: /** @type {ReturnType<typeof createDeliveries>|null} */ (null), 
  file: createQueue(),
  allumage: createIgnition(), // Causal ignition state syncing electrons to columns.
  relecture: createReread(),
  waiter: /** @type {{ items: Array<{ e: import('./network-electrons-pure.ts').PendingElectronEvent, expire: number }> }} */ (createWaiter()),
};
