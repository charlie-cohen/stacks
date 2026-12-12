// Package engine estimates whether an LLM fits on a set of devices and how fast it will run.
// All numbers are estimates; see README for the formulas and how to calibrate.
package engine

// Model describes the architecture facts needed for memory and speed math.
type Model struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Family         string   `json:"family"`
	Kind           string   `json:"kind"` // chat, coder, vision, embedding, reranker
	ParamsB        float64  `json:"params_b"`
	ActiveParamsB  float64  `json:"active_params_b"` // MoE active params per token; 0 = dense
	EmbedParamsB   float64  `json:"embed_params_b"`  // input embedding table, kept in RAM by llama.cpp
	Layers         int      `json:"layers"`
	FullAttnLayers int      `json:"full_attn_layers"` // layers with a full-length KV cache; 0 = all layers
	SlidingLayers  int      `json:"sliding_layers"`   // layers with a sliding-window KV cache
	SlidingWindow  int      `json:"sliding_window"`
	KVHeads        int      `json:"kv_heads"`
	HeadDim        int      `json:"head_dim"`
	LinearStateMB  float64  `json:"linear_state_mb"` // fixed recurrent state per slot (hybrid/linear attention)
	MaxCtx         int      `json:"max_ctx"`
	VisionGB       float64  `json:"vision_gb"` // mmproj file size, 0 = none
	Abilities      []string `json:"abilities"`
	License        string   `json:"license"`
	Released       string   `json:"released"`
	Notes          string   `json:"notes"`
	Verified       bool     `json:"verified"` // architecture checked against the published config
}

// Quant is a weight format with its average bits per weight.
type Quant struct {
	Name string  `json:"name"`
	BPW  float64 `json:"bpw"`
}

// GPU is one accelerator model.
type GPU struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Vendor  string   `json:"vendor"`
	VRAMGB  float64  `json:"vram_gb"`
	BWGBs   float64  `json:"bw_gbs"`
	TFLOPS  float64  `json:"tflops"` // dense fp16 tensor, approximate
	Aliases []string `json:"aliases"`
	Unified bool     `json:"unified"`
}

// GPUInst is a GPU installed in a hardware profile.
type GPUInst struct {
	GPUID      string  `json:"gpu_id"`
	Label      string  `json:"label"`
	ReservedGB float64 `json:"reserved_gb"` // VRAM used by something else (display, other services)
	// Optional overrides for custom cards.
	Name   string  `json:"name"`
	VRAMGB float64 `json:"vram_gb"`
	BWGBs  float64 `json:"bw_gbs"`
	TFLOPS float64 `json:"tflops"`
}

// Hardware is a machine.
type Hardware struct {
	Name       string    `json:"name"`
	GPUs       []GPUInst `json:"gpus"`
	RAMGB      float64   `json:"ram_gb"`
	RAMReserve float64   `json:"ram_reserved_gb"` // RAM used by OS and other services
	RAMBWGBs   float64   `json:"ram_bw_gbs"`
	CPU        string    `json:"cpu"`
}

// Config is one model placement request.
type Config struct {
	ModelID  string    `json:"model_id"`
	Model    *Model    `json:"model"` // inline custom model, overrides ModelID
	Quant    string    `json:"quant"`
	CtxTotal int       `json:"ctx_total"` // llama.cpp -c, shared by all slots
	Slots    int       `json:"slots"`     // -np
	KVType   string    `json:"kv_type"`   // f16, q8_0, q4_0
	GPUMask  []bool    `json:"gpu_mask"`  // which GPUs may be used; nil = all
	Split    []float64 `json:"split"`     // relative share per GPU; nil = proportional to free VRAM
	Vision   bool      `json:"vision"`    // load the mmproj
	FillCtx  int       `json:"fill_ctx"`  // tokens actually in context when generating (speed)
	ForceCPU int       `json:"force_cpu_layers"`
}

// Tuning holds calibration knobs.
type Tuning struct {
	GPUBWEff  float64 `json:"gpu_bw_eff"` // fraction of peak bandwidth reached while decoding
	CPUBWEff  float64 `json:"cpu_bw_eff"`
	PPMFU     float64 `json:"pp_mfu"`      // fraction of peak tensor TFLOPS reached in prompt processing
	CPUTFLOPS float64 `json:"cpu_tflops"`  // prompt processing on CPU
	CUDACtxGB float64 `json:"cuda_ctx_gb"` // fixed per-GPU overhead
	ComputeGB float64 `json:"compute_base_gb"`
	HopMs     float64 `json:"hop_ms"`   // per-token cost of crossing GPUs
	FudgeGB   float64 `json:"fudge_gb"` // extra GB per used GPU, for calibration
}

// DefaultTuning returns the starting calibration.
func DefaultTuning() Tuning {
	return Tuning{GPUBWEff: 0.75, CPUBWEff: 0.6, PPMFU: 0.25, CPUTFLOPS: 1.0, CUDACtxGB: 0.35, ComputeGB: 0.35, HopMs: 0.3}
}

// DeviceUse is memory placed on one device.
type DeviceUse struct {
	Name      string  `json:"name"`
	Index     int     `json:"index"` // GPU index, -1 for system RAM
	CapGB     float64 `json:"cap_gb"`
	WeightsGB float64 `json:"weights_gb"`
	KVGB      float64 `json:"kv_gb"`
	ComputeGB float64 `json:"compute_gb"`
	OtherGB   float64 `json:"other_gb"` // vision, recurrent state, CUDA context
	UsedGB    float64 `json:"used_gb"`
	Layers    int     `json:"layers"`
	PrevGB    float64 `json:"prev_gb"` // claimed by other loaded models
}

// Result is the estimate for one config.
type Result struct {
	ModelID    string       `json:"model_id"`
	ModelName  string       `json:"model_name"`
	Quant      string       `json:"quant"`
	Verdict    string       `json:"verdict"` // fits, offload, no
	Reason     string       `json:"reason"`
	Devices    []DeviceUse  `json:"devices"` // GPUs then RAM
	WeightsGB  float64      `json:"weights_gb"`
	KVGB       float64      `json:"kv_gb"`
	TotalGB    float64      `json:"total_gb"`
	GPULayers  int          `json:"gpu_layers"`
	CPULayers  int          `json:"cpu_layers"`
	TGTokS     float64      `json:"tg_tok_s"`
	PPTokS     float64      `json:"pp_tok_s"`
	KVPerTokKB float64      `json:"kv_per_token_kb"`
	MaxCtx     int          `json:"max_ctx_fit"` // largest total context that still fits at this quant (GPU only if verdict fits)
	Notes      []string     `json:"notes"`
	Curve      []CurvePoint `json:"curve"`
}
