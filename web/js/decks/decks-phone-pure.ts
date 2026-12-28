export type ChoiceStep = 'row' | 'stack' | 'end';

export function choiceStep({ rowFits, stackHeight, screenHeight }: { rowFits: boolean, stackHeight: number, screenHeight: number }): ChoiceStep {
  if (rowFits) return 'row';
  return stackHeight * 3 <= screenHeight ? 'stack' : 'end';
}
