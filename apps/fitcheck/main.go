// fitcheck estimates whether LLMs fit on a set of GPUs and how fast they will run.
package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"fitcheck/internal/engine"
	"fitcheck/internal/hf"
)

//go:embed data/*.json
var dataFS embed.FS

//go:embed web
var webFS embed.FS

type appData struct {
	Models     []engine.Model    `json:"models"`
	Quants     []engine.Quant    `json:"quants"`
	GPUs       []engine.GPU      `json:"gpus"`
	Profiles   []engine.Hardware `json:"profiles"`
	Benchmarks []json.RawMessage `json:"benchmarks"`
	Tuning     engine.Tuning     `json:"tuning"`
}

func load(name string, v any) {
	b, err := dataFS.ReadFile("data/" + name)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Fatalf("%s: %v", name, err)
	}
}

func buildCatalog(d appData, extra []engine.Model) engine.Catalog {
	c := engine.Catalog{Models: map[string]engine.Model{}, Quants: map[string]engine.Quant{}, GPUs: map[string]engine.GPU{}}
	for _, m := range d.Models {
		c.Models[m.ID] = m
	}
	for _, m := range extra {
		c.Models[m.ID] = m
	}
	for _, q := range d.Quants {
		c.Quants[q.Name] = q
	}
	for _, g := range d.GPUs {
		c.GPUs[g.ID] = g
	}
	return c
}

func writeJSON(w http.ResponseWriter, v any, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, map[string]string{"error": err.Error()}, code)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, 400, err)
		return false
	}
	return true
}

func main() {
	var d appData
	load("models.json", &d.Models)
	load("quants.json", &d.Quants)
	load("gpus.json", &d.GPUs)
	load("profiles.json", &d.Profiles)
	load("benchmarks.json", &d.Benchmarks)
	d.Tuning = engine.DefaultTuning()
	cat := buildCatalog(d, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/data", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, d, 200) })

	// Estimate one or more models loaded together on one machine.
	mux.HandleFunc("POST /api/estimate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Hardware engine.Hardware `json:"hardware"`
			Items    []engine.Config `json:"items"`
			Tuning   *engine.Tuning  `json:"tuning"`
		}
		if !decode(w, r, &req) {
			return
		}
		t := d.Tuning
		if req.Tuning != nil {
			t = *req.Tuning
		}
		led := &engine.Ledger{GPU: make([]float64, len(req.Hardware.GPUs))}
		var results []engine.Result
		for _, it := range req.Items {
			res, err := cat.Estimate(req.Hardware, it, t, led)
			if err != nil {
				fail(w, 400, err)
				return
			}
			for _, dv := range res.Devices {
				if dv.Index >= 0 && dv.Index < len(led.GPU) {
					led.GPU[dv.Index] += dv.UsedGB - dv.PrevGB
				} else if dv.Index == -1 {
					led.RAM += dv.UsedGB - dv.PrevGB
				}
			}
			results = append(results, res)
		}
		writeJSON(w, map[string]any{"results": results}, 200)
	})

	// Grid of model x quant for a hardware profile.
	mux.HandleFunc("POST /api/matrix", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Hardware engine.Hardware `json:"hardware"`
			CtxTotal int             `json:"ctx_total"`
			Slots    int             `json:"slots"`
			KVType   string          `json:"kv_type"`
			Vision   bool            `json:"vision"`
			GPUMask  []bool          `json:"gpu_mask"`
			Models   []engine.Model  `json:"custom_models"`
			Tuning   *engine.Tuning  `json:"tuning"`
		}
		if !decode(w, r, &req) {
			return
		}
		t := d.Tuning
		if req.Tuning != nil {
			t = *req.Tuning
		}
		c := buildCatalog(d, req.Models)
		type cell struct {
			Quant   string  `json:"quant"`
			Verdict string  `json:"verdict"`
			TotalGB float64 `json:"total_gb"`
			TG      float64 `json:"tg"`
			PP      float64 `json:"pp"`
		}
		type row struct {
			engine.Model
			Cells []cell `json:"cells"`
		}
		var rows []row
		all := append(append([]engine.Model{}, d.Models...), req.Models...)
		for _, m := range all {
			rw := row{Model: m}
			for _, q := range d.Quants {
				ctx := req.CtxTotal
				if m.MaxCtx > 0 && ctx > m.MaxCtx {
					ctx = m.MaxCtx
				}
				res, err := c.Quick(req.Hardware, engine.Config{ModelID: m.ID, Quant: q.Name, CtxTotal: ctx, Slots: req.Slots, KVType: req.KVType, Vision: req.Vision, GPUMask: req.GPUMask}, t)
				if err != nil {
					continue
				}
				rw.Cells = append(rw.Cells, cell{q.Name, res.Verdict, res.TotalGB, res.TGTokS, res.PPTokS})
			}
			rows = append(rows, rw)
		}
		writeJSON(w, map[string]any{"rows": rows}, 200)
	})

	mux.HandleFunc("POST /api/import", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text string `json:"text"`
		}
		if !decode(w, r, &req) {
			return
		}
		// Output of scripts/detect.sh is JSON; anything else is treated as a parts list.
		var det struct {
			GPUs []struct {
				Name   string  `json:"name"`
				VRAMMB float64 `json:"vram_mib"`
			} `json:"gpus"`
			RAMGB float64 `json:"ram_gb"`
			CPU   string  `json:"cpu"`
		}
		if json.Unmarshal([]byte(req.Text), &det) == nil && (len(det.GPUs) > 0 || det.RAMGB > 0) {
			hw := engine.Hardware{Name: "Detected", RAMGB: det.RAMGB, RAMBWGBs: 50, CPU: det.CPU}
			var notes []string
			for _, g := range det.GPUs {
				found, _ := cat.ImportText(g.Name)
				if len(found.GPUs) > 0 {
					inst := found.GPUs[0]
					inst.Label = g.Name
					hw.GPUs = append(hw.GPUs, inst)
				} else {
					hw.GPUs = append(hw.GPUs, engine.GPUInst{Name: g.Name, Label: g.Name, VRAMGB: g.VRAMMB / 1024, BWGBs: 300, TFLOPS: 30})
					notes = append(notes, g.Name+": not in the catalog, bandwidth and TFLOPS set to guesses. Edit them.")
				}
			}
			writeJSON(w, map[string]any{"hardware": hw, "notes": notes}, 200)
			return
		}
		hw, notes := cat.ImportText(req.Text)
		writeJSON(w, map[string]any{"hardware": hw, "notes": notes}, 200)
	})

	mux.HandleFunc("GET /api/hf", func(w http.ResponseWriter, r *http.Request) {
		m, err := hf.Fetch(strings.TrimSpace(r.URL.Query().Get("repo")))
		if err != nil {
			fail(w, 502, err)
			return
		}
		writeJSON(w, m, 200)
	})

	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	addr := os.Getenv("FITCHECK_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	fmt.Println("fitcheck listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
