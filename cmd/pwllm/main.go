// Command pwllm is a small command-line front end for the Policy Watch
// model runner. It is useful for benchmarking and for checking output
// against other runtimes.
//
//	go run ./cmd/pwllm -m model.gguf -p "Explain the Clean Air Act" -n 128
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"policywatchai/internal/llm"
)

func main() {
	modelPath := flag.String("m", "", "path to a GGUF model")
	prompt := flag.String("p", "Summarize what a federal proposed rule is in two sentences.", "user prompt")
	raw := flag.Bool("raw", false, "feed the prompt without the chat template")
	n := flag.Int("n", 128, "tokens to generate")
	threads := flag.Int("t", 0, "prompt threads (0 = auto)")
	dthreads := flag.Int("td", 0, "generation threads (0 = auto)")
	temp := flag.Float64("temp", 0, "temperature (0 = greedy)")
	tokenize := flag.Bool("tokenize", false, "print token ids for the prompt and exit")
	bench := flag.Int("bench", 0, "if > 0, time prompt processing of this many tokens")
	force := flag.String("force", "", "teacher-force this continuation and print top-5 log-probs per step")
	cpuprof := flag.String("cpuprofile", "", "write a CPU profile")
	portable := flag.Bool("portable", false, "use the portable kernels (the Apple Silicon path)")
	flag.Parse()
	if *portable {
		llm.UsePortableKernels()
	}
	if *cpuprof != "" {
		f, err := os.Create(*cpuprof)
		if err == nil {
			pprof.StartCPUProfile(f)
			defer pprof.StopCPUProfile()
		}
	}
	if *modelPath == "" {
		fmt.Fprintln(os.Stderr, "usage: pwllm -m model.gguf [-p prompt]")
		os.Exit(2)
	}

	m, err := llm.Load(*modelPath, llm.LoadOptions{Threads: *threads, DecodeThreads: *dthreads})
	if err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "loaded in %v: %s\n", m.LoadTime.Round(time.Millisecond), m.Describe())

	if *tokenize {
		ids := m.Tok.Encode(*prompt, true)
		fmt.Println(ids)
		return
	}

	st := m.NewState()
	if *bench > 0 {
		toks := make([]int32, *bench)
		base := m.Tok.Encode(strings.Repeat("The quick brown fox jumps over the lazy dog. ", 1+*bench/10), false)
		copy(toks, base)
		t0 := time.Now()
		m.Forward(st, toks, true)
		el := time.Since(t0)
		fmt.Printf("prompt: %d tokens in %v = %.1f tok/s\n", *bench, el.Round(time.Millisecond), float64(*bench)/el.Seconds())
		st.Reset()
	}

	var ids []int32
	if *raw {
		ids = m.Tok.Encode(*prompt, true)
	} else {
		ids = llm.ChatPrompt(m.Tok, []llm.Message{{Role: "user", Content: *prompt}}, true)
	}
	sp := llm.DefaultSampler()
	sp.Temperature = float32(*temp)
	if *temp == 0 {
		sp.RepeatPenalty = 1
		sp.PresencePenalty = 0
	}
	sampler := llm.NewSampler(sp)

	t0 := time.Now()
	logits := m.Forward(st, ids, true)
	pp := time.Since(t0)
	if *force != "" {
		forced := m.Tok.Encode(*force, false)
		for _, ft := range forced {
			printTop(m, logits, 5)
			fmt.Printf("   <- forced %q\n", m.Tok.Decode([]int32{ft}, true))
			logits = m.Forward(st, []int32{ft}, true)
		}
		return
	}
	dec := m.Tok.NewStreamDecoder()
	var out []int32
	t1 := time.Now()
	for i := 0; i < *n; i++ {
		tok := sampler.Sample(logits, out)
		if m.Tok.EOG[tok] {
			break
		}
		out = append(out, tok)
		fmt.Print(dec.Push(tok))
		logits = m.Forward(st, []int32{tok}, true)
	}
	fmt.Print(dec.Flush())
	tg := time.Since(t1)
	fmt.Println()
	fmt.Fprintf(os.Stderr, "\nprompt %d tok in %v (%.1f tok/s) | generated %d tok in %v (%.1f tok/s)\n",
		len(ids), pp.Round(time.Millisecond), float64(len(ids))/pp.Seconds(),
		len(out), tg.Round(time.Millisecond), float64(len(out))/tg.Seconds())
	fmt.Fprintf(os.Stderr, "ids: %v\n", out)
}

func printTop(m *llm.Model, logits []float32, k int) {
	mx := logits[0]
	for _, l := range logits {
		if l > mx {
			mx = l
		}
	}
	var sum float64
	for _, l := range logits {
		sum += math.Exp(float64(l - mx))
	}
	idx := make([]int, len(logits))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return logits[idx[a]] > logits[idx[b]] })
	for _, i := range idx[:k] {
		lp := float64(logits[i]-mx) - math.Log(sum)
		fmt.Printf("(%q %.3f) ", m.Tok.Decode([]int32{int32(i)}, true), lp)
	}
}
