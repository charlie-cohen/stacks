package hf

import (
	"encoding/json"
	"testing"
)

func TestHybridConfig(t *testing.T) {
	raw := `{"text_config":{"num_hidden_layers":4,"hidden_size":1000,"num_attention_heads":10,"num_key_value_heads":2,"head_dim":128,"vocab_size":1000000,"max_position_embeddings":4096,
	"layer_types":["linear_attention","linear_attention","linear_attention","full_attention"],"linear_num_value_heads":8,"linear_key_head_dim":16,"linear_value_head_dim":16},"vision_config":{}}`
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	m := FromConfig("org/x", cfg, 5)
	if m.Layers != 4 || m.FullAttnLayers != 1 || m.KVHeads != 2 || m.HeadDim != 128 {
		t.Fatalf("bad model %+v", m)
	}
	if m.LinearStateMB <= 0 || m.VisionGB == 0 || m.EmbedParamsB != 1 {
		t.Fatalf("bad extras %+v", m)
	}
}
