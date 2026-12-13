package main

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestInitialState(t *testing.T) {
	password := newToken()
	s, err := seedState(password)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Admins) != 1 || s.Admins[0].Username != "admin" || !checkPassword(password, s.Admins[0].PasswordDigest) {
		t.Fatal("expected only admin with the configured initial password")
	}
	if len(s.Roles) != 1 || s.Roles[0].ID != ownerRole || len(s.Admins[0].RoleIDs) != 1 || s.Admins[0].RoleIDs[0] != ownerRole {
		t.Fatal("admin should have the only initial role, super administrator")
	}
	if len(s.Projects)+len(s.Services)+len(s.Entries)+len(s.Audit) != 0 {
		t.Fatal("new installations must start without business data or audit records")
	}
}

// The HTTP and legacy-format tests can run without access to a MySQL database.
// Only the test binary can open or write these temporary JSON fixtures.
func saveFixture(path string, data *state) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

func openTestStore(path string) (*store, error) {
	raw, err := os.ReadFile(path)
	var data *state
	switch {
	case errors.Is(err, os.ErrNotExist):
		data, err = seedState(newToken())
		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, err
		}
		if data.Dictionaries == nil && data.DictionaryItems == nil && data.Entries == nil {
			installDirectory(data)
		}
		installProjects(data)
	}
	if err := saveFixture(path, data); err != nil {
		return nil, err
	}
	return &store{data: data, save: func(next *state) error { return saveFixture(path, next) }}, nil
}
