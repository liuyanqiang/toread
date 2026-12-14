package mysql

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func loadIAM(ctx context.Context, tx *sql.Tx, s *domain.State) error {
	s.Admins, s.Roles = []domain.Admin{}, []domain.Role{}
	s.Modules, s.Menus, s.Audit = []domain.Module{}, []domain.Menu{}, []domain.AuditEntry{}

	if err := queryEach(ctx, tx, `SELECT id, username, display_name, COALESCE(email, ''), password_hash,
            status, is_system, last_login_at, created_at FROM admin_user ORDER BY created_at DESC, id`, func(rows *sql.Rows) error {
		u := domain.Admin{RoleIDs: []string{}}
		var created time.Time
		var login sql.NullTime
		if err := rows.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.PasswordDigest,
			&u.Status, &u.System, &login, &created); err != nil {
			return err
		}
		u.CreatedAt = domain.StoredTime(created)
		if login.Valid {
			last := domain.StoredTime(login.Time)
			u.LastLoginAt = &last
		}
		s.Admins = append(s.Admins, u)
		return nil
	}); err != nil {
		return err
	}
	if err := queryEach(ctx, tx, `SELECT id, code, name, description, status, is_system, is_super_admin
            FROM admin_role ORDER BY is_super_admin DESC, created_at DESC, id`, func(rows *sql.Rows) error {
		r := domain.Role{PermissionKeys: []string{}}
		var owner bool
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &r.Description, &r.Status, &r.System, &owner); err != nil {
			return err
		}
		if owner != (r.ID == domain.OwnerRole) {
			return errors.New("admin_role: inconsistent super administrator ID")
		}
		s.Roles = append(s.Roles, r)
		return nil
	}); err != nil {
		return err
	}
	users := make(map[string]*[]string, len(s.Admins))
	for i := range s.Admins {
		users[s.Admins[i].ID] = &s.Admins[i].RoleIDs
	}
	if err := loadLinks(ctx, tx, users, `SELECT user_id, role_id FROM admin_user_role ORDER BY user_id, created_at, role_id`); err != nil {
		return err
	}
	roles := make(map[string]*[]string, len(s.Roles))
	for i := range s.Roles {
		roles[s.Roles[i].ID] = &s.Roles[i].PermissionKeys
	}
	if err := loadLinks(ctx, tx, roles, `SELECT rp.role_id, p.code FROM admin_role_permission rp
            JOIN admin_permission p ON p.id = rp.permission_id ORDER BY rp.role_id, rp.created_at, p.code`); err != nil {
		return err
	}

	if err := queryEach(ctx, tx, `SELECT id, code, name, description, icon, sort_order, status, is_system
            FROM admin_module ORDER BY sort_order, id`, func(rows *sql.Rows) error {
		var m domain.Module
		if err := rows.Scan(&m.ID, &m.Code, &m.Name, &m.Description, &m.Icon, &m.Sort, &m.Status, &m.System); err != nil {
			return err
		}
		s.Modules = append(s.Modules, m)
		return nil
	}); err != nil {
		return err
	}
	if err := queryEach(ctx, tx, `SELECT id, module_id, parent_id, code, name, COALESCE(route_path, ''),
            icon, sort_order, status, is_system FROM admin_menu ORDER BY module_id, sort_order, id`, func(rows *sql.Rows) error {
		m := domain.Menu{Actions: []domain.MenuAction{}}
		if err := rows.Scan(&m.ID, &m.ModuleID, &m.ParentID, &m.Code, &m.Name, &m.Path,
			&m.Icon, &m.Sort, &m.Status, &m.System); err != nil {
			return err
		}
		s.Menus = append(s.Menus, m)
		return nil
	}); err != nil {
		return err
	}
	menus := domain.MenusByID(s)
	if err := queryEach(ctx, tx, `SELECT menu_id, action_key, name FROM admin_permission
            WHERE kind = 'action' ORDER BY menu_id, sort_order, id`, func(rows *sql.Rows) error {
		var id string
		var a domain.MenuAction
		if err := rows.Scan(&id, &a.Code, &a.Name); err != nil {
			return err
		}
		m := menus[id]
		if m == nil {
			return errors.New("admin_permission: missing menu")
		}
		m.Actions = append(m.Actions, a)
		return nil
	}); err != nil {
		return err
	}

	return queryEach(ctx, tx, `SELECT id, COALESCE(actor_name, ''), action, target_type, COALESCE(target_label, ''),
            COALESCE(JSON_UNQUOTE(JSON_EXTRACT(detail, '$.message')), ''), created_at
            FROM admin_audit_log ORDER BY created_at DESC, id DESC`, func(rows *sql.Rows) error {
		var a domain.AuditEntry
		var created time.Time
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Resource, &a.Target, &a.Detail, &created); err != nil {
			return err
		}
		a.CreatedAt = domain.StoredTime(created)
		s.Audit = append(s.Audit, a)
		return nil
	})
}

func loadLinks(ctx context.Context, tx *sql.Tx, links map[string]*[]string, query string) error {
	return queryEach(ctx, tx, query, func(rows *sql.Rows) error {
		var id, value string
		if err := rows.Scan(&id, &value); err != nil {
			return err
		}
		items := links[id]
		if items == nil {
			return errors.New("missing administrator or role for assignment")
		}
		*items = append(*items, value)
		return nil
	})
}

type iamLink struct{ id, value string }

type permissionRow struct {
	kind, moduleID, menuID, action string
	name, status                   string
	sort                           int
}

// Split nested collections into their respective tables so a grant change
// doesn't rewrite a user or role, or change unrelated assignment timestamps.
type iamRows struct {
	users                      []domain.Admin
	roles                      []domain.Role
	menus                      []domain.Menu
	userRoles, rolePermissions map[iamLink]bool
	parents                    map[string]string
	permissions                map[string]permissionRow
}

func iamTables(s *domain.State) iamRows {
	t := iamRows{
		users: slices.Clone(s.Admins), roles: slices.Clone(s.Roles), menus: slices.Clone(s.Menus),
		userRoles: make(map[iamLink]bool), rolePermissions: make(map[iamLink]bool),
		parents: make(map[string]string), permissions: make(map[string]permissionRow),
	}
	for i, u := range s.Admins {
		for _, id := range u.RoleIDs {
			t.userRoles[iamLink{u.ID, id}] = true
		}
		t.users[i].RoleIDs = nil
	}
	for i, r := range s.Roles {
		for _, key := range r.PermissionKeys {
			t.rolePermissions[iamLink{r.ID, key}] = true
		}
		t.roles[i].PermissionKeys = nil
	}
	for _, m := range s.Modules {
		t.permissions[domain.ModuleKey(m)] = permissionRow{kind: "module", moduleID: m.ID, name: m.Name, status: m.Status}
	}
	for i, m := range s.Menus {
		if m.ParentID != nil {
			t.parents[m.ID] = *m.ParentID
		}
		t.menus[i].ParentID, t.menus[i].Actions = nil, nil
		t.permissions[domain.MenuKey(m)] = permissionRow{kind: "menu", moduleID: m.ModuleID, menuID: m.ID, name: m.Name, status: m.Status}
		for n, a := range m.Actions {
			t.permissions[domain.ActionKey(m, a.Code)] = permissionRow{
				kind: "action", moduleID: m.ModuleID, menuID: m.ID, action: a.Code, name: a.Name, status: m.Status, sort: n,
			}
		}
	}
	return t
}

func writeLinkDiff(ctx context.Context, tx *sql.Tx, from, exclude map[iamLink]bool, query string) error {
	for link := range from {
		if !exclude[link] {
			if _, err := tx.ExecContext(ctx, query, link.id, link.value); err != nil {
				return err
			}
		}
	}
	return nil
}

func saveIAM(ctx context.Context, tx *sql.Tx, prev, next *domain.State) error {
	old, current := iamTables(prev), iamTables(next)
	if err := writeLinkDiff(ctx, tx, old.userRoles, current.userRoles,
		`DELETE FROM admin_user_role WHERE user_id = ? AND role_id = ?`); err != nil {
		return err
	}
	if err := writeLinkDiff(ctx, tx, old.rolePermissions, current.rolePermissions,
		`DELETE FROM admin_role_permission WHERE role_id = ? AND permission_id = (SELECT id FROM admin_permission WHERE code = ?)`); err != nil {
		return err
	}
	if err := syncRows(ctx, tx, "admin_user", old.users, current.users, func(u domain.Admin) string { return u.ID }, func(u domain.Admin, exists bool) error {
		created, err := time.Parse(time.RFC3339Nano, u.CreatedAt)
		if err != nil {
			return err
		}
		var login sql.NullTime
		if u.LastLoginAt != nil {
			login.Time, err = time.Parse(time.RFC3339Nano, *u.LastLoginAt)
			if err != nil {
				return err
			}
			login.Valid = true
		}
		return writeRow(ctx, tx, "admin_user", u.ID, exists, `username=?, display_name=?, email=NULLIF(?, ''),
            password_hash=?, status=?, is_system=?, last_login_at=?, created_at=?`,
			u.Username, u.Name, u.Email, u.PasswordDigest, u.Status, u.System, login, created)
	}); err != nil {
		return err
	}
	if err := syncRows(ctx, tx, "admin_role", old.roles, current.roles, func(r domain.Role) string { return r.ID }, func(r domain.Role, exists bool) error {
		return writeRow(ctx, tx, "admin_role", r.ID, exists,
			`code=?, name=?, description=?, status=?, is_system=?, is_super_admin=?`,
			r.Code, r.Name, r.Description, r.Status, r.System, r.ID == domain.OwnerRole)
	}); err != nil {
		return err
	}
	if err := saveCatalog(ctx, tx, old, current, prev.Modules, next.Modules); err != nil {
		return err
	}
	if err := writeLinkDiff(ctx, tx, current.userRoles, old.userRoles,
		`INSERT INTO admin_user_role (user_id, role_id) VALUES (?, ?)`); err != nil {
		return err
	}
	if err := writeLinkDiff(ctx, tx, current.rolePermissions, old.rolePermissions,
		`INSERT INTO admin_role_permission (role_id, permission_id) VALUES (?, (SELECT id FROM admin_permission WHERE code = ?))`); err != nil {
		return err
	}
	return appendAudit(ctx, tx, prev.Audit, next.Audit)
}

func saveCatalog(ctx context.Context, tx *sql.Tx, old, current iamRows, before, after []domain.Module) error {
	// A permission references the composite (module_id, menu_id). A menu
	// can move modules only after its grants have been revoked.
	for key, p := range old.permissions {
		n, exists := current.permissions[key]
		if exists && n.kind != p.kind {
			return errors.New("admin_permission: cannot change permission kind")
		}
		if !exists || p.moduleID != n.moduleID || p.menuID != n.menuID {
			if _, err := tx.ExecContext(ctx, "DELETE FROM admin_permission WHERE code = ?", key); err != nil {
				return err
			}
			delete(old.permissions, key)
		}
	}
	// Modules must exist before their menus, but must be deleted after them.
	removed := make(map[string]domain.Module, len(before))
	for _, m := range before {
		removed[m.ID] = m
	}
	for _, m := range after {
		prior, exists := removed[m.ID]
		delete(removed, m.ID)
		if !exists || m != prior {
			if err := writeRow(ctx, tx, "admin_module", m.ID, exists,
				`code=?, name=?, description=?, icon=?, sort_order=?, status=?, is_system=?`,
				m.Code, m.Name, m.Description, m.Icon, m.Sort, m.Status, m.System); err != nil {
				return err
			}
		}
	}

	// Restore changed parent links only after both ends exist. The state
	// can list a newly created child before its parent.
	for id, parent := range old.parents {
		if current.parents[id] != parent {
			if _, err := tx.ExecContext(ctx, "UPDATE admin_menu SET parent_id = NULL WHERE id = ?", id); err != nil {
				return err
			}
		}
	}
	if err := syncRows(ctx, tx, "admin_menu", old.menus, current.menus, func(m domain.Menu) string { return m.ID }, func(m domain.Menu, exists bool) error {
		return writeRow(ctx, tx, "admin_menu", m.ID, exists,
			`module_id=?, code=?, name=?, route_path=NULLIF(?, ''), icon=?, sort_order=?, status=?, is_system=?`,
			m.ModuleID, m.Code, m.Name, m.Path, m.Icon, m.Sort, m.Status, m.System)
	}); err != nil {
		return err
	}
	for id, parent := range current.parents {
		if old.parents[id] != parent {
			if _, err := tx.ExecContext(ctx, "UPDATE admin_menu SET parent_id = ? WHERE id = ?", parent, id); err != nil {
				return err
			}
		}
	}
	for id := range removed {
		if _, err := tx.ExecContext(ctx, "DELETE FROM admin_module WHERE id = ?", id); err != nil {
			return err
		}
	}

	for key, p := range current.permissions {
		prior, exists := old.permissions[key]
		if !exists {
			if _, err := tx.ExecContext(ctx, `INSERT INTO admin_permission
                (code, kind, module_id, menu_id, action_key, name, status, sort_order)
                VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?)`,
				key, p.kind, p.moduleID, p.menuID, p.action, p.name, p.status, p.sort); err != nil {
				return err
			}
		} else if p != prior {
			if _, err := tx.ExecContext(ctx, `UPDATE admin_permission SET name=?, status=?, sort_order=? WHERE code=?`,
				p.name, p.status, p.sort, key); err != nil {
				return err
			}
		}
	}
	return nil
}

func appendAudit(ctx context.Context, tx *sql.Tx, before, after []domain.AuditEntry) error {
	count := len(after) - len(before)
	if count < 0 || !slices.Equal(after[count:], before) {
		return errors.New("admin_audit_log: existing audit entries are immutable")
	}
	for _, a := range after[:count] {
		created, err := time.Parse(time.RFC3339Nano, a.CreatedAt)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_audit_log
            (id, actor_name, action, target_type, target_label, detail, created_at)
            VALUES (?, ?, ?, ?, ?, JSON_OBJECT('message', ?), ?)`,
			a.ID, a.Actor, a.Action, a.Resource, a.Target, a.Detail, created); err != nil {
			return err
		}
	}
	return nil
}
