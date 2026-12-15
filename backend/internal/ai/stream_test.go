package ai

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestProposedPreview(t *testing.T) {
	cases := []struct{ in, want string }{
		{``, ""},
		{`{"prop`, ""},
		{`{"proposed"`, ""},
		{`{"proposed": `, ""},
		{`{"proposed": "Led a te`, "Led a te"},
		{`{"proposed": "Line one\nLine two", "reason": "x"}`, "Line one\nLine two"},
		{`{"proposed": "She said \"hi\" and left`, `She said "hi" and left`},
		{`{"proposed": "cut off escape \`, "cut off escape"},
		{`{"proposed": "café menu`, "café menu"},
		{`{"proposed": "half unicode \u00e`, "half unicode"},
		{`{"reason": "no proposal here"}`, ""},
	}
	for _, c := range cases {
		if got := ProposedPreview(c.in); got != c.want {
			t.Errorf("ProposedPreview(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := `{"proposed": "` + strings.Repeat("word ", 400)
	if got := ProposedPreview(long); len([]rune(got)) > maxPreview+1 || !strings.HasPrefix(got, "…") {
		t.Errorf("a long draft should show its tail, got %d runes", len([]rune(got)))
	}
}

// sseServer answers with the given server-sent lines.
func sseServer(t *testing.T, lines ...string) *Remote {
	t.Helper()
	s := newOpenAIServer(t, func(w http.ResponseWriter, body chatRequest, call int) {
		if !body.Stream {
			reply(w, `{"proposed": "whole reply"}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, l := range lines {
			fmt.Fprint(w, l+"\n\n")
		}
	})
	r := NewRemote()
	if err := r.Configure(s.URL+"/v1", "m", "", ""); err != nil {
		t.Fatal(err)
	}
	return r
}

func chunk(text string) string {
	return fmt.Sprintf(`data: {"choices":[{"delta":{"content":%q}}]}`, text)
}

func TestChatStreamReassemblesChunks(t *testing.T) {
	r := sseServer(t, chunk(`{"proposed": "Led `), chunk(`a team`), `data: {not json`, `: keep-alive`, chunk(`"}`), `data: [DONE]`)
	var seen []string
	got, err := r.ChatStream(context.Background(), nil, 100, true, func(acc string) { seen = append(seen, ProposedPreview(acc)) })
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"proposed": "Led a team"}` {
		t.Errorf("reply = %q", got)
	}
	if len(seen) != 3 || seen[0] != "Led" || seen[2] != "Led a team" {
		t.Errorf("previews = %q", seen)
	}
}

func TestChatStreamWorksWhenProviderIgnoresStream(t *testing.T) {
	s := newOpenAIServer(t, func(w http.ResponseWriter, body chatRequest, call int) { reply(w, `{"proposed": "plain"}`) })
	r := NewRemote()
	r.Configure(s.URL+"/v1", "m", "", "")
	got, err := r.ChatStream(context.Background(), nil, 100, true, func(string) { t.Error("nothing streamed") })
	if err != nil || got != `{"proposed": "plain"}` {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestChatStreamFallsBackWhenStreamFailsMidway(t *testing.T) {
	r := sseServer(t, chunk(`{"proposed": "par`), `data: {"error":{"message":"boom"}}`)
	got, err := r.ChatStream(context.Background(), nil, 100, true, nil)
	if err != nil || got != `{"proposed": "whole reply"}` {
		t.Errorf("fallback = %q, %v", got, err)
	}
}

func TestChatStreamEmptyStreamFallsBack(t *testing.T) {
	r := sseServer(t, `data: [DONE]`)
	got, err := r.ChatStream(context.Background(), nil, 100, true, nil)
	if err != nil || got != `{"proposed": "whole reply"}` {
		t.Errorf("fallback = %q, %v", got, err)
	}
}

func TestChatStreamCancelStops(t *testing.T) {
	r := sseServer(t, chunk(`{"proposed": "x`))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ChatStream(ctx, nil, 100, true, nil); err == nil {
		t.Error("a canceled request should return an error, not fall back")
	}
}

// Streaming changes what is shown, never what is stored: the same reply gives the same drafts.
func TestStreamedAndPlainRoundsStoreTheSame(t *testing.T) {
	reqFor := func() Request {
		r := guardRequest()
		r.Targets = []Target{experienceTarget}
		return r
	}
	reply := `{"proposed": "- Cleaned and joined order data with SQL\n- Automated a monthly report with Python\n- Built weekly sales dashboards in Tableau for the regional team"}`
	chat := chatScript(reply)
	stream := func(ctx context.Context, m []Message, n int, j bool, on func(string)) (string, error) {
		for i := 10; i < len(reply); i += 37 {
			on(reply[:i])
		}
		return reply, nil
	}
	plain, err := suggestWith(context.Background(), EngineRemote, chat, reqFor())
	if err != nil {
		t.Fatal(err)
	}
	var previews int
	rq := reqFor()
	rq.Progress = func(Progress) { previews++ }
	streamed, err := suggestStreaming(context.Background(), EngineRemote, chat, stream, rq)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(plain) != fmt.Sprint(streamed) || len(plain) == 0 {
		t.Errorf("plain %v != streamed %v", plain, streamed)
	}
	if previews == 0 {
		t.Error("no previews were reported")
	}
}
