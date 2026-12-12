package engine

import (
	"fmt"
	"math"
	"strings"
)

// Catalog is the lookup data the engine needs.
type Catalog struct {
	Models map[string]Model
	Quants map[string]Quant
	GPUs   map[string]GPU
}

// Ledger tracks memory already claimed by earlier models when several are loaded together.
type Ledger struct {
	GPU []float64
	RAM float64
}

type gpuDev struct {
	idx    int
	name   string
	cap    float64
	bw     float64
	tflops float64
}

// CurvePoint is memory use at one context size.
type CurvePoint struct {
	Ctx     int     `json:"ctx"`
	TotalGB float64 `json:"total_gb"`
	Fits    bool    `json:"fits"`
}

func kvBytes(t string) float64 {
	switch strings.ToLower(t) {
	case "q8_0", "q8":
		return 1.0625
	case "q4_0", "q4":
		return 0.5625
	}
	return 2
}

func (m Model) fullLayers() int {
	if m.FullAttnLayers > 0 {
		return m.FullAttnLayers
	}
	n := m.Layers - m.SlidingLayers
	if n < 0 {
		n = 0
	}
	return n
}

// kvPerTokenBytes is the KV cost of one token on the full-attention layers.
func (m Model) kvPerTokenBytes(kvType string) float64 {
	return 2 * float64(m.fullLayers()) * float64(m.KVHeads) * float64(m.HeadDim) * kvBytes(kvType)
}

func (m Model) kvTotalGB(kvType string, ctx, slots int) float64 {
	full := m.kvPerTokenBytes(kvType) * float64(ctx)
	var slide float64
	if m.SlidingLayers > 0 && m.SlidingWindow > 0 {
		win := m.SlidingWindow*slots + 512
		if win > ctx {
			win = ctx
		}
		slide = 2 * float64(m.SlidingLayers) * float64(m.KVHeads) * float64(m.HeadDim) * kvBytes(kvType) * float64(win)
	}
	return (full + slide) / 1e9
}

func (c Catalog) gpuDevs(hw Hardware, cfg Config, led *Ledger) []gpuDev {
	var out []gpuDev
	for i, gi := range hw.GPUs {
		if cfg.GPUMask != nil && i < len(cfg.GPUMask) && !cfg.GPUMask[i] {
			continue
		}
		g, ok := c.GPUs[gi.GPUID]
		if !ok {
			g = GPU{Name: gi.Name}
		}
		if gi.Name != "" {
			g.Name = gi.Name
		}
		if gi.VRAMGB > 0 {
			g.VRAMGB = gi.VRAMGB
		}
		if gi.BWGBs > 0 {
			g.BWGBs = gi.BWGBs
		}
		if gi.TFLOPS > 0 {
			g.TFLOPS = gi.TFLOPS
		}
		used := 0.0
		if led != nil && i < len(led.GPU) {
			used = led.GPU[i]
		}
		name := g.Name
		if gi.Label != "" {
			name = gi.Label
		}
		out = append(out, gpuDev{idx: i, name: name, cap: g.VRAMGB - gi.ReservedGB - used, bw: g.BWGBs, tflops: g.TFLOPS})
	}
	return out
}

// Estimate places one model on the hardware. led may be nil.
func (c Catalog) Estimate(hw Hardware, cfg Config, t Tuning, led *Ledger) (Result, error) {
	var m Model
	if cfg.Model != nil {
		m = *cfg.Model
	} else {
		var ok bool
		m, ok = c.Models[cfg.ModelID]
		if !ok {
			return Result{}, fmt.Errorf("unknown model %q", cfg.ModelID)
		}
	}
	q, ok := c.Quants[cfg.Quant]
	if !ok {
		return Result{}, fmt.Errorf("unknown quant %q", cfg.Quant)
	}
	if cfg.Slots < 1 {
		cfg.Slots = 1
	}
	if cfg.CtxTotal < 256 {
		cfg.CtxTotal = 4096
	}
	if m.Layers < 1 {
		return Result{}, fmt.Errorf("model has no layer count")
	}
	res := c.place(hw, cfg, m, q, t, led)
	res.Curve = nil
	res.MaxCtx = c.maxCtx(hw, cfg, m, q, t, led)
	for ctx := 2048; ctx <= maxInt(m.MaxCtx, 2048); ctx *= 2 {
		cc := cfg
		cc.CtxTotal = ctx
		r := c.place(hw, cc, m, q, t, led)
		res.Curve = append(res.Curve, CurvePoint{Ctx: ctx, TotalGB: r.TotalGB, Fits: r.Verdict == "fits"})
	}
	return res, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (c Catalog) maxCtx(hw Hardware, cfg Config, m Model, q Quant, t Tuning, led *Ledger) int {
	lo, hi := 0, maxInt(m.MaxCtx, 4096)
	test := func(ctx int) bool {
		cc := cfg
		cc.CtxTotal = ctx
		return c.place(hw, cc, m, q, t, led).Verdict == "fits"
	}
	if !test(512) {
		return 0
	}
	if test(hi) {
		return hi
	}
	lo = 512
	for hi-lo > 256 {
		mid := (lo + hi) / 2
		if test(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

func (c Catalog) place(hw Hardware, cfg Config, m Model, q Quant, t Tuning, led *Ledger) Result {
	res := Result{ModelID: m.ID, ModelName: m.Name, Quant: q.Name}
	L := m.Layers
	embedGB := m.EmbedParamsB * q.BPW / 8
	totalW := m.ParamsB * q.BPW / 8
	gpuW := totalW - embedGB // weights that follow the layers
	if gpuW < 0 {
		gpuW = totalW
		embedGB = 0
	}
	kvGB := m.kvTotalGB(cfg.KVType, cfg.CtxTotal, cfg.Slots)
	stateGB := m.LinearStateMB * float64(cfg.Slots) / 1024
	visionGB := 0.0
	if cfg.Vision {
		visionGB = m.VisionGB
	}
	res.WeightsGB, res.KVGB = totalW, kvGB
	res.KVPerTokKB = m.kvPerTokenBytes(cfg.KVType) / 1000
	costLayer := (gpuW + kvGB + stateGB) / float64(L)
	wLayer := gpuW / float64(L)
	kvLayer := (kvGB + stateGB) / float64(L)
	compute := t.ComputeGB + 0.012*m.ParamsB
	fixed := t.CUDACtxGB + compute + t.FudgeGB

	devs := c.gpuDevs(hw, cfg, led)
	ramCap := hw.RAMGB - hw.RAMReserve
	if led != nil {
		ramCap -= led.RAM
	}

	// Decide how many layers each GPU wants.
	want := make([]int, len(devs))
	if len(devs) > 0 {
		shares := make([]float64, len(devs))
		sum := 0.0
		for i, d := range devs {
			s := math.Max(d.cap, 0)
			if cfg.Split != nil && d.idx < len(cfg.Split) {
				s = cfg.Split[d.idx]
			}
			shares[i] = s
			sum += s
		}
		if sum <= 0 {
			for i := range shares {
				shares[i], sum = 1, float64(len(shares))
			}
		}
		assigned := 0
		for i := range devs {
			want[i] = int(math.Round(float64(L) * shares[i] / sum))
			assigned += want[i]
		}
		want[0] += L - assigned
		if want[0] < 0 {
			want[0] = 0
		}
	}
	capL := make([]int, len(devs))
	for i, d := range devs {
		avail := d.cap - fixed - func() float64 {
			if i == 0 {
				return visionGB
			}
			return 0
		}()
		if avail <= 0 {
			capL[i] = 0
			continue
		}
		capL[i] = int(math.Floor(avail / costLayer))
		if capL[i] > L {
			capL[i] = L
		}
	}
	layers := make([]int, len(devs))
	overflow := 0
	for i := range devs {
		layers[i] = minInt(want[i], capL[i])
		overflow += want[i] - layers[i]
	}
	for i := range devs {
		for overflow > 0 && layers[i] < capL[i] {
			layers[i]++
			overflow--
		}
	}
	cpuLayers := overflow
	if cfg.ForceCPU > 0 {
		// Emulate -ngl: move layers from the GPUs to the CPU, last device first.
		move := minInt(cfg.ForceCPU, L-cpuLayers)
		for i := len(layers) - 1; i >= 0 && move > 0; i-- {
			d := minInt(layers[i], move)
			layers[i] -= d
			move -= d
			cpuLayers += d
		}
	}
	for i := range layers {
		res.GPULayers += layers[i]
	}
	res.CPULayers = cpuLayers

	// Memory per device.
	totalGPUUsed := 0.0
	for i, d := range devs {
		du := DeviceUse{Name: d.name, Index: d.idx, CapGB: d.cap + func() float64 {
			if led != nil && d.idx < len(led.GPU) {
				return led.GPU[d.idx]
			}
			return 0
		}(), Layers: layers[i]}
		if layers[i] > 0 {
			du.WeightsGB = wLayer * float64(layers[i])
			du.KVGB = kvLayer * float64(layers[i])
			du.ComputeGB = compute
			du.OtherGB = t.CUDACtxGB + t.FudgeGB
			if i == 0 {
				du.OtherGB += visionGB
			}
			// Linear state is folded into KVGB above; show it there.
		}
		prev := 0.0
		if led != nil && d.idx < len(led.GPU) {
			prev = led.GPU[d.idx]
		}
		du.UsedGB = du.WeightsGB + du.KVGB + du.ComputeGB + du.OtherGB + prev
		du.PrevGB = prev
		totalGPUUsed += du.UsedGB - prev
		res.Devices = append(res.Devices, du)
	}
	ram := DeviceUse{Name: "System RAM", Index: -1, CapGB: hw.RAMGB - hw.RAMReserve, Layers: cpuLayers}
	ram.WeightsGB = wLayer*float64(cpuLayers) + embedGB
	ram.KVGB = kvLayer * float64(cpuLayers)
	if led != nil {
		ram.PrevGB = led.RAM
	}
	ram.UsedGB = ram.WeightsGB + ram.KVGB + ram.PrevGB
	res.Devices = append(res.Devices, ram)
	res.TotalGB = totalGPUUsed + ram.UsedGB - ram.PrevGB

	switch {
	case ram.UsedGB > ram.CapGB:
		res.Verdict = "no"
		res.Reason = fmt.Sprintf("Needs %.1f GB of system RAM for the offloaded part but only %.1f GB is free.", ram.UsedGB-ram.PrevGB, ram.CapGB-ram.PrevGB)
	case len(devs) == 0:
		res.Verdict, res.Reason = "offload", "No GPU selected: runs entirely on the CPU."
	case cpuLayers == 0:
		res.Verdict, res.Reason = "fits", "Everything is in VRAM."
	default:
		res.Verdict = "offload"
		res.Reason = fmt.Sprintf("%d of %d layers do not fit in VRAM and run from system RAM.", cpuLayers, L)
	}
	if embedGB > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("The %.1f GB input embedding table stays in system RAM (llama.cpp default).", embedGB))
	}
	if m.LinearStateMB > 0 {
		res.Notes = append(res.Notes, "Hybrid attention: only the full-attention layers grow with context, so long context is cheap.")
	}
	if !m.Verified {
		res.Notes = append(res.Notes, "Architecture numbers for this model have not been checked against its published config.")
	}
	if cfg.Slots > 1 {
		res.Notes = append(res.Notes, fmt.Sprintf("Context is shared: each of the %d slots gets about %d tokens.", cfg.Slots, cfg.CtxTotal/cfg.Slots))
	}

	c.speed(&res, devs, layers, cpuLayers, m, gpuW, cfg, hw, t)
	return res
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (c Catalog) speed(res *Result, devs []gpuDev, layers []int, cpuLayers int, m Model, gpuW float64, cfg Config, hw Hardware, t Tuning) {
	L := float64(m.Layers)
	active := m.ParamsB
	if m.ActiveParamsB > 0 {
		active = m.ActiveParamsB
	}
	activeFrac := active / m.ParamsB
	fill := cfg.FillCtx
	if fill <= 0 {
		fill = minInt(cfg.CtxTotal, 4096)
	}
	kvRead := m.kvTotalGB(cfg.KVType, fill, 1) // GB read per token over all layers
	bytesPerLayer := (gpuW*activeFrac + kvRead) / L
	ramBW := hw.RAMBWGBs
	if ramBW <= 0 {
		ramBW = 50
	}
	var tgSec, ppSec float64
	used := 0
	for i, d := range devs {
		if layers[i] == 0 {
			continue
		}
		used++
		tgSec += float64(layers[i]) * bytesPerLayer / (d.bw * t.GPUBWEff)
		tf := d.tflops
		if tf <= 0 {
			tf = 20
		}
		ppSec += float64(layers[i]) / L * 2 * active * 1e9 / (tf * 1e12 * t.PPMFU)
	}
	if cpuLayers > 0 {
		tgSec += float64(cpuLayers) * bytesPerLayer / (ramBW * t.CPUBWEff)
		ppSec += float64(cpuLayers) / L * 2 * active * 1e9 / (t.CPUTFLOPS * 1e12)
		used++
	}
	if used > 1 {
		tgSec += float64(used-1) * t.HopMs / 1000
	}
	if tgSec > 0 && res.Verdict != "no" {
		res.TGTokS = 1 / tgSec
	}
	if ppSec > 0 && res.Verdict != "no" {
		res.PPTokS = 1 / ppSec
	}
}

// Quick is Estimate without the context curve and max-context search, for large grids.
func (c Catalog) Quick(hw Hardware, cfg Config, t Tuning) (Result, error) {
	var m Model
	if cfg.Model != nil {
		m = *cfg.Model
	} else {
		var ok bool
		m, ok = c.Models[cfg.ModelID]
		if !ok {
			return Result{}, fmt.Errorf("unknown model %q", cfg.ModelID)
		}
	}
	q, ok := c.Quants[cfg.Quant]
	if !ok {
		return Result{}, fmt.Errorf("unknown quant %q", cfg.Quant)
	}
	if cfg.Slots < 1 {
		cfg.Slots = 1
	}
	if cfg.CtxTotal < 256 {
		cfg.CtxTotal = 4096
	}
	return c.place(hw, cfg, m, q, t, nil), nil
}
