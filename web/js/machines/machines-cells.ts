
import { createRightCells, createToolCells } from './machines-cells-switches.ts';
import { createPendingBoxCells } from './machines-cells-pending.ts';
import type { CellsContext } from './machines-cells-parts.ts';

export { message, machineState } from './machines-cells-parts.ts';

export function createMachineCells(ctx: CellsContext) {
  const { toolCell, toolSwitch } = createToolCells(ctx);
  const { launchCell, trustCell, projectToggle } = createRightCells(ctx);
  const { pendingBox } = createPendingBoxCells(ctx);
  return { launchCell, trustCell, toolCell, toolSwitch, projectToggle, pendingBox };
}
