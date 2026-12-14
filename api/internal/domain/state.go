package domain

import (
	"errors"
	"slices"
	"time"
)

type State struct {
	Admins          []Admin          `json:"admins"`
	Roles           []Role           `json:"roles"`
	Modules         []Module         `json:"modules"`
	Menus           []Menu           `json:"menus"`
	Audit           []AuditEntry     `json:"audit"`
	Dictionaries    []Dictionary     `json:"dictionaries"`
	DictionaryItems []DictionaryItem `json:"dictionaryItems"`
	Entries         []Entry          `json:"entries"`
	Projects        []Project        `json:"projects"`
	Services        []Service        `json:"services"`
}

// ErrConflict signals that a newer snapshot was committed by another writer.
var ErrConflict = errors.New("state revision changed")

func StoredTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// Clone returns a detached snapshot for one atomic update.
func (s *State) Clone() *State {
	next := &State{
		Admins: slices.Clone(s.Admins), Roles: slices.Clone(s.Roles),
		Modules: slices.Clone(s.Modules), Menus: slices.Clone(s.Menus), Audit: slices.Clone(s.Audit),
		Dictionaries: slices.Clone(s.Dictionaries), DictionaryItems: slices.Clone(s.DictionaryItems),
		Entries: slices.Clone(s.Entries), Projects: slices.Clone(s.Projects), Services: slices.Clone(s.Services),
	}
	for i := range next.Admins {
		next.Admins[i].RoleIDs = slices.Clone(next.Admins[i].RoleIDs)
		next.Admins[i].LastLoginAt = cloneStringPointer(next.Admins[i].LastLoginAt)
	}
	for i := range next.Roles {
		next.Roles[i].PermissionKeys = slices.Clone(next.Roles[i].PermissionKeys)
	}
	for i := range next.Menus {
		next.Menus[i].Actions = slices.Clone(next.Menus[i].Actions)
		next.Menus[i].ParentID = cloneStringPointer(next.Menus[i].ParentID)
	}
	return next
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
