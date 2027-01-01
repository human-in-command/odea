
import { createRightCells, createToolCells } from './machines-cells-switches.ts';
import type { CellsContext } from './machines-cells-parts.ts';

export { message, machineState } from './machines-cells-parts.ts';

export function createMachineCells(ctx: CellsContext) {
  const { toolCell, toolSwitch } = createToolCells(ctx);
  const { launchCell, projectToggle } = createRightCells(ctx);
  return { launchCell, toolCell, toolSwitch, projectToggle };
}
