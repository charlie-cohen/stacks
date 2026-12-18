package engine

import (
	"math"
	"testing"
)

func cat() Catalog {
	return Catalog{
		Models: map[string]Model{
			"dense": {ID: "dense", Name: "dense", ParamsB: 8, Layers: 32, KVHeads: 8, HeadDim: 128, MaxCtx: 32768, Verified: true},
			"big":   {ID: "big", Name: "big", ParamsB: 70, Layers: 80, KVHeads: 8, HeadDim: 128, MaxCtx: 32768, Verified: true},
			"moe":   {ID: "moe", Name: "moe", ParamsB: 30, ActiveParamsB: 3, Layers: 48, KVHeads: 4, HeadDim: 128, MaxCtx: 32768, Verified: true},
		},
		Quants: map[string]Quant{"Q4_K_M": {Name: "Q4_K_M", BPW: 4.85}, "F16": {Name: "F16", BPW: 16}},
		GPUs: map[string]GPU{
			"a": {ID: "a", Name: "A", VRAMGB: 16, BWGBs: 700, TFLOPS: 100},
			"b": {ID: "b", Name: "B", VRAMGB: 12, BWGBs: 500, TFLOPS: 80},
		},
	}
}

func hw(gpus ...string) Hardware {
	h := Hardware{Name: "t", RAMGB: 32, RAMBWGBs: 50}
	for _, g := range gpus {
		h.GPUs = append(h.GPUs, GPUInst{GPUID: g})
	}
	return h
}

func TestKVMath(t *testing.T) {
	m := cat().Models["dense"]
	// 2 * 32 layers * 8 heads * 128 dim * 2 bytes = 131072 bytes per token.
	if got := m.kvPerTokenBytes("f16"); got != 131072 {
		t.Fatalf("kv/token %v", got)
	}
	if got := m.kvTotalGB("f16", 8192, 1); math.Abs(got-1.0737) > 0.001 {
		t.Fatalf("kv total %v", got)
	}
	if m.kvTotalGB("q8_0", 8192, 1) >= m.kvTotalGB("f16", 8192, 1) {
		t.Fatal("q8 KV should be smaller")
	}
}

func TestSlidingWindowCapsKV(t *testing.T) {
	m := Model{Layers: 10, FullAttnLayers: 2, SlidingLayers: 8, SlidingWindow: 100, KVHeads: 1, HeadDim: 64}
	small, big := m.kvTotalGB("f16", 4000, 1), m.kvTotalGB("f16", 40000, 1)
	// Only the 2 full layers should grow with context.
	ratio := (big - small) / (m.kvPerTokenBytes("f16") * 36000 / 1e9)
	if math.Abs(ratio-1) > 0.01 {
		t.Fatalf("ratio %v", ratio)
	}
}

func TestFitsAndSpeed(t *testing.T) {
	r, err := cat().Estimate(hw("a"), Config{ModelID: "dense", Quant: "Q4_K_M", CtxTotal: 8192, KVType: "f16"}, DefaultTuning(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != "fits" || r.CPULayers != 0 {
		t.Fatalf("%+v", r)
	}
	// Weights ~4.85GB at 700GB/s*0.75 -> roughly 80-110 tok/s.
	if r.TGTokS < 60 || r.TGTokS > 130 {
		t.Fatalf("tg %v", r.TGTokS)
	}
	if r.MaxCtx < 8192 {
		t.Fatalf("max ctx %v", r.MaxCtx)
	}
}

func TestOffloadAndNo(t *testing.T) {
	c := cat()
	r, _ := c.Estimate(hw("a"), Config{ModelID: "big", Quant: "Q4_K_M", CtxTotal: 4096, KVType: "f16"}, DefaultTuning(), nil)
	if r.Verdict != "offload" || r.CPULayers == 0 {
		t.Fatalf("expected offload: %+v", r)
	}
	if r.TGTokS > 10 {
		t.Fatalf("offload should be slow, got %v", r.TGTokS)
	}
	h := hw("a")
	h.RAMGB = 4
	r, _ = c.Estimate(h, Config{ModelID: "big", Quant: "F16", CtxTotal: 4096, KVType: "f16"}, DefaultTuning(), nil)
	if r.Verdict != "no" {
		t.Fatalf("expected no: %+v", r)
	}
}

func TestTwoGPUsSplit(t *testing.T) {
	c := cat()
	r, _ := c.Estimate(hw("a", "b"), Config{ModelID: "big", Quant: "Q4_K_M", CtxTotal: 4096, KVType: "f16"}, DefaultTuning(), nil)
	if r.GPULayers+r.CPULayers != 80 {
		t.Fatalf("layers %d+%d", r.GPULayers, r.CPULayers)
	}
	one, _ := c.Estimate(hw("a"), Config{ModelID: "big", Quant: "Q4_K_M", CtxTotal: 4096, KVType: "f16"}, DefaultTuning(), nil)
	if r.CPULayers >= one.CPULayers {
		t.Fatal("second GPU should reduce offload")
	}
}

func TestMoEIsFaster(t *testing.T) {
	c := cat()
	cfg := Config{Quant: "Q4_K_M", CtxTotal: 4096, KVType: "f16"}
	cfg.ModelID = "moe"
	a, _ := c.Estimate(hw("a", "b"), cfg, DefaultTuning(), nil)
	cfg.ModelID = "dense"
	b, _ := c.Estimate(hw("a", "b"), cfg, DefaultTuning(), nil)
	if a.TGTokS <= b.TGTokS {
		t.Fatalf("moe %v vs dense %v", a.TGTokS, b.TGTokS)
	}
}

func TestLedgerSharesVRAM(t *testing.T) {
	c := cat()
	cfg := Config{ModelID: "dense", Quant: "Q4_K_M", CtxTotal: 4096, KVType: "f16", GPUMask: []bool{true}}
	led := &Ledger{GPU: []float64{14}}
	r, _ := c.Estimate(hw("a"), cfg, DefaultTuning(), led)
	if r.Verdict == "fits" {
		t.Fatal("should not fit when GPU is mostly claimed")
	}
}

func TestImportText(t *testing.T) {
	c := cat()
	c.GPUs["a"] = GPU{ID: "a", Name: "GeForce RTX 4080", VRAMGB: 16, Aliases: []string{"4080"}}
	c.GPUs["s"] = GPU{ID: "s", Name: "GeForce RTX 4080 SUPER", VRAMGB: 16, Aliases: []string{"4080 super"}}
	hw, _ := c.ImportText("CPU: AMD Ryzen 9 7950X\nMemory: 2 x G.Skill 32 GB (2 x 16 GB) DDR5-6000\nVideo Card: ASUS ROG GeForce RTX 4080 SUPER 16 GB")
	if len(hw.GPUs) != 1 || hw.GPUs[0].GPUID != "s" {
		t.Fatalf("gpus %+v", hw.GPUs)
	}
	if hw.RAMGB != 32 || hw.RAMBWGBs != 96 {
		t.Fatalf("ram %v %v", hw.RAMGB, hw.RAMBWGBs)
	}
}
