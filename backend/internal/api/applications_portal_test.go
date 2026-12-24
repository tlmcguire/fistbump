package api

import "testing"

func TestPortalURL(t *testing.T) {
	for _, ok := range []string{"https://jobs.example.com/apply/1", " http://example.com "} {
		if got, err := portalURL(&ok); err != nil || got == nil {
			t.Errorf("portalURL(%q) = %v, %v", ok, got, err)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "example.com", "https://"} {
		if _, err := portalURL(&bad); err == nil {
			t.Errorf("portalURL(%q) was accepted", bad)
		}
	}
	blank := "  "
	if got, err := portalURL(&blank); err != nil || got != nil {
		t.Errorf("blank = %v, %v", got, err)
	}
}
