/*
 * Odea v2 — machines-cells.js:
 * Interactive controls and inline machine detail of the Machines screen (composer).
 *
 * Native ES module, no build tool; imported by machines.js.
 */

import { createRightCells, createToolCells } from './machines-cells-switches.js';
import { createPendingBoxCells } from './machines-cells-pending.js';
import { createDrawerCells } from './machines-cells-drawer.js';
/** @typedef {import('./machines-cells-parts.js').CellsContext} CellsContext */

export { message, machineState } from './machines-cells-parts.js';

/**
 * Creates the interactive cell, menu, and inline detail renderers bound to the Machines controller.
 * @param {CellsContext} ctx
 */
export function createMachineCells(ctx) {
  const { toolCell, toolSwitch } = createToolCells(ctx);
  const { launchCell, trustCell, projectToggle } = createRightCells(ctx);
  const { pendingBox } = createPendingBoxCells(ctx);
  const { machineDetailDrawer, machineMenu } = createDrawerCells(ctx);
  return { launchCell, trustCell, toolCell, toolSwitch, projectToggle, pendingBox, machineDetailDrawer, machineMenu };
}
