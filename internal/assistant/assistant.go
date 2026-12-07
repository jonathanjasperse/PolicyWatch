// Package assistant turns the local model into a policy explainer: it
// summarizes documents, answers questions grounded in the aggregated
// policies and drafts letters to representatives.
package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"policywatchai/internal/llm"
	"policywatchai/internal/policy"
	"policywatchai/internal/sources"
)

// ErrNoModel is returned while no model is loaded.
var ErrNoModel = errors.New("the language model is not loaded yet")

// Source is a document a chat answer drew on.
type Source struct {
	N      int    `json:"n"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Number string `json:"number"`
	Kind   string `json:"kind"`
}

// Turn is one chat message.
type Turn struct {
	Role    string        `json:"role"`
	Content string        `json:"content"`
	Sent    string        `json:"sent,omitempty"` // user content as given to the model
	Sources []Source      `json:"sources,omitempty"`
	Stats   *llm.GenStats `json:"stats,omitempty"`
	At      time.Time     `json:"at"`
}

// Conversation is a chat thread, either general or about one policy.
type Conversation struct {
	ID       string    `json:"id"`
	PolicyID string    `json:"policyId,omitempty"`
	Title    string    `json:"title"`
	State    string    `json:"state"`
	Turns    []Turn    `json:"turns"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`

	tokens []int32      // rendered history; nil means rebuild
	shown  map[int]bool // document chunks already given to the model
	system string       // system prompt the tokens were built with
}

// Assistant holds the model and the conversations.
type Assistant struct {
	mu        sync.Mutex
	eng       *llm.Engine
	modelName string
	store     *policy.Store
	agg       *sources.Aggregator
	convs     map[string]*Conversation
	path      string
	Temp      float32
}

// New creates an assistant persisting conversations under dir.
func New(store *policy.Store, agg *sources.Aggregator, dir string) *Assistant {
	a := &Assistant{store: store, agg: agg, convs: map[string]*Conversation{}, path: filepath.Join(dir, "conversations.json"), Temp: 0.7}
	if b, err := os.ReadFile(a.path); err == nil {
		var list []*Conversation
		if json.Unmarshal(b, &list) == nil {
			for _, c := range list {
				a.convs[c.ID] = c
			}
		}
	}
	return a
}

// SetEngine installs (or removes, with nil) the model engine.
func (a *Assistant) SetEngine(e *llm.Engine, name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.eng, a.modelName = e, name
	for _, c := range a.convs {
		c.tokens = nil
	}
}

func (a *Assistant) engine() (*llm.Engine, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.eng, a.modelName
}

func (a *Assistant) sampler(temp float32) llm.SamplerParams {
	s := llm.DefaultSampler()
	s.Temperature = temp
	s.Seed = time.Now().UnixNano()
	return s
}

func kindLabel(k string) string {
	switch k {
	case policy.KindBill:
		return "bill"
	case policy.KindLaw:
		return "law"
	case policy.KindRule:
		return "final rule"
	case policy.KindProposedRule:
		return "proposed rule"
	case policy.KindExecutiveOrder:
		return "presidential action"
	case policy.KindNotice:
		return "agency notice"
	case policy.KindPress:
		return "government announcement"
	case policy.KindHearing:
		return "legislative committee hearing"
	}
	return "policy document"
}

func header(p *policy.Policy) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\n", p.Title)
	if p.Number != "" {
		fmt.Fprintf(&b, "Identifier: %s\n", p.Number)
	}
	fmt.Fprintf(&b, "Type: %s (%s)\n", kindLabel(p.Kind), levelLabel(p))
	if p.Agency != "" {
		fmt.Fprintf(&b, "Issued by: %s\n", p.Agency)
	}
	if p.Status != "" {
		fmt.Fprintf(&b, "Status: %s\n", p.Status)
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", p.HearingAt, time.Local); err == nil {
		fmt.Fprintf(&b, "Hearing: %s\n", t.Format("Monday, January 2, 2006, 3:04 PM"))
	} else if !p.Published.IsZero() {
		fmt.Fprintf(&b, "Date: %s\n", p.Published.Format("January 2, 2006"))
	}
	if p.EffectiveOn != "" {
		fmt.Fprintf(&b, "Effective: %s\n", p.EffectiveOn)
	}
	if p.CommentsClose != "" {
		fmt.Fprintf(&b, "Public comments close: %s\n", p.CommentsClose)
	}
	if p.Abstract != "" {
		fmt.Fprintf(&b, "Abstract: %s\n", p.Abstract)
	}
	return b.String()
}

func levelLabel(p *policy.Policy) string {
	switch {
	case p.Level == "state" && p.Locality != "":
		return policy.StateName(p.State) + ", about " + p.Locality
	case p.Level == "state":
		return policy.StateName(p.State)
	case p.Level == "local":
		if p.Locality != "" && p.State != "" {
			return p.Locality + ", " + policy.StateName(p.State)
		}
		return "local government"
	}
	return "federal"
}

// ---------------------------------------------------------------------------
// Document excerpts
// ---------------------------------------------------------------------------

// Chunks splits text into paragraphs grouped to about size characters.
func Chunks(text string, size int) []string {
	paras := strings.Split(text, "\n\n")
	var out []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for _, p := range paras {
		p = strings.TrimSpace(p)
		for len(p) > size {
			cut := strings.LastIndexAny(p[:size], ".;\n")
			if cut < size/2 {
				cut = strings.LastIndex(p[:size], " ")
			}
			if cut <= 0 {
				cut = size
			}
			flush()
			out = append(out, strings.TrimSpace(p[:cut+1]))
			p = p[cut+1:]
		}
		if cur.Len()+len(p) > size {
			flush()
		}
		if cur.Len() > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(p)
	}
	flush()
	return out
}

// excerpt picks the opening of a document plus the passages most related to
// the query, in document order, within budget characters.
func excerpt(chunks []string, query string, budget int, skip map[int]bool) ([]int, string) {
	var pick []int
	used := 0
	take := func(i int) bool {
		if skip[i] || contains(pick, i) || used+len(chunks[i]) > budget {
			return false
		}
		pick = append(pick, i)
		used += len(chunks[i])
		return true
	}
	if len(skip) == 0 {
		for i := 0; i < len(chunks) && used < budget/3; i++ {
			if !take(i) {
				break
			}
		}
	}
	for _, i := range policy.RankChunks(query, chunks, 24) {
		take(i)
	}
	sort.Ints(pick)
	var b strings.Builder
	last := -1
	for _, i := range pick {
		if last >= 0 && i != last+1 {
			b.WriteString("\n[…]\n")
		}
		b.WriteString(chunks[i])
		b.WriteString("\n")
		last = i
	}
	return pick, strings.TrimSpace(b.String())
}

func contains(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func (a *Assistant) documentText(ctx context.Context, p *policy.Policy) string {
	if a.agg == nil {
		return ""
	}
	t, err := a.agg.FetchText(ctx, p)
	if err != nil {
		return ""
	}
	return t
}

// ---------------------------------------------------------------------------
// Summaries
// ---------------------------------------------------------------------------

// summarySystem asks for the substance of a policy and the ways it could harm
// people, judged by its effects rather than by politics, and only as far as
// the text supports.
const summarySystem = `You write detailed, plain-language summaries of U.S. laws, bills, regulations and executive actions for the general public. You get to the heart of what a policy actually does, beyond its title, and you point out how it could harm people in the United States. You are nonpartisan: you judge a policy by its effects on people, not by which party or official is behind it. You only state facts found in the supplied text, and you never invent a harm the text gives no basis for.`

// Summarize writes a plain-language summary of a policy, with the ways it
// could harm people, and stores it.
func (a *Assistant) Summarize(ctx context.Context, id string, onToken func(string), onPrefill func(done, total int)) (*policy.Summary, llm.GenStats, error) {
	var st llm.GenStats
	eng, name := a.engine()
	if eng == nil {
		return nil, st, ErrNoModel
	}
	p, ok := a.store.Get(id)
	if !ok {
		return nil, st, errors.New("policy not found")
	}
	text := a.documentText(ctx, p)
	var doc string
	if text != "" {
		_, doc = excerpt(Chunks(text, 900), p.Title+" "+p.Abstract, 12000, nil)
	}
	var u strings.Builder
	fmt.Fprintf(&u, "Summarize this %s for a general reader.\n\n%s", kindLabel(p.Kind), header(p))
	if doc != "" {
		fmt.Fprintf(&u, "\nDocument text (excerpts):\n\"\"\"\n%s\n\"\"\"\n", doc)
	} else {
		u.WriteString("\n(Only the details above are available; the full text could not be retrieved.)\n")
	}
	u.WriteString(`
Rules:
- In short: what the policy really does and why it matters.
- Key points: 4 to 6 bullets on the main changes, who is affected, money, costs or penalties, and deadlines, with the specific numbers, dates, groups and places the text names. Leave out anything the text does not cover.
- Possible harms: 2 to 4 bullets, each one way it could hurt people in the United States: who would be hurt, how and why, based on what the text says the policy does. Look at what it requires or restricts (costs, penalties, lost access) and at what it removes or weakens (exemptions, rollbacks, less oversight, less information for regulators or the public). List harms only, never benefits, and no guesses the text does not support. If you find none, write the single bullet "None clear from the text."
- What happens next: the next step the text gives, such as a comment deadline or effective date. Leave this line out if the text gives none.
- Use only facts from the text above. Stay under 320 words. Stop after the last section.

Write the summary in exactly this shape:

In short: <one or two sentences>

Key points:
- <point>
- <point>

Possible harms:
- <harm>
- <harm>

What happens next: <one sentence>`)
	msgs := []llm.Message{{Role: "system", Content: summarySystem}, {Role: "user", Content: u.String()}}
	toks := llm.ChatPrompt(eng.Model().Tok, msgs, true)
	out, _, st, err := eng.Generate(ctx, toks, llm.GenOptions{
		MaxTokens: 700, Sampler: a.sampler(0.3), OnToken: onToken, OnPrefill: onPrefill,
	})
	if err != nil {
		return nil, st, err
	}
	out = trimSummary(out)
	if st.StopReason == "cancelled" || out == "" {
		return nil, st, context.Canceled
	}
	sum := &policy.Summary{Text: out, Model: name, CreatedAt: time.Now()}
	a.store.SetSummary(id, sum)
	return sum, st, nil
}

// trimSummary drops what a small model sometimes writes after the summary,
// such as the instructions repeated back, which starts with "Rules:".
func trimSummary(out string) string {
	if i := strings.Index(out, "\nRules:"); i >= 0 {
		out = out[:i]
	}
	return strings.TrimSpace(out)
}

// ---------------------------------------------------------------------------
// Chat
// ---------------------------------------------------------------------------

// SystemPrompt is the chat assistant's instructions.
func SystemPrompt(state string, now time.Time) string {
	return fmt.Sprintf(`You are Policy Watch, a nonpartisan civic assistant made by The Digital Commons Project. You help people understand U.S. federal and state laws, bills, regulations and executive actions.

Rules:
- Base answers on the documents supplied in the conversation. Whenever you mention a document, cite its number in square brackets, like [2].
- If the documents do not answer the question, say so plainly and suggest where to look. Never invent bill numbers, votes, dates, quotes or links.
- Be neutral: explain what a policy does, who it affects and what happens next. When asked for arguments, give the strongest case on each side.
- Use plain language, short paragraphs and bullets. Stay under 250 words unless asked for more.
- This is general information, not legal advice.

Today is %s. The user lives in %s.`, now.Format("Monday, January 2, 2006"), policy.StateName(state))
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// NewConversation starts a chat, optionally about one policy.
func (a *Assistant) NewConversation(state, policyID string) *Conversation {
	c := &Conversation{ID: newID(), PolicyID: policyID, State: state, Title: "New chat", Created: time.Now(), Updated: time.Now()}
	if p, ok := a.store.Get(policyID); ok && policyID != "" {
		c.Title = p.Title
	}
	a.mu.Lock()
	a.convs[c.ID] = c
	a.mu.Unlock()
	return c
}

// Conversations lists chats, newest first.
func (a *Assistant) Conversations() []Conversation {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Conversation, 0, len(a.convs))
	for _, c := range a.convs {
		cc := *c
		cc.Turns = nil
		out = append(out, cc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

// Conversation returns one chat with its turns.
func (a *Assistant) Conversation(id string) (*Conversation, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.convs[id]
	if !ok {
		return nil, false
	}
	cc := *c
	cc.Turns = append([]Turn(nil), c.Turns...)
	return &cc, true
}

// DeleteConversation removes a chat.
func (a *Assistant) DeleteConversation(id string) {
	a.mu.Lock()
	delete(a.convs, id)
	a.mu.Unlock()
	a.save()
}

func (a *Assistant) save() {
	a.mu.Lock()
	list := make([]*Conversation, 0, len(a.convs))
	for _, c := range a.convs {
		if len(c.Turns) > 0 {
			list = append(list, c)
		}
	}
	b, err := json.Marshal(list)
	a.mu.Unlock()
	if err != nil {
		return
	}
	tmp := a.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, a.path)
	}
}

// retrieval builds the context block for a question.
func (a *Assistant) retrieval(ctx context.Context, c *Conversation, question string) (string, []Source) {
	if c.PolicyID != "" {
		p, ok := a.store.Get(c.PolicyID)
		if !ok {
			return "", nil
		}
		text := a.documentText(ctx, p)
		var b strings.Builder
		first := len(c.Turns) == 0
		if first {
			b.WriteString("Document [1]:\n")
			b.WriteString(header(p))
			if p.Summary != nil {
				b.WriteString("Summary: " + p.Summary.Text + "\n")
			}
		}
		if text != "" {
			if c.shown == nil {
				c.shown = map[int]bool{}
			}
			budget := 3500
			if first {
				budget = 7000
			}
			pick, ex := excerpt(Chunks(text, 900), question, budget, c.shown)
			for _, i := range pick {
				c.shown[i] = true
			}
			if ex != "" {
				if first {
					b.WriteString("\nText excerpts:\n\"\"\"\n" + ex + "\n\"\"\"\n")
				} else {
					b.WriteString("More passages from document [1]:\n\"\"\"\n" + ex + "\n\"\"\"\n")
				}
			}
		}
		return b.String(), []Source{{N: 1, ID: p.ID, Title: p.Title, Number: p.Number, Kind: p.Kind}}
	}

	hits := a.store.Search(question, c.State, 6)
	if len(hits) < 3 {
		recent := a.store.List(policy.Filter{State: c.State, Limit: 6})
		for _, r := range recent {
			if len(hits) >= 6 {
				break
			}
			dup := false
			for _, h := range hits {
				dup = dup || h.ID == r.ID
			}
			if !dup {
				hits = append(hits, r)
			}
		}
	}
	if len(hits) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("Documents from the user's policy feed:\n")
	var srcs []Source
	for i, p := range hits {
		n := i + 1
		desc := p.Abstract
		if p.Summary != nil {
			desc = p.Summary.Text
		}
		if len(desc) > 600 {
			desc = desc[:600] + "…"
		}
		fmt.Fprintf(&b, "\n[%d] %s", n, p.Title)
		if p.Number != "" {
			fmt.Fprintf(&b, " (%s)", p.Number)
		}
		fmt.Fprintf(&b, "\n%s, %s", capFirst(kindLabel(p.Kind)), levelLabel(p))
		if p.Agency != "" {
			fmt.Fprintf(&b, ", %s", p.Agency)
		}
		if p.Status != "" {
			fmt.Fprintf(&b, ". Status: %s", p.Status)
		}
		if !p.Published.IsZero() {
			fmt.Fprintf(&b, ". Dated %s", p.Published.Format("Jan 2, 2006"))
		}
		b.WriteString(".\n")
		if desc != "" {
			b.WriteString(desc + "\n")
		}
		srcs = append(srcs, Source{N: n, ID: p.ID, Title: p.Title, Number: p.Number, Kind: p.Kind})
	}
	return b.String(), srcs
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// render builds the token history for a conversation from its turns.
func (a *Assistant) render(tok *llm.Tokenizer, c *Conversation, system string, fromTurn int) []int32 {
	out := llm.AppendTurn(tok, nil, llm.Message{Role: "system", Content: system})
	for _, t := range c.Turns[fromTurn:] {
		content := t.Content
		if t.Role == "user" && t.Sent != "" {
			content = t.Sent
		}
		if t.Role == "assistant" {
			out = llm.AppendAssistantStart(tok, out)
			out = append(out, tok.Encode(strings.TrimSpace(content), false)...)
			out = llm.AppendAssistantEnd(tok, out)
			continue
		}
		out = llm.AppendTurn(tok, out, llm.Message{Role: t.Role, Content: content})
	}
	return out
}

// Ask answers a question in a conversation, streaming the reply.
func (a *Assistant) Ask(ctx context.Context, convID, question string, onToken func(string), onPrefill func(done, total int)) (*Turn, error) {
	eng, _ := a.engine()
	if eng == nil {
		return nil, ErrNoModel
	}
	a.mu.Lock()
	c, ok := a.convs[convID]
	a.mu.Unlock()
	if !ok {
		return nil, errors.New("conversation not found")
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, errors.New("empty question")
	}
	tok := eng.Model().Tok
	system := SystemPrompt(c.State, time.Now())
	if c.tokens == nil || c.system != system {
		c.tokens = a.render(tok, c, system, 0)
		c.system = system
	}

	shownBefore := map[int]bool{}
	for k, v := range c.shown {
		shownBefore[k] = v
	}
	ctxBlock, srcs := a.retrieval(ctx, c, question)
	sent := question
	if ctxBlock != "" {
		sent = ctxBlock + "\nQuestion: " + question
	}
	const maxNew = 640
	prompt := llm.AppendTurn(tok, append([]int32(nil), c.tokens...), llm.Message{Role: "user", Content: sent})
	prompt = llm.AppendAssistantStart(tok, prompt)
	// Drop the oldest exchanges when the history no longer fits.
	for from := 2; len(prompt)+maxNew > eng.MaxContext && from <= len(c.Turns); from += 2 {
		base := a.render(tok, c, system, from)
		prompt = llm.AppendTurn(tok, base, llm.Message{Role: "user", Content: sent})
		prompt = llm.AppendAssistantStart(tok, prompt)
	}
	if len(prompt)+maxNew > eng.MaxContext {
		c.shown = shownBefore
		return nil, llm.ErrContextFull
	}

	out, gen, st, err := eng.Generate(ctx, prompt, llm.GenOptions{
		MaxTokens: maxNew, Sampler: a.sampler(a.Temp), OnToken: onToken, OnPrefill: onPrefill,
	})
	if err != nil {
		c.shown = shownBefore
		return nil, err
	}
	now := time.Now()
	user := Turn{Role: "user", Content: question, Sent: sent, At: now}
	reply := Turn{Role: "assistant", Content: strings.TrimSpace(out), Sources: srcs, Stats: &st, At: now}
	c.tokens = llm.AppendAssistantEnd(tok, append(prompt, gen...))
	a.mu.Lock()
	if len(c.Turns) == 0 && c.PolicyID == "" {
		c.Title = question
		if len(c.Title) > 70 {
			c.Title = c.Title[:70] + "…"
		}
	}
	c.Turns = append(c.Turns, user, reply)
	c.Updated = now
	a.mu.Unlock()
	a.save()
	return &reply, nil
}

// ---------------------------------------------------------------------------
// Letters to representatives
// ---------------------------------------------------------------------------

// LetterRequest describes a letter to an official.
type LetterRequest struct {
	PolicyID        string `json:"policyId"`
	Stance          string `json:"stance"` // support | oppose | amend | concerned
	Points          string `json:"points"`
	RecipientName   string `json:"recipientName"`
	RecipientOffice string `json:"recipientOffice"`
	SenderName      string `json:"senderName"`
	SenderAddress   string `json:"senderAddress"`
}

func stancePhrase(s string) string {
	switch s {
	case "support":
		return "supports it and asks the official to vote for or defend it"
	case "oppose":
		return "opposes it and asks the official to vote against or work to stop it"
	case "amend":
		return "wants it changed and asks the official to push for amendments"
	}
	return "has concerns about it and asks the official to explain their position and act on those concerns"
}

func salutation(r LetterRequest) string {
	name := strings.TrimSpace(r.RecipientName)
	if name == "" {
		return "Dear Representative"
	}
	office := strings.ToLower(r.RecipientOffice)
	last := name
	if f := strings.Fields(name); len(f) > 1 {
		last = f[len(f)-1]
	}
	switch {
	case strings.Contains(office, "senator"):
		return "Dear Senator " + last
	case strings.Contains(office, "governor"):
		return "Dear Governor " + last
	case strings.Contains(office, "representative"), strings.Contains(office, "delegate"):
		return "Dear Representative " + last
	case strings.Contains(office, "assembly"):
		return "Dear Assemblymember " + last
	}
	return "Dear " + name
}

func signature(r LetterRequest) string {
	s := "Sincerely,\n" + strings.TrimSpace(r.SenderName)
	if r.SenderAddress != "" {
		s += "\n" + strings.TrimSpace(r.SenderAddress)
	}
	return strings.TrimSpace(s)
}

// LetterSubject proposes an email subject line.
func LetterSubject(p *policy.Policy, stance string) string {
	verb := map[string]string{"support": "Please support", "oppose": "Please oppose", "amend": "Please amend"}[stance]
	if verb == "" {
		verb = "Constituent concerns about"
	}
	ref := p.Number
	if ref == "" || strings.HasPrefix(ref, "FR Doc.") {
		ref = p.Title
		if len(ref) > 80 {
			ref = ref[:80] + "…"
		}
	}
	return verb + " " + ref
}

// LetterTemplate writes a plain letter without the model.
func LetterTemplate(p *policy.Policy, r LetterRequest) string {
	ref := p.Title
	if p.Number != "" && !strings.HasPrefix(p.Number, "FR Doc.") {
		ref = p.Number + ", " + p.Title
	}
	ask := map[string]string{
		"support": "I am writing to ask you to support it.",
		"oppose":  "I am writing to ask you to oppose it.",
		"amend":   "I am writing to ask you to work to amend it.",
	}[r.Stance]
	if ask == "" {
		ask = "I am writing to share my concerns and to ask where you stand."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s,\n\nAs your constituent, I am contacting you about %s. %s\n\n", salutation(r), ref, ask)
	if strings.TrimSpace(r.Points) != "" {
		fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(r.Points))
	}
	b.WriteString("I would appreciate a reply explaining what you will do on this issue. Thank you for your time and for your service.\n\n")
	b.WriteString(signature(r))
	return b.String()
}

// DraftLetter writes a letter with the model, streaming it.
func (a *Assistant) DraftLetter(ctx context.Context, r LetterRequest, onToken func(string)) (string, error) {
	eng, _ := a.engine()
	if eng == nil {
		return "", ErrNoModel
	}
	p, ok := a.store.Get(r.PolicyID)
	if !ok {
		return "", errors.New("policy not found")
	}
	var u strings.Builder
	u.WriteString("Write a short email from a constituent to an elected official.\n\n")
	fmt.Fprintf(&u, "Recipient: %s %s\n", r.RecipientOffice, r.RecipientName)
	fmt.Fprintf(&u, "The constituent %s.\n", stancePhrase(r.Stance))
	if strings.TrimSpace(r.Points) != "" {
		fmt.Fprintf(&u, "The constituent's own reasons, to be kept in their words where possible:\n%s\n", strings.TrimSpace(r.Points))
	}
	fmt.Fprintf(&u, "\nAbout the policy:\n%s", header(p))
	if p.Summary != nil {
		fmt.Fprintf(&u, "Summary: %s\n", p.Summary.Text)
	}
	fmt.Fprintf(&u, `
Requirements:
- Start with "%s," and end with exactly:
%s
- 120 to 200 words, respectful and specific, in the first person.
- Name the policy, state the request clearly, and ask for a reply.
- Use only facts given above. No subject line, no placeholders in brackets.`, salutation(r), signature(r))
	msgs := []llm.Message{
		{Role: "system", Content: "You help constituents write clear, courteous, persuasive letters to their elected officials."},
		{Role: "user", Content: u.String()},
	}
	toks := llm.ChatPrompt(eng.Model().Tok, msgs, true)
	out, _, st, err := eng.Generate(ctx, toks, llm.GenOptions{MaxTokens: 420, Sampler: a.sampler(0.6), OnToken: onToken})
	if err != nil {
		return "", err
	}
	if st.StopReason == "cancelled" {
		return strings.TrimSpace(out), context.Canceled
	}
	return strings.TrimSpace(out), nil
}
