// @ts-check
/**
 * @typedef {'row' | 'stack' | 'end'} ChoiceStep
 */

/**
 * @param {{ rowFits: boolean, stackHeight: number, screenHeight: number }} o
 * @returns {ChoiceStep}
 */
export function choiceStep({ rowFits, stackHeight, screenHeight }) {
  if (rowFits) return 'row';
  return stackHeight * 3 <= screenHeight ? 'stack' : 'end';
}
