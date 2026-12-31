import { G5 } from './network-g5-measures-pure.ts';

// Foot radius includes 20% clearance so city tracks route around towers without touching.
export const footOf = (width: number) => G5.columnRadius * width * 1.2;
