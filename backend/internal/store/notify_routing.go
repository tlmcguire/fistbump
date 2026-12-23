package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// Item 81: notification routing rules. The setting `notifications.routing` is one JSON document:
//
//	{"digest_at":"09:00","kinds":{"new-matches":{"mode":"digest","sound":false}}}
//
// Only kinds the person changed are stored; "" (the default) means every kind is immediate with no sound,
// which is how notifications behaved before routing existed. Kind names are data, not a closed list, so a new
// event kind needs no change here; the renderer ignores kinds it does not know.
const (
	maxRoutingBytes = 4096
	maxRoutingKinds = 40
)

var (
	routingModes    = map[string]bool{"immediate": true, "digest": true, "off": true}
	routingKindRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	routingDigestRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

type routingRule struct {
	Mode  string `json:"mode"`
	Sound bool   `json:"sound"`
}

type routingDoc struct {
	DigestAt string                 `json:"digest_at"`
	Kinds    map[string]routingRule `json:"kinds"`
}

// validateNotificationRouting vets the stored text. It rejects unknown fields, oversized documents,
// kind names that are not short slugs, modes outside immediate/digest/off and a malformed digest time.
func validateNotificationRouting(text string) error {
	if text == "" {
		return nil
	}
	if len(text) > maxRoutingBytes {
		return fmt.Errorf("must be at most %d bytes", maxRoutingBytes)
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	var doc routingDoc
	if err := dec.Decode(&doc); err != nil {
		return errors.New("must be a JSON object with digest_at and kinds")
	}
	if dec.More() {
		return errors.New("must hold a single JSON object")
	}
	if doc.DigestAt != "" && !routingDigestRe.MatchString(doc.DigestAt) {
		return errors.New("digest_at must be a time as HH:MM")
	}
	if len(doc.Kinds) > maxRoutingKinds {
		return fmt.Errorf("may name at most %d kinds", maxRoutingKinds)
	}
	for kind, rule := range doc.Kinds {
		if !routingKindRe.MatchString(kind) {
			return fmt.Errorf("kind %q is not a short lowercase name", kind)
		}
		if !routingModes[rule.Mode] {
			return fmt.Errorf("kind %q mode must be immediate, digest or off", kind)
		}
	}
	return nil
}
