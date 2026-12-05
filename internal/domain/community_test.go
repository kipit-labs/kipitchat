package domain

import "testing"

func TestCan(t *testing.T) {
	actions := []Action{EditCommunity, DeleteCommunity, ManageChannels, ManageInvites, ManageMembers, DeleteMessages, MentionEveryone}
	for role, want := range map[Role][]bool{
		RoleOwner:  {true, true, true, true, true, true, true},
		RoleAdmin:  {true, false, true, true, true, true, true},
		RoleMember: {false, false, false, false, false, false, false},
		"":         {false, false, false, false, false, false, false},
		"root":     {false, false, false, false, false, false, false},
	} {
		for i, a := range actions {
			if got := Can(Member{Role: role}, a); got != want[i] {
				t.Errorf("Can(%q, %d) = %v, want %v", role, a, got, want[i])
			}
		}
	}
}

func TestOutranksAndMayGrant(t *testing.T) {
	roles := []Role{RoleOwner, RoleAdmin, RoleMember}
	// outranks[i][j]: roles[i] over roles[j].
	outranks := [][]bool{{false, true, true}, {false, false, true}, {false, false, false}}
	// grant[i][j]: roles[i] may give roles[j].
	grant := [][]bool{{true, true, true}, {false, true, true}, {false, false, true}}
	for i, a := range roles {
		for j, b := range roles {
			if got := Outranks(a, b); got != outranks[i][j] {
				t.Errorf("Outranks(%s, %s) = %v", a, b, got)
			}
			if got := MayGrant(a, b); got != grant[i][j] {
				t.Errorf("MayGrant(%s, %s) = %v", a, b, got)
			}
		}
		if MayGrant(a, "root") || MayGrant(a, "") {
			t.Errorf("%s may grant a role that doesn't exist", a)
		}
	}
	if !Role("admin").Valid() || Role("root").Valid() {
		t.Error("Valid")
	}
}
