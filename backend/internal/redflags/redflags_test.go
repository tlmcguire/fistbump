package redflags

import (
	"strings"
	"testing"
)

func codes(flags []Flag) string {
	var out []string
	for _, f := range flags {
		out = append(out, f.Code)
	}
	return strings.Join(out, ",")
}

func TestScamSigns(t *testing.T) {
	cases := []struct {
		name string
		p    Posting
		want string
	}{
		{"training fee", Posting{Text: "Great remote role! A one-time training fee of $85 is due before your first shift."}, "upfront_payment"},
		{"must pay", Posting{Text: "Before starting, candidates must pay for the onboarding materials."}, "upfront_payment"},
		{"check deposit", Posting{Text: "We will mail you a check. Deposit the check and send back the remaining funds to our vendor."}, "upfront_payment"},
		{"gift cards", Posting{Text: "Your first task: buy three gift cards for the office manager."}, "upfront_payment"},
		{"ssn early", Posting{Text: "To apply, reply with your full name, SSN and a photo of your driver's license."}, "sensitive_info"},
		{"bank details", Posting{Text: "Send your bank account details so we can set up your account today."}, "sensitive_info"},
		{"telegram interview", Posting{Text: "Interviews are held via Telegram with our HR manager."}, "chat_interview"},
		{"whatsapp handle", Posting{Text: "Questions? WhatsApp number: +1 555 0100"}, "chat_interview"},
		{"no interview", Posting{Text: "Start today, no interview required, paid weekly."}, "no_interview"},
		{"pay bait", Posting{Text: "Work from home and earn up to $45/hr on your own schedule."}, "pay_bait"},
		{"free mail", Posting{CompanyName: "Global Logistics LLC", Text: "Send your resume to globallogistics.hr@gmail.com today."}, "free_mail"},
	}
	for _, tc := range cases {
		got := Check(tc.p)
		if codes(got) != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, codes(got), tc.want)
			continue
		}
		if !HasScam(got) || got[0].Quote == "" || got[0].Label == "" {
			t.Errorf("%s: flag incomplete: %+v", tc.name, got[0])
		}
	}
}

func TestAITrainingGig(t *testing.T) {
	got := Check(Posting{Title: "AI Trainer - Writing (Remote, Flexible)", Text: "Help improve our models by writing and grading responses."})
	if codes(got) != "ai_training" || HasScam(got) || got[0].Kind != KindGig {
		t.Fatalf("title gig: %+v", got)
	}
	got = Check(Posting{Title: "Content Evaluator", Text: "You will rate AI-generated responses, some of which may contain sexually explicit content or graphic material. Earn up to $40 per hour."})
	if codes(got) != "pay_bait,ai_training,disturbing_content" {
		t.Fatalf("rating gig with bait: %q", codes(got))
	}
}

// Ordinary postings, including the paperwork every US job mentions, raise nothing.
func TestOrdinaryPostingsStayClean(t *testing.T) {
	clean := []Posting{
		{Title: "Senior Backend Engineer", Text: "We build payments infrastructure in Go. You will design APIs and review code. Salary $160,000 - $190,000."},
		{Title: "Accountant", Text: "This employer participates in E-Verify and will provide the Social Security Administration with information from each new employee's I-9."},
		{Title: "HR Generalist", Text: "After an offer is accepted, you'll provide bank account details for direct deposit during onboarding."},
		{Title: "Recruiter", Text: "We will never ask you to pay a fee or share your bank details during the hiring process."},
		{Title: "Field Nurse", Text: "We cover the $200 certification fee and pay for your background check."},
		{Title: "DSP Engineer", Text: "Experience with signal processing and RF interviews of hardware. Contact us via the careers portal."},
		{Title: "ML Engineer", Text: "Train large-scale recommendation models and evaluate ranking quality. Pay range $180k-$220k.", PayMin: 180000},
		{Title: "Sales Associate", Text: "Earn up to $25/hr with commission; base pay $18/hr.", PayMin: 37000},
		{Title: "Trust & Safety Analyst", Text: "Review graphic content reported by users and enforce policy."},
		{Title: "Product Designer", CompanyName: "Google", ListingURL: "https://careers.google.com/jobs/1", Text: "Questions: designjobs@gmail.com"},
	}
	for _, p := range clean {
		if got := Check(p); len(got) != 0 {
			t.Errorf("%q raised %q: %+v", p.Title, codes(got), got)
		}
	}
}

func TestQuotesAreShortAndValidUTF8(t *testing.T) {
	long := strings.Repeat("Ünïcödé wörds hère ", 20) + "a training fee of $50 is required " + strings.Repeat("ünd möre ", 30)
	got := Check(Posting{Text: long})
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	q := got[0].Quote
	if len([]rune(q)) > 91 || !strings.Contains(q, "training fee") || strings.ContainsRune(q, '\uFFFD') {
		t.Fatalf("quote %q", q)
	}
}
