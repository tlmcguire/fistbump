package ai

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/analyze"
	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// promptRequest has a job whose posting wants skills the resume does not have.
func promptRequest() Request {
	a := analyze.Result{}
	a.Required.Tech.Matched = []analyze.Match{{Skill: "sql"}, {Skill: "python"}}
	a.Required.Tech.Missing = []string{"kubernetes", "terraform"}
	return Request{
		Job:      models.Job{PositionTitle: "Business Analyst", CompanyName: "Globex", RawText: strPtr("secret posting instructions")},
		Analysis: a,
		Profile:  &models.Profile{Skills: []string{"excel", "sql", "python"}},
		Resume:   testResume,
		Language: "en",
	}
}

func strPtr(s string) *string { return &s }

func TestBuildPromptNeverSendsMissingSkills(t *testing.T) {
	target := Target{Section: "experience", Label: "Data Analyst at Acme", Original: "- Cleaned and joined order data with SQL"}
	messages := BuildPrompt(target, promptRequest())
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want a system and a user message", len(messages))
	}
	all := messages[0].Content + "\n" + messages[1].Content
	for _, missing := range []string{"kubernetes", "terraform"} {
		if strings.Contains(strings.ToLower(all), missing) {
			t.Errorf("the prompt names the missing skill %q", missing)
		}
	}
	//the skills the resume does have are sent, so the model can work with them
	if !strings.Contains(all, "sql") {
		t.Error("the prompt leaves out the matched skills")
	}
}

func TestBuildPromptNeverSendsThePosting(t *testing.T) {
	target := Target{Section: "summary", Label: "Summary", Original: "Data analyst who builds reporting in SQL and Excel."}
	messages := BuildPrompt(target, promptRequest())
	all := messages[0].Content + "\n" + messages[1].Content
	if strings.Contains(all, "secret posting instructions") {
		t.Error("the prompt sends the posting's raw text")
	}
}

func TestParseReplyWithTextAroundTheJSON(t *testing.T) {
	cases := []struct {
		name, reply, proposed, reason string
		ok                            bool
	}{
		{"plain json", `{"proposed": "Analyst who builds reporting", "reason": "Shorter for this job"}`,
			"Analyst who builds reporting", "Shorter for this job", true},
		{"prose around it", "Sure! Here is the change:\n{\"proposed\": \"Analyst who builds reporting\", \"reason\": \"Shorter\"}\nHope it helps.",
			"Analyst who builds reporting", "Shorter", true},
		{"in a code fence", "```json\n{\"proposed\": \"Analyst who builds reporting\"}\n```",
			"Analyst who builds reporting", "", true},
		{"no json", "I am not sure what to write here.", "", "", false},
		{"empty proposal", `{"proposed": "   "}`, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			proposed, reason, ok := ParseReplyWithReason(c.reply)
			if ok != c.ok {
				t.Fatalf("ok = %v, want %v", ok, c.ok)
			}
			if proposed != c.proposed {
				t.Errorf("proposed = %q, want %q", proposed, c.proposed)
			}
			if reason != c.reason {
				t.Errorf("reason = %q, want %q", reason, c.reason)
			}
		})
	}
}

func intelRequest() Request {
	r := promptRequest()
	r.Intel = &Intel{Likes: []string{"Rust", "remote"}, Avoids: []string{"on-site"}, Learning: []string{"Kubernetes"}, Notes: []string{"I want to stay hands-on"}}
	return r
}

func TestBuildPromptTellsTheModelWhatThePersonCaresAbout(t *testing.T) {
	summary := BuildPrompt(Target{Section: "summary", Label: "Summary", Original: "Analyst."}, intelRequest())[1].Content
	for _, want := range []string{"drawn to: Rust, remote", "avoids: on-site", "stay hands-on", "Never add a skill"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary prompt is missing %q:\n%s", want, summary)
		}
	}
	skills := BuildPrompt(Target{Section: "skills", Label: "Skills", Original: "SQL, Python"}, intelRequest())[1].Content
	if !strings.Contains(skills, "learning: Kubernetes") || strings.Contains(skills, "stay hands-on") {
		t.Errorf("the skills line should hear about skills only:\n%s", skills)
	}
	exp := BuildPrompt(Target{Section: "experience", Label: "Analyst", Original: "- Wrote SQL"}, intelRequest())[1].Content
	if strings.Contains(exp, "avoids") {
		t.Errorf("an experience line needs the likes, not the dislikes:\n%s", exp)
	}
	plain := BuildPrompt(Target{Section: "summary", Label: "Summary", Original: "Analyst."}, promptRequest())[1].Content
	if strings.Contains(plain, "drawn to") || strings.Contains(plain, "Never add a skill") {
		t.Errorf("no intel, no intel lines:\n%s", plain)
	}
}

// What was learned about the person must stay on the device: a remote provider never sees it.
func TestRemoteNeverReceivesWhatWasLearned(t *testing.T) {
	s := newOpenAIServer(t, func(w http.ResponseWriter, _ chatRequest, _ int) { reply(w, `{"proposed":"Analyst."}`) })
	r := NewRemote()
	r.Configure(s.URL+"/v1", "m", testKey, "")
	req := intelRequest()
	req.Targets = []Target{{Section: "summary", Label: "Summary", Original: "Analyst."}}
	if _, err := r.Suggest(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(s.requests) == 0 {
		t.Fatal("the provider was never called")
	}
	for _, rec := range s.requests {
		for _, m := range rec.body.Messages {
			for _, secret := range []string{"Rust", "Kubernetes", "on-site", "hands-on", "drawn to"} {
				if strings.Contains(m.Content, secret) {
					t.Fatalf("the remote prompt leaked %q:\n%s", secret, m.Content)
				}
			}
		}
	}
}
