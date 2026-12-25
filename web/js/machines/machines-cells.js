
import { createRightCells, createToolCells } from './machines-cells-switches.js';
import { createPendingBoxCells } from './machines-cells-pending.js';
import { createDrawerCells } from './machines-cells-drawer.js';
/** @typedef {import('./machines-cells-parts.js').CellsContext} CellsContext */

export { message, machineState } from './machines-cells-parts.js';

/**
 * @param {CellsContext} ctx
 */
export function createMachineCells(ctx) {
  const { toolCell, toolSwitch } = createToolCells(ctx);
  const { launchCell, trustCell, projectToggle } = createRightCells(ctx);
  const { pendingBox } = createPendingBoxCells(ctx);
  const { machineDetailDrawer, machineMenu } = createDrawerCells(ctx);
  return { launchCell, trustCell, toolCell, toolSwitch, projectToggle, pendingBox, machineDetailDrawer, machineMenu };
}
