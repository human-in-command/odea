export function mermaidKey(theme: string, palette: string | null | undefined): string {
  return `${theme}-${palette || 'base'}`;
}

export function mermaidStale(dataset: {metat?: string, mtheme?: string}, key: string): boolean {
  return !dataset.metat || (dataset.metat === 'rendu' && dataset.mtheme !== key);
}
