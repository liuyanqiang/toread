package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

type store struct {
	data *domain.State
	save func(*domain.State) error
}

func (s *store) Snapshot(context.Context) (*domain.State, error) {
	return s.data, nil
}

func (s *store) Transact(update func(*domain.State) error) error {
	next := s.data.Clone()
	if err := update(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

// Only the test binary can open or write these temporary JSON fixtures.
func saveFixture(path string, data *domain.State) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

func openTestStore(path string) (*store, error) {
	raw, err := os.ReadFile(path)
	var data *domain.State
	switch {
	case errors.Is(err, os.ErrNotExist):
		data, err = service.SeedState(security.NewToken())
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
			service.InstallDirectory(data)
		}
		service.InstallProjects(data)
	}
	if err := saveFixture(path, data); err != nil {
		return nil, err
	}
	return &store{data: data, save: func(next *domain.State) error { return saveFixture(path, next) }}, nil
}
