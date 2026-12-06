package llm

import "strings"

// Message is one chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatPrompt renders messages with the ChatML template used by Qwen models
// and returns token ids. Content is tokenized with control tokens disabled so
// text scraped from the web cannot inject chat markers. When addGeneration is
// set the assistant header is appended with an empty think block, which puts
// Qwen3.x models in their fast non-thinking mode.
func ChatPrompt(t *Tokenizer, msgs []Message, addGeneration bool) []int32 {
	var out []int32
	for _, m := range msgs {
		out = AppendTurn(t, out, m)
	}
	if addGeneration {
		out = AppendAssistantStart(t, out)
	}
	return out
}

// AppendTurn appends one complete ChatML turn.
func AppendTurn(t *Tokenizer, out []int32, m Message) []int32 {
	start, _ := t.TokenID("<|im_start|>")
	end, _ := t.TokenID("<|im_end|>")
	out = append(out, start)
	out = append(out, t.Encode(m.Role+"\n"+strings.TrimSpace(m.Content), false)...)
	out = append(out, end)
	out = append(out, t.Encode("\n", false)...)
	return out
}

// AppendAssistantStart appends the assistant header (and an empty think block
// when the vocabulary has one).
func AppendAssistantStart(t *Tokenizer, out []int32) []int32 {
	start, _ := t.TokenID("<|im_start|>")
	out = append(out, start)
	out = append(out, t.Encode("assistant\n", false)...)
	think, ok1 := t.TokenID("<think>")
	endThink, ok2 := t.TokenID("</think>")
	if ok1 && ok2 {
		out = append(out, think)
		out = append(out, t.Encode("\n\n", false)...)
		out = append(out, endThink)
		out = append(out, t.Encode("\n\n", false)...)
	}
	return out
}

// AppendAssistantEnd closes an assistant turn after generation.
func AppendAssistantEnd(t *Tokenizer, out []int32) []int32 {
	end, _ := t.TokenID("<|im_end|>")
	out = append(out, end)
	return append(out, t.Encode("\n", false)...)
}
