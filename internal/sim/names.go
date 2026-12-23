package sim

import (
	"fmt"
	"hash/fnv"
)

// Agents get binomial names, the way fossils do. The genus
// is a Burgess Shale animal and stands for a way of trading on a chain, so
// it matches the animal the site draws; the species epithet is the agent's
// own.
var genera = []string{
	"Anomalocaris", "Opabinia", "Hallucigenia", "Wiwaxia", "Marrella",
	"Pikaia", "Waptia", "Aysheaia",
}

// genusOf picks the genus for a task and chain. Tasks are in the order the
// seeds use; within a task Solana comes first.
func genusOf(task, chain string) string {
	i := 0
	switch task {
	case "liquidity_provision":
		i = 2
	case "liquidation_hunting":
		i = 4
	case "momentum":
		i = 6
	}
	if chain == "base" {
		i++
	}
	return genera[i]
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

// binomial names an agent within its genus. The epithet is a
// deterministic function of the run seed and agent id, so names do not
// draw from the evolution RNG. used guards against repeats.
func binomial(genus string, runSeed uint64, id string, used map[string]bool) string {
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
