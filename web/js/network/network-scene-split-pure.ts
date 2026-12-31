// @ts-check

export function createSceneSplit<S, V>(nextTask: () => Promise<unknown> | null) {
  let held: { scene: S; value: V } | null = null;
  return {
    holds(scene: S | null, value: V): boolean {
      if (!held || held.scene !== scene) return false;
      held.value = value;
      return true;
    },
    split(scene: S, value: V, resume: (scene: S, value: V) => void): boolean {
      const next = nextTask();
      if (!next) return false;
      const mine = held = { scene, value };
      next.then(() => {
        if (held !== mine) return;
        held = null;
        resume(mine.scene, mine.value);
      });
      return true;
    },
  };
}
