package domain

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCloneIsolatesPendingChanges(t *testing.T) {
	parent, login := "parent", "previous"
	original := &State{
		Admins:  []Admin{{RoleIDs: []string{"r1"}, LastLoginAt: &login, PasswordDigest: "private-hash"}},
		Roles:   []Role{{PermissionKeys: []string{"projects.read"}}},
		Menus:   []Menu{{ParentID: &parent, Actions: []MenuAction{{Code: "view"}}}},
		Entries: []Entry{{CredentialCiphertext: "private-ciphertext"}},
	}
	next := original.Clone()
	next.Admins[0].RoleIDs[0] = "r2"
	*next.Admins[0].LastLoginAt = "updated"
	next.Roles[0].PermissionKeys[0] = "projects.create"
	*next.Menus[0].ParentID = "other"
	next.Menus[0].Actions[0].Code = "edit"
	if original.Admins[0].RoleIDs[0] != "r1" || login != "previous" || original.Roles[0].PermissionKeys[0] != "projects.read" || parent != "parent" || original.Menus[0].Actions[0].Code != "view" {
		t.Fatal("uncommitted changes reached the original snapshot")
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("private-")) {
		t.Fatal("JSON must not include password hashes or ciphertext")
	}
}
