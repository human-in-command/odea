import { graph } from './network-graph.ts';

interface HumanNode {
  id: string;
  x: number; y: number; z: number;
  invite?: boolean; teammate?: boolean;
}
interface HumanGraph {
  hviz: Map<string, { n: HumanNode }>;
  nodes: Map<string, HumanNode>;
}

export const theHuman = () =>
  [...(graph as unknown as HumanGraph).hviz.values()].map((v) => v.n).find((n) => !n.invite && !n.teammate)
  || [...((graph as unknown as HumanGraph).nodes?.values() || [])].find((n) => n.id?.startsWith('h:') && !n.invite && !n.teammate);
