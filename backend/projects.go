package main

import "slices"

type project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Status      string `json:"status"`
}

type service struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Contact     string `json:"contact"`
	Status      string `json:"status"`
}

type projectOption struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type serviceOption struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
}

func projectOptions(s *state) []projectOption {
	options := make([]projectOption, 0, len(s.Projects))
	for _, p := range s.Projects {
		options = append(options, projectOption{p.ID, p.Name, p.Status})
	}
	return options
}

func serviceOptions(s *state) []serviceOption {
	options := make([]serviceOption, 0, len(s.Services))
	for _, v := range s.Services {
		options = append(options, serviceOption{v.ID, v.ProjectID, v.Name, v.Status})
	}
	return options
}

// Nested collections are subject to the same built-in menu and grant checks
// as direct requests, even when a legacy custom menu shares a permission key.
func projectList(s *state, a *access) any {
	result := map[string]any{
		"services": []service{}, "entries": []entry{}, "options": map[string][]entryOption{},
	}
	if requireResourceKey(s, a, "projects", "read") == nil {
		result["projects"] = resourceSlice(s.Projects)
	} else {
		result["projects"] = projectOptions(s)
	}
	if requireResourceKey(s, a, "services", "read") == nil {
		result["services"] = resourceSlice(s.Services)
	}
	if requireResourceKey(s, a, "entries", "read") == nil {
		result["entries"], result["options"] = resourceSlice(s.Entries), entryOptions(s)
	}
	return result
}

func selectedProject(s *state, id string, unchanged bool) (project, error) {
	index := slices.IndexFunc(s.Projects, func(p project) bool { return p.ID == id })
	if index < 0 || !unchanged && s.Projects[index].Status != "enabled" {
		return project{}, invalidResource("请选择已启用的项目")
	}
	return s.Projects[index], nil
}

func (m resourceMutation) project(old project) (project, error) {
	next := old
	if err := validateEntryInput(m.input); err != nil {
		return next, err
	}
	var err error
	next.Status, err = m.mutationStatus(old.Status)
	if err != nil || m.operation == "toggle" {
		return next, err
	}
	if m.operation == "create" {
		next.ID = newID()
	}
	f := resourceForm{input: m.input}
	next.Name = f.text("name", old.Name, "项目名称", 64, true)
	next.Code = f.code("code", old.Code, "项目标识")
	next.Owner = f.text("owner", old.Owner, "项目负责人", 96, false)
	next.Description = f.text("description", old.Description, "描述", 255, false)
	if f.err != nil {
		return next, f.err
	}
	if m.operation == "update" && next.Code != old.Code {
		return next, invalidResource("已创建的项目标识不能修改")
	}
	if err := uniqueResourceValue(m.state.Projects, next, "项目名称", func(p project) string { return p.Name }); err != nil {
		return next, err
	}
	if err := uniqueResourceValue(m.state.Projects, next, "项目标识", func(p project) string { return p.Code }); err != nil {
		return next, err
	}
	if m.operation == "update" && next.Name != old.Name {
		for i := range m.state.Entries {
			if m.state.Entries[i].ProjectID == next.ID {
				m.state.Entries[i].Project = next.Name
			}
		}
	}
	return next, nil
}

func (m resourceMutation) service(old service) (service, error) {
	next := old
	if err := validateEntryInput(m.input); err != nil {
		return next, err
	}
	var err error
	next.Status, err = m.mutationStatus(old.Status)
	if err != nil || m.operation == "toggle" {
		return next, err
	}
	if m.operation == "create" {
		next.ID = newID()
	}
	f := resourceForm{input: m.input}
	next.ProjectID = f.text("projectId", old.ProjectID, "所属项目", 128, true)
	next.Name = f.text("name", old.Name, "服务名称", 96, true)
	next.Code = f.code("code", old.Code, "服务标识")
	next.Owner = f.text("owner", old.Owner, "服务负责人", 96, false)
	next.Contact = f.text("contact", old.Contact, "联系方式", 128, false)
	next.Description = f.text("description", old.Description, "描述", 255, false)
	if f.err != nil {
		return next, f.err
	}
	if m.operation == "update" && (next.Code != old.Code || next.ProjectID != old.ProjectID) {
		return next, invalidResource("已创建的服务不能修改所属项目或服务标识")
	}
	if _, err := selectedProject(m.state, next.ProjectID, old.ProjectID == next.ProjectID); err != nil {
		return next, err
	}
	for _, other := range m.state.Services {
		if other.ID == next.ID || other.ProjectID != next.ProjectID {
			continue
		}
		if other.Name == next.Name {
			return next, resourceConflict("该项目下的服务名称已存在")
		}
		if other.Code == next.Code {
			return next, resourceConflict("该项目下的服务标识已存在")
		}
	}
	if m.operation == "update" && next.Name != old.Name {
		for i := range m.state.Entries {
			if m.state.Entries[i].ServiceID == next.ID {
				m.state.Entries[i].Service = next.Name
			}
		}
	}
	return next, nil
}
