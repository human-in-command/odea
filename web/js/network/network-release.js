
// Defer material.dispose() past slowest scrub frame so WebGL keeps compiled shaders.
const HELD_MS = 2000;

/** @param {{dispose: () => void}} material */
export function releaseLater(material) {
  setTimeout(() => material.dispose(), HELD_MS);
}
