package engine

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reGroup = regexp.MustCompile(`\((\d+)\s*x\s*(\d+)\s*GB\)`)
	reGB    = regexp.MustCompile(`(\d+)\s*GB`)
	reDDR   = regexp.MustCompile(`(?i)DDR([345])[- ]?(\d{4,5})`)
)

// ImportText reads either a pasted parts list (PCPartPicker text export, one part per line)
// or a free list of part names, and builds a Hardware profile from the GPUs and RAM it recognises.
func (c Catalog) ImportText(text string) (Hardware, []string) {
	hw := Hardware{Name: "Imported build"}
	var notes []string
	type cand struct {
		key string
		gpu GPU
	}
	var cands []cand
	for _, g := range c.GPUs {
		for _, a := range append([]string{g.Name}, g.Aliases...) {
			cands = append(cands, cand{strings.ToLower(a), g})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return len(cands[i].key) > len(cands[j].key) })
	for _, line := range strings.Split(text, "\n") {
		l := strings.ToLower(strings.TrimSpace(line))
		if l == "" {
			continue
		}
		isMem := strings.Contains(l, "ddr") || strings.HasPrefix(l, "memory") || strings.HasPrefix(l, "ram")
		if isMem {
			gb := 0.0
			if m := reGroup.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[1])
				s, _ := strconv.Atoi(m[2])
				gb = float64(n * s)
			} else if m := reGB.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[1])
				gb = float64(n)
			}
			if gb > 0 {
				hw.RAMGB = gb
				hw.RAMBWGBs = 50
				if m := reDDR.FindStringSubmatch(line); m != nil {
					sp, _ := strconv.Atoi(m[2])
					hw.RAMBWGBs = float64(sp) * 8 * 2 / 1000 // two channels
				}
				notes = append(notes, "RAM: "+strconv.Itoa(int(gb))+" GB, assuming dual channel.")
			}
			continue
		}
		for _, cd := range cands {
			if strings.Contains(l, cd.key) {
				hw.GPUs = append(hw.GPUs, GPUInst{GPUID: cd.gpu.ID, Label: cd.gpu.Name})
				break
			}
		}
		if strings.HasPrefix(l, "cpu") {
			hw.CPU = strings.TrimSpace(line[strings.Index(line, ":")+1:])
		}
	}
	if len(hw.GPUs) == 0 {
		notes = append(notes, "No known GPU found in the text. Add one by hand.")
	}
	return hw, notes
}
