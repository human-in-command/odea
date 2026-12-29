
// Defer material.dispose() past slowest scrub frame so WebGL keeps compiled shaders.
const HELD_MS = 2000;

export function releaseLater(material: { dispose: () => void }) {
  setTimeout(() => material.dispose(), HELD_MS);
}
