// Live agents carry operator names such as "momo-sol-small-g2-91ac". On the
// site they get binomials like the simulator's: the genus is the animal the
// agent is drawn as, the epithet is picked from its id. (Epithets are the
// list in internal/sim/names.go.)
import { kindOf } from "./genes";

const EPITHETS =
  "velox fluens rapax pastor audax cauta lucens vigil tenax agilis prudens ferox serena callida fortis lenta acuta sagax mobilis patiens avida nimbosa aurata ignea glacialis nocturna vernalis profunda minor major longa brevis obscura clara fidelis vaga rustica regalis solitaria socialis cornuta spinosa ornata nuda parva magna rapida tarda fulva viridis".split(" ");

export function binomials(agents: { id: string; task: string; chain: string }[]): Map<string, string> {
  const used = new Set<string>();
  const out = new Map<string, string>();
  for (const a of agents) {
    const kind = kindOf(a.task, a.chain);
    const genus = kind[0].toUpperCase() + kind.slice(1);
    let h = 0;
    for (const c of a.id) h = (Math.imul(h, 31) + c.charCodeAt(0)) >>> 0;
    let name = "";
    for (let i = 0; i < EPITHETS.length && !name; i++) {
      const n = `${genus} ${EPITHETS[(h + i) % EPITHETS.length]}`;
      if (!used.has(n)) name = n;
    }
    for (let i = 2; !name; i++) {
      const n = `${genus} ${EPITHETS[h % EPITHETS.length]} ${i}`;
      if (!used.has(n)) name = n;
    }
    used.add(name);
    out.set(a.id, name);
  }
  return out;
}
