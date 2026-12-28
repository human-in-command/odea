
const SCALE_MIN = { tableau: 0.55, figure: 0.45 };
export function adjustScale(el: HTMLElement) {
  const table = el.classList.contains('table-wrap');
  const target: HTMLElement | SVGElement | null = table ? el.querySelector('table')
    : el.classList.contains('mermaid-block') ? el.querySelector('svg')
      : el.classList.contains('math-block') ? (el.firstElementChild as HTMLElement | null) : null;
  if (!target) return;
  const min = table ? SCALE_MIN.tableau : SCALE_MIN.figure;
  target.style.zoom = '';
  let z = 1;
  for (let i = 0; i < 6 && el.scrollWidth > el.clientWidth + 1 && z > min; i++) {
    z = Math.max(min, z * (el.clientWidth / el.scrollWidth) - 0.005);
    target.style.zoom = String(z);
  }
}
