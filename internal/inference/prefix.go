package inference

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hybridgroup/yzma/pkg/llama"
)

// A snapshot belongs to one Generator (model, frame, and context parameters).
// Only full native batches preceding the question are in state. The remaining
// static tokens are kept separately to form the original boundary batch.
type prefixSnapshot struct {
	system, records string
	tokens          int
	state           []byte
	tail            []llama.Token
}

func capturePrefix(lc llama.Context, system, records string, tokens int, tail []llama.Token) (*prefixSnapshot, error) {
	// BatchGetOne uses sequence 0. The hybrid memory serializer includes both
	// its attention KV and its recurrent state; the sampler is not part of it.
	size := llama.StateSeqGetSize(lc, 0)
	if size == 0 {
		return nil, errors.New("empty native prefix snapshot")
	}
	state := make([]byte, size)
	if n := llama.StateSeqGetData(lc, state, 0); n != size {
		return nil, fmt.Errorf("native prefix capture wrote %d of %d bytes", n, size)
	}
	// Own exactly the static data, never a slice of a buffer containing the question.
	return &prefixSnapshot{
		system: strings.Clone(system), records: strings.Clone(records), tokens: tokens,
		state: state, tail: append([]llama.Token(nil), tail...),
	}, nil
}

func (p *prefixSnapshot) restore(lc llama.Context) error {
	if n := llama.StateSeqSetData(lc, p.state, 0); n != uint64(len(p.state)) {
		return fmt.Errorf("native prefix restore read %d of %d bytes", n, len(p.state))
	}
	return nil
}

type tokenizedPrompt struct {
	pending        []llama.Token // only tokens that still need decoding
	total          int           // complete framed prompt, including any restored tokens
	beforeQuestion int           // offset of final message body in pending
}

func (g *Generator) tokenizePrompt(frame chatFrame, messages []string, hit *prefixSnapshot) (tokenizedPrompt, error) {
	var skipped int
	if hit != nil {
		// The entire records turn and all role framing preceding the question
		// have already been tokenized; only the unaligned tail needs decoding.
		skipped = hit.tokens
		closing := frame.literals[len(frame.literals)-1]
		frame = chatFrame{literals: [][]llama.Token{hit.tail, closing}, tokens: len(hit.tail) + len(closing)}
		messages = messages[len(messages)-1:]
	}
	n := skipped + frame.tokens
	bodies := make([][]llama.Token, len(messages))
	for i, message := range messages {
		if message == "" || !utf8.ValidString(message) {
			return tokenizedPrompt{}, errors.New("expected nonempty UTF-8 chat messages")
		}
		// Even literal role delimiters in the records or question are plain text.
		bodies[i] = llama.Tokenize(g.vocab, message, false, false)
		if len(bodies[i]) == 0 {
			return tokenizedPrompt{}, errors.New("message tokenization failed")
		}
		n += len(bodies[i])
	}
	// Startup omits the question body, not its role framing. Reserve at least
	// one question token plus the closing frame so an unusable prefix fails early.
	prefixOnly := len(messages)+1 < len(frame.literals)
	if prefixOnly {
		n++
	}
	if err := checkBudget(n, g.cfg.ModelMaxOutputTokens, g.cfg.ModelContextSize); err != nil {
		return tokenizedPrompt{}, err
	}
	p := tokenizedPrompt{pending: make([]llama.Token, 0, n-skipped), total: n}
	for i, body := range bodies {
		p.pending = append(p.pending, frame.literals[i]...)
		p.beforeQuestion = len(p.pending) // last body is always the question
		p.pending = append(p.pending, body...)
	}
	p.pending = append(p.pending, frame.literals[len(bodies)]...)
	if prefixOnly {
		p.beforeQuestion = len(p.pending)
	}
	return p, nil
}
