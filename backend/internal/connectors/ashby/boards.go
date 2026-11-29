package ashby

import (
	"sort"
	"strings"
)

type Board struct {
	Token   string `json:"token"`
	Company string `json:"company"`
}

type Category struct {
	ID     string  `json:"id"`
	Parent *string `json:"parent,omitempty"`
	Boards []Board `json:"boards"`
}

func ptr(s string) *string { return &s }

var catalog = []Category{
	{
		ID: "ai_ml", Parent: ptr("technical"),
		Boards: []Board{
			{"openai", "OpenAI"}, {"cohere", "Cohere"}, {"perplexity", "Perplexity"},
			{"elevenlabs", "ElevenLabs"}, {"harvey", "Harvey"}, {"sierra", "Sierra"},
			{"cognition", "Cognition"}, {"cursor", "Cursor"}, {"poolside", "Poolside"},
			{"character", "Character.AI"}, {"runway", "Runway"},
			{"pika", "Pika"},
			{"deepgram", "Deepgram"}, {"pinecone", "Pinecone"}, {"langchain", "LangChain"},
			{"llamaindex", "LlamaIndex"}, {"baseten", "Baseten"}, {"modal", "Modal"},
			{"fireworks", "Fireworks AI"},
			{"writer", "Writer"}, {"synthesia", "Synthesia"},
			{"decagon", "Decagon"}, {"cartesia", "Cartesia"}, {"suno", "Suno"},
		},
	},
	{
		ID: "developer_tools", Parent: ptr("technical"),
		Boards: []Board{
			{"linear", "Linear"}, {"vercel", "Vercel"}, {"supabase", "Supabase"},
			{"replit", "Replit"}, {"raycast", "Raycast"}, {"posthog", "PostHog"},
			{"resend", "Resend"}, {"railway", "Railway"}, {"render", "Render"},
			{"clerk", "Clerk"}, {"workos", "WorkOS"}, {"stytch", "Stytch"},
			{"mintlify", "Mintlify"},
			{"graphite", "Graphite"}, {"coder", "Coder"}, {"warp", "Warp"},
			{"zed", "Zed"}, {"inngest", "Inngest"},
			{"temporal", "Temporal"},
			{"e2b", "E2B"}, {"sentry", "Sentry"},
		},
	},
	{
		ID: "cloud_devops", Parent: ptr("technical"),
		Boards: []Board{
			{"depot", "Depot"},
		},
	},
	{
		ID: "design_creative", Parent: ptr("technical"),
		Boards: []Board{

			{"gamma", "Gamma"}, {"krea", "Krea"},
		},
	},
	{
		ID: "data_infrastructure", Parent: ptr("technical"),
		Boards: []Board{
			{"motherduck", "MotherDuck"}, {"clickhouse", "ClickHouse"},
			{"hex", "Hex"}, {"hightouch", "Hightouch"},
			{"airbyte", "Airbyte"}, {"prefect", "Prefect"},
			{"neon", "Neon"},
			{"weaviate", "Weaviate"},
		},
	},
	{
		ID: "enterprise_software", Parent: ptr("technical"),
		Boards: []Board{
			{"notion", "Notion"}, {"vanta", "Vanta"}, {"deel", "Deel"},
			{"ashby", "Ashby"}, {"attio", "Attio"},
			{"zapier", "Zapier"},
			{"plain", "Plain"},
			{"pylon", "Pylon"}, {"unify", "Unify"},
		},
	},
	{
		ID: "finance",
		Boards: []Board{
			{"ramp", "Ramp"}, {"mercury", "Mercury"},
			{"column", "Column"},
			{"sardine", "Sardine"}, {"persona", "Persona"},
			{"parafin", "Parafin"},
			{"kalshi", "Kalshi"}, {"polymarket", "Polymarket"},
		},
	},
	{
		ID: "accounting_compliance",
		Boards: []Board{
			{"numeral", "Numeral"}, {"anrok", "Anrok"}, {"campfire", "Campfire"},
			{"rillet", "Rillet"}, {"drata", "Drata"},
		},
	},
	{
		ID: "cybersecurity",
		Boards: []Board{
			{"semgrep", "Semgrep"}, {"1password", "1Password"},
			{"socket", "Socket"},
		},
	},
	{
		ID: "medical",
		Boards: []Board{
			{"abridge", "Abridge"}, {"nabla", "Nabla"},
			{"openevidence", "OpenEvidence"}, {"candidhealth", "Candid Health"},
			{"summerhealth", "Summer Health"}, {"solace", "Solace Health"},
		},
	},
	{
		ID: "pharma_biotech",
		Boards: []Board{
			{"latch", "LatchBio"},
		},
	},
	{
		ID: "energy_climate",
		Boards: []Board{
			{"watershed", "Watershed"}, {"crusoe", "Crusoe"},
			{"span", "SPAN"},
		},
	},
	{
		ID: "robotics", Parent: ptr("technical"),
		Boards: []Board{
			{"figure", "Figure AI"}, {"1x", "1X Technologies"}, {"physicalintelligence", "Physical Intelligence"},
		},
	},
	{
		ID: "aerospace_defense",
		Boards: []Board{
			{"saronic", "Saronic"},
		},
	},
	{
		ID:     "space",
		Boards: []Board{},
	},
	{
		ID:     "legal_tech",
		Boards: []Board{},
	},
	{
		ID: "consumer_internet", Parent: ptr("technical"),
		Boards: []Board{
			{"substack", "Substack"},
			{"partiful", "Partiful"},
		},
	},
	{
		ID: "sports_fitness",
		Boards: []Board{
			{"strava", "Strava"},
		},
	},
	{
		ID: "crypto_web3",
		Boards: []Board{
			{"phantom", "Phantom"}, {"paradigm", "Paradigm"},
			{"uniswap", "Uniswap Labs"},
			{"mystenlabs", "Mysten Labs"},
		},
	},
	{
		ID: "hr_workforce",
		Boards: []Board{
			{"oyster", "Oyster"},
			{"metaview", "Metaview"}, {"pave", "Pave"},
		},
	},
	{
		ID: "supply_chain",
		Boards: []Board{
			{"zip", "Zip"}, {"altana", "Altana"},
		},
	},
	{
		ID:     "construction_infrastructure",
		Boards: []Board{},
	},
	{
		ID: "real_estate",
		Boards: []Board{
			{"flex", "Flex"},
		},
	},
	{
		ID:     "insurance",
		Boards: []Board{},
	},
	{
		ID:     "consumer_brands",
		Boards: []Board{},
	},
	{
		ID: "hospitality_events",
		Boards: []Board{
			{"partiful", "Partiful"},
		},
	},
	{
		ID: "embedded_iot", Parent: ptr("technical"),
		Boards: []Board{
			{"span", "SPAN"},
		},
	},
	{
		ID: "productivity_collaboration", Parent: ptr("technical"),
		Boards: []Board{
			{"notion", "Notion"}, {"linear", "Linear"},
			{"raycast", "Raycast"},
			{"attio", "Attio"}, {"zapier", "Zapier"}, {"gamma", "Gamma"},
		},
	},
	{
		ID: "social_creator", Parent: ptr("technical"),
		Boards: []Board{
			{"substack", "Substack"},
			{"partiful", "Partiful"}, {"suno", "Suno"},
			{"krea", "Krea"}, {"runway", "Runway"},
		},
	},
	{
		ID: "customer_experience", Parent: ptr("technical"),
		Boards: []Board{
			{"sierra", "Sierra"}, {"decagon", "Decagon"}, {"plain", "Plain"},
			{"pylon", "Pylon"},
		},
	},
	{
		ID: "payments_banking",
		Boards: []Board{
			{"ramp", "Ramp"}, {"mercury", "Mercury"},
			{"column", "Column"},
			{"parafin", "Parafin"},
		},
	},
	{
		ID: "venture_investing",
		Boards: []Board{
			{"paradigm", "Paradigm"}, {"kalshi", "Kalshi"},
			{"polymarket", "Polymarket"},
		},
	},
	{
		ID: "education",
		Boards: []Board{
			{"replit", "Replit"},
			{"maven", "Maven"},
		},
	},
	{
		ID: "gaming", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "autonomous_vehicles", Parent: ptr("technical"),
		Boards: []Board{
			{"wayve", "Wayve"},
		},
	},
	{
		ID: "retail_ecommerce",
		Boards: []Board{

			{"violet", "Violet"},
		},
	},
	{
		ID: "transportation_logistics",
		Boards: []Board{
			{"altana", "Altana"},
			{"terminal", "Terminal Industries"},
		},
	},
	{
		ID: "media_entertainment",
		Boards: []Board{
			{"substack", "Substack"}, {"suno", "Suno"},
			{"runway", "Runway"}, {"pika", "Pika"},
			{"elevenlabs", "ElevenLabs"},
			{"opusclip", "OpusClip"},
			{"krea", "Krea"}, {"ideogram", "Ideogram"}, {"midjourney", "Midjourney"},
		},
	},
	{
		ID: "marketing_advertising",
		Boards: []Board{
			{"unify", "Unify"},

			{"vector", "Vector"}, {"mutiny", "Mutiny"},
			{"pencil", "Pencil"},
		},
	},
	{
		ID: "food_agriculture",
		Boards: []Board{

			{"owner", "Owner.com"},
			{"snackpass", "Snackpass"}, {"sunday", "sunday"},
		},
	},
	{
		ID: "travel_hospitality",
		Boards: []Board{

			{"duffel", "Duffel"},
		},
	},
	{
		ID: "fashion_beauty",
		Boards: []Board{
			{"daydream", "Daydream"}, {"photoroom", "Photoroom"},
		},
	},
	{
		ID: "semiconductors_hardware",
		Boards: []Board{
			{"etched", "Etched"}, {"matx", "MatX"},
			{"extropic", "Extropic"}, {"normalcomputing", "Normal Computing"}, {"rain", "Rain AI"},
		},
	},
	{
		ID: "manufacturing",
		Boards: []Board{

			{"atomic", "Atomic Industries"},

			{"standardbots", "Standard Bots"},
		},
	},
	{
		ID: "labs",
		Boards: []Board{

			{"latch", "LatchBio"},
			{"futurehouse", "FutureHouse"},

			{"cuspai", "CuspAI"}, {"boltz", "Boltz"},
		},
	},
	{
		ID: "quantum_computing",
		Boards: []Board{

			{"sandboxaq", "SandboxAQ"},
		},
	},
	{
		ID: "nonprofit",
		Boards: []Board{
			{"redwoodresearch", "Redwood Research"},
		},
	},
	{
		ID: "government_civic",
		Boards: []Board{

			{"flock", "Flock Safety"}, {"skydio", "Skydio"},
			{"opengov", "OpenGov"},
		},
	},
	{
		ID: "telecom",
		Boards: []Board{
			{"livekit", "LiveKit"}, {"vapi", "Vapi"},
			{"bland", "Bland AI"},
			{"quo", "Quo"},
		},
	},
	{
		ID: "automotive",
		Boards: []Board{
			{"wayve", "Wayve"},
			{"slate", "Slate Auto"},
			{"scout", "Scout Motors"}, {"tekion", "Tekion"},
		},
	},
	{
		ID: "consulting_services",
		Boards: []Board{
			{"distyl", "Distyl AI"}, {"cinder", "Cinder"},
			{"mercor", "Mercor"}, {"turing", "Turing"},
		},
	},
	{
		ID: "data_analytics_bi", Parent: ptr("technical"),
		Boards: []Board{
			{"hex", "Hex"}, {"motherduck", "MotherDuck"}, {"clickhouse", "ClickHouse"},
			{"omni", "Omni"},
			{"lightdash", "Lightdash"},
			{"posthog", "PostHog"},
		},
	},
	{
		ID: "ecommerce_enablement", Parent: ptr("technical"),
		Boards: []Board{

			{"violet", "Violet"},
		},
	},
	{
		ID: "marketplace_gig", Parent: ptr("technical"),
		Boards: []Board{
			{"mercor", "Mercor"},
			{"contra", "Contra"}, {"braintrust", "Braintrust"}, {"paraform", "Paraform"},
			{"partiful", "Partiful"},
		},
	},
	{
		ID: "pet_veterinary",
		Boards: []Board{

			{"smalls", "Smalls"},
		},
	},
	{
		ID: "architecture_civil",
		Boards: []Board{

			{"gendo", "Gendo"},
		},
	},
	{
		ID: "aviation_maritime",
		Boards: []Board{
			{"saronic", "Saronic"},
			{"boom", "Boom Supersonic"}, {"regent", "Regent"},

			{"reliable-robotics", "Reliable Robotics"},
		},
	},
}

// BoardsFor returns the de-duplicated Ashby boards for the given category IDs.
func BoardsFor(ids []string) []Board {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	seen := map[string]bool{}
	var out []Board
	for _, c := range catalog {
		in := want[c.ID] || (c.Parent != nil && want[*c.Parent])
		if !in {
			continue
		}
		for _, b := range c.Boards {
			key := strings.ToLower(b.Token)
			if !seen[key] {
				seen[key] = true
				out = append(out, b)
			}
		}
	}
	return out
}

// BoardCount returns the unique Ashby board count for a category ID.
func BoardCount(id string) int { return len(BoardsFor([]string{id})) }

// Tokens returns every curated Ashby board token, sorted.
func Tokens() []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range catalog {
		for _, b := range c.Boards {
			key := strings.ToLower(b.Token)
			if !seen[key] {
				seen[key] = true
				out = append(out, b.Token)
			}
		}
	}
	sort.Strings(out)
	return out
}

func lookup(token string) (Board, bool) {
	for _, c := range catalog {
		for _, b := range c.Boards {
			if strings.EqualFold(b.Token, token) {
				return b, true
			}
		}
	}
	return Board{}, false
}

// CompanyFor returns the curated company name for a token, or "".
func CompanyFor(token string) string {
	b, _ := lookup(token)
	return b.Company
}

// CompanyNames returns every curated Ashby company name, sorted and deduplicated.
func CompanyNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, c := range catalog {
		for _, b := range c.Boards {
			if !seen[b.Company] {
				seen[b.Company] = true
				names = append(names, b.Company)
			}
		}
	}
	sort.Strings(names)
	return names
}
