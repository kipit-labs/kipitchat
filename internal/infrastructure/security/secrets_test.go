package security

import (
	"bytes"
	"testing"
)

func TestSecrets(t *testing.T) {
	if _, err := NewSecrets(""); err == nil {
		t.Error("an empty key accepted")
	}
	s, err := NewSecrets("hoster's secret")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.Seal([]byte("JBSWY3DPEHPK3PXP"))
	b, _ := s.Seal([]byte("JBSWY3DPEHPK3PXP"))
	if bytes.Equal(a, b) || bytes.Contains(a, []byte("JBSWY3DPEHPK3PXP")) {
		t.Errorf("sealed = %x, %x", a, b)
	}
	if got, err := s.Open(a); err != nil || string(got) != "JBSWY3DPEHPK3PXP" {
		t.Errorf("opened = %q, %v", got, err)
	}
	other, _ := NewSecrets("another key")
	for name, sealed := range map[string][]byte{"another key's": mustSeal(t, other), "short": {1, 2}, "tampered": append(a[:len(a)-1:len(a)-1], a[len(a)-1]^1)} {
		if _, err := s.Open(sealed); err == nil {
			t.Errorf("%s opened", name)
		}
	}
}

func mustSeal(t *testing.T, s *Secrets) []byte {
	t.Helper()
	b, err := s.Seal([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
