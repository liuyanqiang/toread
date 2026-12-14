package service

import (
	"cmp"
	"slices"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

type dictionaryView struct {
	domain.Dictionary
	Protected bool                    `json:"protected"`
	Items     []domain.DictionaryItem `json:"items"`
}

type dictionaryOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func compareDictionaryItems(left, right domain.DictionaryItem) int {
	return cmp.Compare(left.Sort, right.Sort)
}

func listDictionaries(s *domain.State) []dictionaryView {
	byDictionary := make(map[string][]domain.DictionaryItem, len(s.Dictionaries))
	for _, item := range s.DictionaryItems {
		byDictionary[item.DictionaryID] = append(byDictionary[item.DictionaryID], item)
	}
	result := make([]dictionaryView, 0, len(s.Dictionaries))
	for _, d := range s.Dictionaries {
		items := resourceSlice(byDictionary[d.ID])
		slices.SortStableFunc(items, compareDictionaryItems)
		result = append(result, dictionaryView{Dictionary: d, Protected: isEntryDictionary(d.Code), Items: items})
	}
	slices.SortStableFunc(result, func(left, right dictionaryView) int {
		return cmp.Compare(left.Sort, right.Sort)
	})
	return result
}

func DictionaryOptions(s *domain.State, code string) ([]dictionaryOption, error) {
	index := slices.IndexFunc(s.Dictionaries, func(d domain.Dictionary) bool { return d.Code == code })
	if index < 0 {
		return nil, &Error{Kind: NotFound, Message: "字典类型不存在"}
	}
	d := s.Dictionaries[index]
	if d.Status != "enabled" {
		return []dictionaryOption{}, nil
	}
	var items []domain.DictionaryItem
	for _, item := range s.DictionaryItems {
		if item.DictionaryID == d.ID && item.Status == "enabled" {
			items = append(items, item)
		}
	}
	slices.SortStableFunc(items, compareDictionaryItems)
	options := make([]dictionaryOption, 0, len(items))
	for _, item := range items {
		options = append(options, dictionaryOption{Label: item.Name, Value: item.Value})
	}
	return options, nil
}

func (m resourceMutation) dictionary(old domain.Dictionary) (domain.Dictionary, error) {
	next := old
	var err error
	next.Status, err = m.mutationStatus(old.Status)
	if err != nil || m.operation == "toggle" {
		return next, err
	}
	if m.operation == "create" {
		next.ID, next.Sort = newID(), 100
	}
	f := resourceForm{input: m.input}
	next.Name = f.text("name", next.Name, "字典名称", 64, true)
	next.Code = f.code("code", next.Code, "字典编码")
	next.Description = f.text("description", next.Description, "描述", 255, false)
	next.Sort = f.sort(next.Sort)
	if f.err != nil {
		return next, f.err
	}
	if m.operation == "update" && old.Code != next.Code {
		return next, invalidResource("已创建的字典编码不能修改")
	}
	return next, uniqueResourceValue(m.state.Dictionaries, next, "字典编码", func(d domain.Dictionary) string { return d.Code })
}

func (m resourceMutation) dictionaryItem(old domain.DictionaryItem) (domain.DictionaryItem, error) {
	next := old
	var err error
	next.Status, err = m.mutationStatus(old.Status)
	if err != nil || m.operation == "toggle" {
		return next, err
	}
	if m.operation == "create" {
		next.ID, next.Sort = newID(), 100
	}
	f := resourceForm{input: m.input}
	next.DictionaryID = f.text("dictionaryId", next.DictionaryID, "所属字典", 64, true)
	next.Name = f.text("name", next.Name, "字典项名称", 64, true)
	next.Value = f.text("value", next.Value, "字典项值", 128, true)
	next.Description = f.text("description", next.Description, "描述", 255, false)
	next.Sort = f.sort(next.Sort)
	if f.err != nil {
		return next, f.err
	}
	if m.operation == "update" && (old.DictionaryID != next.DictionaryID || old.Value != next.Value) {
		return next, invalidResource("已创建的字典项不能修改所属字典或字典项值")
	}
	if !slices.ContainsFunc(m.state.Dictionaries, func(d domain.Dictionary) bool { return d.ID == next.DictionaryID }) {
		return next, invalidResource("所属字典不存在")
	}
	if slices.ContainsFunc(m.state.DictionaryItems, func(other domain.DictionaryItem) bool {
		return other.ID != next.ID && other.DictionaryID == next.DictionaryID && other.Value == next.Value
	}) {
		return next, resourceConflict("该字典类型下的字典项值已存在")
	}
	return next, nil
}
