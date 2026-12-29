
import { createDeliveries, createIgnition, createQueue, createReread, createWaiter } from './network-pure.ts';
import type { PendingElectronEvent } from './network-electrons-pure.ts';

export const tracking = {
  deliveries: null as ReturnType<typeof createDeliveries> | null,
  file: createQueue(),
  allumage: createIgnition(), // Causal ignition state syncing electrons to columns.
  relecture: createReread(),
  waiter: createWaiter() as { items: Array<{ e: PendingElectronEvent; expire: number }> },
};
