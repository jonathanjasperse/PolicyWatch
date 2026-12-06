package llm

import (
	"context"
	"os"
	"strings"
	"testing"
)

// End-to-end check against a real model (set PW_MODEL to a Qwen GGUF).
func TestEngineConversationReuse(t *testing.T) {
	path := os.Getenv("PW_MODEL")
	if path == "" {
		t.Skip("PW_MODEL not set")
	}
	m, err := Load(path, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(m)
	defer e.Close()
	tok := m.Tok
	sys := Message{Role: "system", Content: "You answer questions about laws briefly."}
	conv := AppendTurn(tok, nil, sys)
	conv = AppendTurn(tok, conv, Message{Role: "user", Content: "What does HIPAA protect? One sentence."})
	conv = AppendAssistantStart(tok, conv)
	sp := DefaultSampler()
	sp.Temperature = 0
	text, gen, st, err := e.Generate(context.Background(), conv, GenOptions{MaxTokens: 60, Sampler: sp, Checkpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("turn 1 (%d prompt, %d cached, %.0f tok/s gen): %s", st.PromptTokens, st.CachedTokens, st.GenTPS, text)
	if !strings.Contains(strings.ToLower(text), "health") {
		t.Fatalf("unexpected answer: %q", text)
	}
	conv = append(conv, gen...)
	conv = AppendAssistantEnd(tok, conv)
	conv = AppendTurn(tok, conv, Message{Role: "user", Content: "Who enforces it? One sentence."})
	conv = AppendAssistantStart(tok, conv)
	text2, _, st2, err := e.Generate(context.Background(), conv, GenOptions{MaxTokens: 60, Sampler: sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("turn 2 (%d prompt, %d cached): %s", st2.PromptTokens, st2.CachedTokens, text2)
	if st2.CachedTokens < st.PromptTokens {
		t.Fatalf("expected follow-up to reuse the first turn (cached %d < %d)", st2.CachedTokens, st.PromptTokens)
	}
	// regenerate turn 1 from its checkpoint: must be identical with greedy sampling
	text3, _, st3, err := e.Generate(context.Background(), conv[:st.PromptTokens], GenOptions{MaxTokens: 60, Sampler: sp})
	if err != nil {
		t.Fatal(err)
	}
	if st3.CachedTokens != st.PromptTokens-1 || text3 != text {
		t.Fatalf("regenerate mismatch: cached=%d text=%q", st3.CachedTokens, text3)
	}
}
