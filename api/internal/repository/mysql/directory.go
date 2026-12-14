package mysql

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func loadDirectory(ctx context.Context, tx *sql.Tx, s *domain.State) error {
	s.Dictionaries, s.DictionaryItems = []domain.Dictionary{}, []domain.DictionaryItem{}
	s.Projects, s.Services, s.Entries = []domain.Project{}, []domain.Service{}, []domain.Entry{}
	if err := queryEach(ctx, tx, `SELECT id,code,name,description,sort_order,status FROM admin_dictionary ORDER BY sort_order,created_at DESC,id`, func(rows *sql.Rows) error {
		var d domain.Dictionary
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.Description, &d.Sort, &d.Status); err != nil {
			return err
		}
		s.Dictionaries = append(s.Dictionaries, d)
		return nil
	}); err != nil {
		return err
	}
	if err := queryEach(ctx, tx, `SELECT id,dictionary_id,name,item_value,description,sort_order,status FROM admin_dictionary_item ORDER BY sort_order,created_at DESC,id`, func(rows *sql.Rows) error {
		var it domain.DictionaryItem
		if err := rows.Scan(&it.ID, &it.DictionaryID, &it.Name, &it.Value, &it.Description, &it.Sort, &it.Status); err != nil {
			return err
		}
		s.DictionaryItems = append(s.DictionaryItems, it)
		return nil
	}); err != nil {
		return err
	}
	if err := queryEach(ctx, tx, `SELECT id,code,name,description,owner_name,status FROM admin_project ORDER BY created_at DESC,name`, func(rows *sql.Rows) error {
		var p domain.Project
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Description, &p.Owner, &p.Status); err != nil {
			return err
		}
		s.Projects = append(s.Projects, p)
		return nil
	}); err != nil {
		return err
	}
	if err := queryEach(ctx, tx, `SELECT id,project_id,code,name,description,owner_name,contact,status FROM admin_service ORDER BY created_at DESC,name`, func(rows *sql.Rows) error {
		var v domain.Service
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.Code, &v.Name, &v.Description, &v.Owner, &v.Contact, &v.Status); err != nil {
			return err
		}
		s.Services = append(s.Services, v)
		return nil
	}); err != nil {
		return err
	}
	return queryEach(ctx, tx, `SELECT e.id, p.id, p.name, COALESCE(v.id,''), COALESCE(v.name,''), e.name,
        k.item_value, env.item_value, e.url, e.application_id, e.model_names, COALESCE(engine.item_value,''), e.host, COALESCE(e.port,0),
        e.database_names, e.connection_method, COALESCE(e.connection_command,''), e.account_alias, e.credential_ref,
        e.credential_ciphertext, e.owner_name, e.contact, e.status
        FROM admin_project_entry e
        JOIN admin_project p ON p.id=e.project_id
        LEFT JOIN admin_service v ON v.id=e.service_id AND v.project_id=p.id
        JOIN admin_dictionary_item k ON k.id=e.kind_id
        JOIN admin_dictionary_item env ON env.id=e.environment_id
        LEFT JOIN admin_dictionary_item engine ON engine.id=e.engine_id
        ORDER BY e.created_at DESC, e.name`, func(rows *sql.Rows) error {
		var e domain.Entry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Project, &e.ServiceID, &e.Service, &e.Name, &e.Kind, &e.Environment, &e.URL, &e.ApplicationID,
			&e.ModelNames, &e.Engine, &e.Host, &e.Port, &e.DatabaseNames, &e.ConnectionMethod, &e.ConnectionCommand,
			&e.AccountAlias, &e.CredentialRef,
			&e.CredentialCiphertext, &e.Owner, &e.Contact, &e.Status); err != nil {
			return err
		}
		e.HasCredentials = e.CredentialCiphertext != ""
		s.Entries = append(s.Entries, e)
		return nil
	})
}

// Resource mutations only change one collection at a time. Parents are inserted
// first during import, and references must be removed explicitly before deletion.
func saveDirectory(ctx context.Context, tx *sql.Tx, prev, next *domain.State) error {
	if err := syncRows(ctx, tx, "admin_dictionary", prev.Dictionaries, next.Dictionaries, func(d domain.Dictionary) string { return d.ID }, func(d domain.Dictionary, exists bool) error {
		return writeRow(ctx, tx, "admin_dictionary", d.ID, exists,
			"code=?,name=?,description=?,sort_order=?,status=?", d.Code, d.Name, d.Description, d.Sort, d.Status)
	}); err != nil {
		return err
	}
	if err := syncRows(ctx, tx, "admin_dictionary_item", prev.DictionaryItems, next.DictionaryItems, func(it domain.DictionaryItem) string { return it.ID }, func(it domain.DictionaryItem, exists bool) error {
		return writeRow(ctx, tx, "admin_dictionary_item", it.ID, exists,
			"dictionary_id=?,name=?,item_value=?,description=?,sort_order=?,status=?",
			it.DictionaryID, it.Name, it.Value, it.Description, it.Sort, it.Status)
	}); err != nil {
		return err
	}
	if err := syncRows(ctx, tx, "admin_project", prev.Projects, next.Projects, func(p domain.Project) string { return p.ID }, func(p domain.Project, exists bool) error {
		return writeRow(ctx, tx, "admin_project", p.ID, exists,
			"code=?,name=?,description=?,owner_name=?,status=?", p.Code, p.Name, p.Description, p.Owner, p.Status)
	}); err != nil {
		return err
	}
	if err := syncRows(ctx, tx, "admin_service", prev.Services, next.Services, func(v domain.Service) string { return v.ID }, func(v domain.Service, exists bool) error {
		return writeRow(ctx, tx, "admin_service", v.ID, exists,
			"project_id=?,code=?,name=?,description=?,owner_name=?,contact=?,status=?",
			v.ProjectID, v.Code, v.Name, v.Description, v.Owner, v.Contact, v.Status)
	}); err != nil {
		return err
	}

	codes := make(map[string]string)
	for _, d := range next.Dictionaries {
		codes[d.ID] = d.Code
	}
	options := make(map[[2]string]string)
	for _, it := range next.DictionaryItems {
		options[[2]string{codes[it.DictionaryID], it.Value}] = it.ID
	}
	return syncRows(ctx, tx, "admin_project_entry", prev.Entries, next.Entries, func(e domain.Entry) string { return e.ID }, func(e domain.Entry, exists bool) error {
		kind := options[[2]string{"resource_type", e.Kind}]
		env := options[[2]string{"environment", e.Environment}]
		engine := options[[2]string{"database_engine", e.Engine}]
		if kind == "" || env == "" || (e.Engine != "" && engine == "") {
			return fmt.Errorf("entry %s references a missing dictionary value", e.ID)
		}
		return writeRow(ctx, tx, "admin_project_entry", e.ID, exists,
			`project_id=?,service_id=NULLIF(?,''),name=?,kind_id=?,environment_id=?,url=?,application_id=?,model_names=?,
            engine_id=NULLIF(?,''),host=?,port=NULLIF(?,0),database_names=?,connection_method=?,connection_command=NULLIF(?, ''),
            account_alias=?,credential_ref=?,credential_ciphertext=?,owner_name=?,contact=?,status=?`,
			e.ProjectID, e.ServiceID, e.Name, kind, env, e.URL, e.ApplicationID, e.ModelNames,
			engine, e.Host, e.Port, e.DatabaseNames, e.ConnectionMethod, e.ConnectionCommand,
			e.AccountAlias, e.CredentialRef, e.CredentialCiphertext, e.Owner, e.Contact, e.Status)
	})
}
