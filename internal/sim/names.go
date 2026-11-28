package sim

import (
	"fmt"
	"hash/fnv"
)

// Agents get binomial names, the way fossils do. Each seed founds a
// genus named after a Burgess Shale or Chengjiang animal, every
// descendant keeps its first parent's genus, and the species epithet is
// the agent's own. So a lineage reads as one genus on the tree.
var genera = []string{
	"Anomalocaris", "Opabinia", "Hallucigenia", "Wiwaxia", "Marrella",
	"Pikaia", "Waptia", "Aysheaia", "Sidneyia", "Leanchoilia",
	"Canadaspis", "Olenoides", "Haikouichthys", "Naraoia", "Odaraia",
	"Burgessia", "Yohoia", "Ottoia",
}

var epithets = []string{
	"velox", "fluens", "rapax", "pastor", "audax", "cauta", "lucens",
	"vigil", "tenax", "agilis", "prudens", "ferox", "serena", "callida",
	"fortis", "lenta", "acuta", "sagax", "mobilis", "patiens", "avida",
	"nimbosa", "aurata", "ignea", "glacialis", "nocturna", "vernalis",
	"profunda", "minor", "major", "longa", "brevis", "obscura", "clara",
	"fidelis", "vaga", "rustica", "regalis", "solitaria", "socialis",
	"cornuta", "spinosa", "ornata", "nuda", "parva", "magna", "rapida",
	"tarda", "fulva", "viridis",
}

// binomial names an agent. genusIdx picks the genus; the epithet is a
// deterministic function of the run seed and agent id, so names do not
// draw from the evolution RNG. used guards against repeats.
func binomial(genusIdx int, runSeed uint64, id string, used map[string]bool) string {
	genus := genera[genusIdx%len(genera)]
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%s", runSeed, id)
	start := int(h.Sum64() % uint64(len(epithets)))
	for i := 0; i < len(epithets); i++ {
		name := genus + " " + epithets[(start+i)%len(epithets)]
		if !used[name] {
			used[name] = true
			return name
		}
	}
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s %s %d", genus, epithets[start], n)
		if !used[name] {
			used[name] = true
			return name
		}
	}
}
