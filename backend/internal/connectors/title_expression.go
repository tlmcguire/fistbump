package connectors

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

type titleTerm struct {
	text    string
	exclude bool
}

var titleTermPattern = regexp.MustCompile(`^-?(?:"[^"]+"|[^"\s]+)(?:\s+|$)`)

func titleWords(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), " ")
}

func parseTitleExpression(expression string) ([][]titleTerm, error) {
	rest := strings.TrimSpace(expression)
	if rest == "" {
		return nil, nil
	}
	if len(rest) > 300 {
		return nil, errors.New("advanced title query must be 300 characters or fewer")
	}
	invalid := errors.New("use words or quoted phrases, separate alternatives with OR, and put - before exclusions")
	groups := [][]titleTerm{{}}
	hasPositive := false
	for rest != "" {
		token := titleTermPattern.FindString(rest)
		if token == "" {
			return nil, invalid
		}
		rest = strings.TrimSpace(rest[len(token):])
		raw := strings.TrimSpace(token)
		if raw == "OR" {
			if !hasPositive || rest == "" {
				return nil, invalid
			}
			groups = append(groups, nil)
			hasPositive = false
			continue
		}
		exclude := strings.HasPrefix(raw, "-")
		term := titleWords(strings.TrimPrefix(raw, "-"))
		if term == "" {
			return nil, invalid
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], titleTerm{term, exclude})
		hasPositive = hasPositive || !exclude
	}
	if !hasPositive {
		return nil, invalid
	}
	return groups, nil
}

func (q *Query) PrepareTitleExpression() {
	q.titleGroups, _ = parseTitleExpression(q.TitleExpression)
}

func (q Query) TitleMatches(title string) bool {
	groups := q.titleGroups
	if groups == nil {
		if strings.TrimSpace(q.TitleExpression) == "" {
			return true
		}
		var err error
		groups, err = parseTitleExpression(q.TitleExpression)
		if err != nil {
			return false
		}
	}
	words := " " + titleWords(title) + " "
	for _, group := range groups {
		match := true
		for _, term := range group {
			if strings.Contains(words, " "+term.text+" ") == term.exclude {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
