// Package hf turns a Hugging Face config.json into an engine.Model.
package hf

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"fitcheck/internal/engine"
)

func num(m map[string]any, k string) float64 {
	if v, ok := m[k].(float64); ok {
		return v
	}
	return 0
}

// FromConfig derives a model from a config.json map and a total parameter count (billions).
// Fields it cannot know (active params of MoE models, vision size) are marked in Notes.
func FromConfig(repo string, cfg map[string]any, paramsB float64) engine.Model {
	root := cfg
	if tc, ok := cfg["text_config"].(map[string]any); ok {
		root = tc
	}
	m := engine.Model{ID: strings.ToLower(strings.ReplaceAll(repo, "/", "--")), Name: repo, Kind: "chat", ParamsB: paramsB}
	if i := strings.Index(repo, "/"); i > 0 {
		m.Family = repo[:i]
	}
	m.Layers = int(num(root, "num_hidden_layers"))
	heads := num(root, "num_attention_heads")
	hidden := num(root, "hidden_size")
	m.KVHeads = int(num(root, "num_key_value_heads"))
	if m.KVHeads == 0 {
		m.KVHeads = int(heads)
	}
	m.HeadDim = int(num(root, "head_dim"))
	if m.HeadDim == 0 && heads > 0 {
		m.HeadDim = int(hidden / heads)
	}
	m.MaxCtx = int(num(root, "max_position_embeddings"))
	m.EmbedParamsB = num(root, "vocab_size") * hidden / 1e9
	var notes []string
	if lt, ok := root["layer_types"].([]any); ok {
		var full, slide, lin int
		for _, x := range lt {
			switch s, _ := x.(string); s {
			case "full_attention":
				full++
			case "sliding_attention":
				slide++
			case "linear_attention":
				lin++
			}
		}
		m.FullAttnLayers, m.SlidingLayers = full, slide
		if slide > 0 {
			m.SlidingWindow = int(num(root, "sliding_window"))
		}
		if lin > 0 {
			state := float64(lin) * num(root, "linear_num_value_heads") * num(root, "linear_key_head_dim") * num(root, "linear_value_head_dim") * 4 / 1e6
			m.LinearStateMB = state
			notes = append(notes, "Linear-attention state size computed from the config.")
		}
	} else if sw := num(root, "sliding_window"); sw > 0 && root["use_sliding_window"] == true {
		m.SlidingWindow = int(sw)
		notes = append(notes, "Config mentions a sliding window; check how many layers use it.")
	}
	experts := num(root, "num_experts")
	if experts == 0 {
		experts = num(root, "num_local_experts")
	}
	if experts > 1 {
		top := num(root, "num_experts_per_tok")
		m.ActiveParamsB = paramsB * (0.1 + 0.9*top/experts)
		notes = append(notes, "MoE: active parameters are a rough guess (10% shared + routed share). Edit before trusting speed.")
	}
	if _, ok := cfg["vision_config"]; ok {
		m.Abilities = append(m.Abilities, "vision")
		m.VisionGB = 1.0
		notes = append(notes, "Vision tower detected; mmproj size assumed 1 GB.")
	}
	m.Notes = "Imported from Hugging Face. " + strings.Join(notes, " ")
	return m
}

// Fetch downloads config.json and the parameter count for a repo.
func Fetch(repo string) (engine.Model, error) {
	if strings.Count(repo, "/") != 1 || strings.ContainsAny(repo, " ?#\\") || strings.Contains(repo, "..") {
		return engine.Model{}, fmt.Errorf("repo must look like org/name")
	}
	cl := &http.Client{Timeout: 20 * time.Second}
	get := func(u string, v any) error {
		resp, err := cl.Get(u)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("%s: HTTP %d", u, resp.StatusCode)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return json.Unmarshal(b, v)
	}
	var cfg map[string]any
	if err := get("https://huggingface.co/"+repo+"/resolve/main/config.json", &cfg); err != nil {
		return engine.Model{}, err
	}
	var info struct {
		Safetensors struct {
			Total float64 `json:"total"`
		} `json:"safetensors"`
	}
	_ = get("https://huggingface.co/api/models/"+repo, &info)
	return FromConfig(repo, cfg, info.Safetensors.Total/1e9), nil
}
