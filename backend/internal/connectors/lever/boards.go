package lever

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
			{"palantir", "Palantir"},
			{"labelbox", "Labelbox"},
		},
	},
	{
		ID: "data_infrastructure", Parent: ptr("technical"),
		Boards: []Board{

			{"matillion", "Matillion"}, {"tecton", "Tecton"},
		},
	},
	{
		ID: "developer_tools", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "cloud_devops", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "design_creative", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "enterprise_software", Parent: ptr("technical"),
		Boards: []Board{
			{"docusign", "DocuSign"},
			{"outreach", "Outreach"}, {"highspot", "Highspot"},
		},
	},
	{
		ID: "finance",
		Boards: []Board{
			{"wealthfront", "Wealthfront"},

			{"dwolla", "Dwolla"},
		},
	},
	{
		ID:     "accounting_compliance",
		Boards: []Board{},
	},
	{
		ID:     "cybersecurity",
		Boards: []Board{},
	},
	{
		ID: "medical",
		Boards: []Board{
			{"ro", "Ro"},
		},
	},
	{
		ID: "pharma_biotech",
		Boards: []Board{
			{"veeva", "Veeva Systems"},
			{"synthego", "Synthego"},
		},
	},
	{
		ID: "consumer_internet", Parent: ptr("technical"),
		Boards: []Board{
			{"spotify", "Spotify"},
			{"rover", "Rover"},
		},
	},
	{
		ID: "gaming", Parent: ptr("technical"),
		Boards: []Board{
			{"jamcity", "Jam City"},
		},
	},
	{
		ID:     "retail_ecommerce",
		Boards: []Board{},
	},
	{
		ID:     "consumer_brands",
		Boards: []Board{},
	},
	{
		ID:     "transportation_logistics",
		Boards: []Board{},
	},
	{
		ID: "supply_chain",
		Boards: []Board{
			{"coupa", "Coupa"},
		},
	},
	{
		ID: "crypto_web3",
		Boards: []Board{
			{"kraken", "Kraken"},
			{"anchorage", "Anchorage Digital"},
			{"offchainlabs", "Offchain Labs"},
		},
	},
	{
		ID: "energy_climate",
		Boards: []Board{
			{"sila", "Sila Nanotechnologies"},
			{"arcadia", "Arcadia"},
		},
	},
	{
		ID: "autonomous_vehicles", Parent: ptr("technical"),
		Boards: []Board{
			{"zoox", "Zoox"},
		},
	},
	{
		ID:     "legal_tech",
		Boards: []Board{},
	},
	{
		ID:     "education",
		Boards: []Board{},
	},
	{
		ID: "sports_fitness",
		Boards: []Board{
			{"whoop", "WHOOP"},
		},
	},
	{
		ID:     "hospitality_events",
		Boards: []Board{},
	},
	{
		ID: "embedded_iot", Parent: ptr("technical"),
		Boards: []Board{
			{"latch", "Latch"},
		},
	},
	{
		ID: "productivity_collaboration", Parent: ptr("technical"),
		Boards: []Board{
			{"docusign", "DocuSign"},
		},
	},
	{
		ID: "social_creator", Parent: ptr("technical"),
		Boards: []Board{

			{"spotify", "Spotify"},
		},
	},
	{
		ID: "customer_experience", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "payments_banking",
		Boards: []Board{

			{"dwolla", "Dwolla"},
			{"wealthfront", "Wealthfront"},
		},
	},
	{
		ID: "venture_investing",
		Boards: []Board{
			{"angellist", "AngelList"},
		},
	},
	{
		ID: "hr_workforce",
		Boards: []Board{
			{"lever", "Lever"},
		},
	},
	{
		ID: "robotics", Parent: ptr("technical"),
		Boards: []Board{

			{"dexterity", "Dexterity"},
		},
	},
	{
		ID:     "real_estate",
		Boards: []Board{},
	},
	{
		ID:     "insurance",
		Boards: []Board{},
	},
	{
		ID: "media_entertainment",
		Boards: []Board{
			{"spotify", "Spotify"},

			{"theathletic", "The Athletic"}, {"morningbrew", "Morning Brew"},
		},
	},
	{
		ID: "consulting_services",
		Boards: []Board{

			{"pivotal", "Pivotal Labs"},
		},
	},
	{
		ID: "marketing_advertising",
		Boards: []Board{

			{"activecampaign", "ActiveCampaign"},
		},
	},
	{
		ID:     "semiconductors_hardware",
		Boards: []Board{},
	},
	{
		ID: "manufacturing",
		Boards: []Board{
			{"velo3d", "Velo3D"},
			{"protolabs", "Protolabs"},
			{"brightmachines", "Bright Machines"},
		},
	},
	{
		ID: "aerospace_defense",
		Boards: []Board{
			{"shieldai", "Shield AI"}, {"hermeus", "Hermeus"},
		},
	},
	{
		ID:     "space",
		Boards: []Board{},
	},
	{
		ID: "government_civic",
		Boards: []Board{
			{"nava", "Nava PBC"},

			{"fiscalnote", "FiscalNote"},
		},
	},
	{
		ID: "nonprofit",
		Boards: []Board{
			{"signal", "Signal"},

			{"girlswhocode", "Girls Who Code"}, {"charitywater", "charity: water"},
		},
	},
	{
		ID:     "food_agriculture",
		Boards: []Board{},
	},
	{
		ID:     "travel_hospitality",
		Boards: []Board{},
	},
	{
		ID:     "fashion_beauty",
		Boards: []Board{},
	},
	{
		ID:     "telecom",
		Boards: []Board{},
	},
	{
		ID:     "automotive",
		Boards: []Board{},
	},
	{
		ID:     "labs",
		Boards: []Board{},
	},
	{
		ID: "construction_infrastructure",
		Boards: []Board{

			{"houzz", "Houzz"},
			{"doxel", "Doxel"},
		},
	},
	{
		ID: "data_analytics_bi", Parent: ptr("technical"),
		Boards: []Board{},
	},
	{
		ID: "ecommerce_enablement", Parent: ptr("technical"),
		Boards: []Board{

			{"loopreturns", "Loop Returns"},
		},
	},
	{
		ID: "marketplace_gig", Parent: ptr("technical"),
		Boards: []Board{
			{"rover", "Rover"},

			{"toptal", "Toptal"},
		},
	},
	{
		ID: "pet_veterinary",
		Boards: []Board{
			{"rover", "Rover"}, {"fi", "Fi"},
		},
	},
	{
		ID:     "architecture_civil",
		Boards: []Board{},
	},
	{
		ID:     "aviation_maritime",
		Boards: []Board{},
	},
}

// BoardsFor returns the de-duplicated Lever boards for the given category IDs.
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

// BoardCount returns the unique Lever board count for a category ID.
func BoardCount(id string) int { return len(BoardsFor([]string{id})) }

// Tokens returns every curated Lever board token, sorted.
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

// CompanyNames returns every curated Lever company name, sorted and deduplicated.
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
