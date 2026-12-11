import { useState } from 'react';
import {
  App, Button, Checkbox, Drawer, Dropdown, Empty, Form, Input, Modal,
  Pagination, Select, Table, Tooltip,
} from 'antd';
import {
  AppstoreOutlined, CheckCircleOutlined, DeleteOutlined, LockOutlined, MoreOutlined,
  PlusOutlined, ReloadOutlined, SafetyCertificateOutlined, SearchOutlined,
  StopOutlined, TeamOutlined,
} from '@ant-design/icons';
import { formatDate, PageHeading, Status, toTree } from '../ui';
import './people.css';

const statuses = [
  { label: '启用', value: 'enabled' },
  { label: '停用', value: 'disabled' },
];
const standardRules = {
  name: [{ required: true, whitespace: true }, { max: 64 }],
  username: [
    { required: true },
    { pattern: /^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,39}$/, message: '请输入以字母或数字开头的 2–40 位账号，可含下划线、点和短横线' },
  ],
  roleCode: [
    { required: true },
    { pattern: /^[a-z][a-z0-9_-]{1,47}$/, message: '请输入以小写字母开头的 2–48 位标识，可含数字、下划线和短横线' },
  ],
  email: [{ type: 'email', message: '请输入有效的邮箱地址' }, { max: 254 }],
  password: [{ min: 8, message: '密码至少需要 8 位字符' }, { max: 128 }],
};
const pageSizes = [10, 20, 50];

function StatCards({ items, selected, onSelect }) {
  return (
    <div className="people-stats">
      {items.map(({ key, label, value, icon, tone }) => (
        <button
          type="button"
          key={key}
          className={`people-stat${key !== 'all' && selected === key ? ' people-stat--selected' : ''}`}
          onClick={() => onSelect(key)}
          aria-pressed={selected === key}
        >
          <span className={`people-stat-icon people-tone--${tone}`}>{icon}</span>
          <span className="people-stat-text">
            <span className="people-stat-label">{label}</span>
            <strong className="people-stat-value">{value}</strong>
          </span>
        </button>
      ))}
    </div>
  );
}

function ListPanel({ rows, columns, search, onSearch, placeholder, filters, page, setPage, pageSize, setPageSize, refresh, scrollWidth, emptyText, loading }) {
  const [refreshing, setRefreshing] = useState(false);
  const displayPage = Math.max(1, Math.min(page, Math.ceil(rows.length / pageSize)));
  const start = (displayPage - 1) * pageSize;

  async function reload() {
    setRefreshing(true);
    try {
      await refresh();
    } catch {
      // The application reports request errors.
    } finally {
      setRefreshing(false);
    }
  }

  return (
    <section className="surface people-list">
      <div className="table-toolbar people-toolbar">
        <div className="people-filters">
          <Input
            value={search}
            onChange={(event) => onSearch(event.target.value)}
            prefix={<SearchOutlined />}
            placeholder={placeholder}
            aria-label={placeholder}
            allowClear
            className="people-search"
          />
          {filters}
        </div>
        <Tooltip title="刷新列表">
          <Button icon={<ReloadOutlined />} loading={refreshing || loading} onClick={reload} aria-label="刷新列表" />
        </Tooltip>
      </div>
      <Table
        columns={columns}
        dataSource={rows.slice(start, start + pageSize)}
        rowKey="id"
        size="middle"
        loading={loading}
        pagination={false}
        scroll={{ x: scrollWidth }}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} /> }}
      />
      <div className="table-footer people-footer">
        <span className="hint-text">
          {rows.length ? `显示第 ${start + 1}–${Math.min(start + pageSize, rows.length)} 条，共 ${rows.length} 条` : '共 0 条'}
        </span>
        <Pagination
          size="small"
          current={displayPage}
          total={rows.length}
          pageSize={pageSize}
          pageSizeOptions={pageSizes}
          showSizeChanger
          onChange={(nextPage, nextPageSize) => {
            setPage(nextPageSize === pageSize ? nextPage : 1);
            if (nextPageSize !== pageSize) setPageSize(nextPageSize);
          }}
        />
      </div>
    </section>
  );
}

function StateFilter({ value, onChange }) {
  return (
    <Select
      value={value}
      options={[{ value: 'all', label: '全部状态' }, ...statuses]}
      onChange={onChange}
      aria-label="按状态筛选"
      className="people-state-filter"
    />
  );
}

function RoleBadges({ ids, roles }) {
  if (!ids?.length) return <span className="hint-text">未分配</span>;
  const assigned = ids.map((id) => roles.get(id));
  return (
    <div className="people-badges">
      {assigned.slice(0, 2).map((role, index) => (
        <span
          key={ids[index]}
          className={`people-role-badge${role?.system ? ' people-role-badge--system' : ''}`}
          title={role?.status === 'disabled' ? `${role.name}（已停用）` : undefined}
        >{role?.name ?? ids[index]}</span>
      ))}
      {assigned.length > 2 && (
        <Tooltip title={assigned.slice(2).map((role, index) => role?.name ?? ids[index + 2]).join('、')}>
          <span className="people-role-badge">+{assigned.length - 2}</span>
        </Tooltip>
      )}
    </div>
  );
}

function RowActions({ primary, secondary, extra, onExtra, unavailable }) {
  if (unavailable || (!primary && !secondary && !extra.length)) return <span className="hint-text">—</span>;
  return (
    <div className="people-row-actions">
      {primary && <Button type="link" size="small" onClick={primary.onClick}>{primary.label}</Button>}
      {secondary && <Button type="link" size="small" onClick={secondary.onClick}>{secondary.label}</Button>}
      {!!extra.length && (
        <Dropdown menu={{ items: extra, onClick: onExtra }} trigger={['click']} placement="bottomRight">
          <Button size="small" type="text" icon={<MoreOutlined />} aria-label="更多操作" />
        </Dropdown>
      )}
    </div>
  );
}

function mutationActions(can, section, row, currentId) {
  const items = [];
  if (row.id === currentId) return items;
  if (can(`${section}.toggle`)) {
    items.push(row.status === 'enabled'
      ? { key: 'disable', label: '停用', icon: <StopOutlined /> }
      : { key: 'enable', label: '启用', icon: <CheckCircleOutlined /> });
  }
  if (can(`${section}.delete`)) {
    const inUse = section === 'roles' && row.adminCount > 0;
    items.push({
      key: 'delete',
      label: inUse ? '删除（角色使用中）' : '删除',
      icon: <DeleteOutlined />,
      danger: true,
      disabled: inUse,
    });
  }
  return items;
}

function confirmMutation(modal, mutate, section, row, key) {
  const subject = section === 'admins' ? '管理员' : '角色';
  const endpoint = `/api/${section}/${row.id}`;
  if (key === 'delete') {
    return modal.confirm({
      title: `删除${subject}「${row.name}」？`,
      content: '删除后无法恢复。',
      okText: '删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: () => mutate(endpoint, 'DELETE', undefined, `已删除${subject}`),
    });
  }
  const enabling = key === 'enable';
  return modal.confirm({
    title: `${enabling ? '启用' : '停用'}${subject}「${row.name}」？`,
    content: section === 'admins'
      ? (enabling ? '启用后，此管理员可登录后台。' : '停用后，此管理员的会话将失效，并无法登录。')
      : (enabling ? '启用后，已分配该角色的管理员将重新获得相应权限。' : '停用后，该角色授予的权限将立即失效。'),
    okText: enabling ? '启用' : '停用',
    cancelText: '取消',
    onOk: () => mutate(`${endpoint}/status`, 'PATCH', { status: enabling ? 'enabled' : 'disabled' }, `已${enabling ? '启用' : '停用'}${subject}`),
  });
}

function AdminDialog({ dialog, onClose, roles, can, mutate, currentUserId }) {
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const { kind, row } = dialog;
  const creating = kind === 'create';
  const assigning = kind === 'assign';
  const canSetPassword = creating || row?.id !== currentUserId;
  const currentIds = row?.roleIds ?? [];
  const roleOptions = roles
    .filter((role) => currentIds.includes(role.id) || (role.assignable !== false && !role.system && role.status === 'enabled'))
    .map((role) => ({ value: role.id, label: role.status === 'disabled' ? `${role.name}（已停用）` : role.name }));

  async function save(values) {
    setSaving(true);
    try {
      if (assigning) {
        await mutate(`/api/admins/${row.id}/roles`, 'PUT', { roleIds: values.roleIds ?? [] }, '角色已更新');
      } else if (creating) {
        await mutate('/api/admins', 'POST', { ...values, status: 'enabled' }, '管理员已添加');
      } else {
        await mutate(`/api/admins/${row.id}`, 'PUT', values, '管理员信息已更新');
      }
      onClose();
    } catch {
      // Keep the form open so it can be corrected and submitted again.
    } finally {
      setSaving(false);
    }
  }

  const title = assigning ? '分配角色' : creating ? '添加管理员' : '编辑管理员';
  return (
    <Modal
      open
      title={title}
      width={480}
      okText={creating ? '添加' : '保存'}
      cancelText="取消"
      onOk={() => form.submit()}
      onCancel={() => !saving && onClose()}
      confirmLoading={saving}
      maskClosable={!saving}
    >
      {assigning && <p className="people-dialog-note">为 {row.name}（{row.username}）选择角色，保存后立即生效。</p>}
      <Form
        form={form}
        layout="vertical"
        initialValues={row ? { name: row.name, username: row.username, email: row.email, roleIds: currentIds } : { roleIds: [] }}
        onFinish={save}
        className="people-dialog-form"
      >
        {!assigning && (
          <>
            <Form.Item name="name" label="姓名" rules={standardRules.name}>
              <Input autoFocus placeholder="请输入姓名" maxLength={64} />
            </Form.Item>
            <Form.Item name="username" label="登录账号" rules={standardRules.username}>
              <Input placeholder="例如 zhangsan" maxLength={40} autoComplete="off" />
            </Form.Item>
            <Form.Item name="email" label="邮箱" rules={standardRules.email}>
              <Input placeholder="请输入邮箱" maxLength={254} autoComplete="off" />
            </Form.Item>
            {canSetPassword && (
              <Form.Item name="password" label={creating ? '初始密码' : '新密码'} rules={creating ? [{ required: true }, ...standardRules.password] : standardRules.password}>
                <Input.Password placeholder={creating ? '至少 8 位字符' : '留空则保留当前密码'} maxLength={128} autoComplete="new-password" />
              </Form.Item>
            )}
          </>
        )}
        {(assigning || (creating && can('admins.assign'))) && (
          <Form.Item name="roleIds" label="角色" extra="管理员拥有所有已启用角色所授予的权限。">
            <Select
              mode="multiple"
              allowClear
              options={roleOptions}
              optionFilterProp="label"
              placement="topLeft"
              listHeight={168}
              placeholder="选择角色"
              notFoundContent="暂无可分配的角色"
            />
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
}

export function AdminPage({ data, options, session, can, mutate, refresh, loading }) {
  const { modal } = App.useApp();
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('all');
  const [roleId, setRoleId] = useState('all');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [dialog, setDialog] = useState(null);
  const accounts = data ?? [];
  const roles = options?.roles ?? [];
  const rolesById = new Map(roles.map((role) => [role.id, role]));
  const enabledCount = accounts.filter((account) => account.status === 'enabled').length;
  const query = search.trim().toLowerCase();
  const rows = accounts.filter((account) => (
    (status === 'all' || account.status === status)
    && (roleId === 'all' || account.roleIds?.includes(roleId))
    && (!query || [account.name, account.username, account.email].some((value) => value?.toLowerCase().includes(query)))
  ));

  function filterStatus(nextStatus) {
    setStatus(nextStatus);
    setPage(1);
  }

  const columns = [
    {
      title: '管理员', key: 'name', width: 198,
      render: (_, account) => (
        <div className="people-identity">
          <span className={`people-avatar people-avatar--${paletteIndex(account.username)}`} aria-hidden="true">{avatarLetters(account.name, account.username)}</span>
          <span className="people-identity-text">
            <span className="people-identity-name" title={account.name}>{account.name}</span>
            <span className="people-identity-meta" title={account.username}>@{account.username}</span>
          </span>
        </div>
      ),
    },
    {
      title: '邮箱', dataIndex: 'email', width: 200, ellipsis: true,
      render: (email) => email || <span className="hint-text">—</span>,
    },
    {
      title: '角色', dataIndex: 'roleIds', width: 170,
      render: (ids) => <RoleBadges ids={ids} roles={rolesById} />,
    },
    { title: '状态', dataIndex: 'status', width: 93, render: (status) => <Status status={status} /> },
    {
      title: '最近登录', dataIndex: 'lastLoginAt', width: 156,
      render: (value) => <span className="people-time">{value ? formatDate(value) : '暂无记录'}</span>,
    },
    {
      title: '操作', key: 'actions', width: 157,
      render: (_, row) => (
        <RowActions
          unavailable={row.system || row.manageable === false}
          primary={can('admins.update') && { label: '编辑', onClick: () => setDialog({ kind: 'edit', row }) }}
          secondary={can('admins.assign') && row.id !== session?.user?.id && { label: '分配角色', onClick: () => setDialog({ kind: 'assign', row }) }}
          extra={mutationActions(can, 'admins', row, session?.user?.id)}
          onExtra={({ key }) => confirmMutation(modal, mutate, 'admins', row, key)}
        />
      ),
    },
  ];

  return (
    <>
      <PageHeading
        title="管理员"
        description="管理后台账号、角色分配与访问状态。"
        actions={can('admins.create') && <Button type="primary" icon={<PlusOutlined />} onClick={() => setDialog({ kind: 'create' })}>添加管理员</Button>}
      />
      <StatCards
        selected={status}
        onSelect={filterStatus}
        items={[
          { key: 'all', label: '管理员总数', value: accounts.length, icon: <TeamOutlined />, tone: 'green' },
          { key: 'enabled', label: '已启用', value: enabledCount, icon: <CheckCircleOutlined />, tone: 'blue' },
          { key: 'disabled', label: '已停用', value: accounts.length - enabledCount, icon: <StopOutlined />, tone: 'amber' },
        ]}
      />
      <ListPanel
        rows={rows}
        columns={columns}
        search={search}
        onSearch={(value) => { setSearch(value); setPage(1); }}
        placeholder="搜索姓名、账号或邮箱"
        filters={(
          <>
            <StateFilter value={status} onChange={filterStatus} />
            <Select
              value={roleId}
              options={[{ value: 'all', label: '全部角色' }, ...roles.map((role) => ({ value: role.id, label: role.name }))]}
              onChange={(value) => { setRoleId(value); setPage(1); }}
              aria-label="按角色筛选"
              className="people-role-filter"
            />
          </>
        )}
        page={page}
        setPage={setPage}
        pageSize={pageSize}
        setPageSize={setPageSize}
        refresh={refresh}
        scrollWidth={974}
        emptyText={accounts.length ? '没有符合条件的管理员' : '暂无管理员'}
        loading={loading}
      />
      {dialog && <AdminDialog dialog={dialog} onClose={() => setDialog(null)} roles={roles} can={can} mutate={mutate} currentUserId={session?.user?.id} />}
    </>
  );
}

function paletteIndex(username = '') {
  return [...username].reduce((total, letter) => total + letter.codePointAt(0), 0) % 5;
}

function avatarLetters(name, username) {
  const label = (name || username || '?').trim();
  if (/\p{Script=Han}/u.test(label)) return [...label][0];
  return label.split(/\s+/).slice(0, 2).map((part) => [...part][0]).join('').toUpperCase();
}

function RoleDialog({ row, onClose, mutate }) {
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);

  async function save(values) {
    setSaving(true);
    try {
      const { code, ...editable } = values;
      if (row) await mutate(`/api/roles/${row.id}`, 'PUT', editable, '角色信息已更新');
      else await mutate('/api/roles', 'POST', { ...editable, code, status: 'enabled' }, '角色已添加');
      onClose();
    } catch {
      // Keep the form open so it can be corrected and submitted again.
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      open
      title={row ? '编辑角色' : '添加角色'}
      width={480}
      okText={row ? '保存' : '添加'}
      cancelText="取消"
      onOk={() => form.submit()}
      onCancel={() => !saving && onClose()}
      confirmLoading={saving}
      maskClosable={!saving}
    >
      <Form form={form} layout="vertical" initialValues={row} onFinish={save} className="people-dialog-form">
        <Form.Item name="name" label="角色名称" rules={standardRules.name}>
          <Input autoFocus maxLength={64} placeholder="例如 内容审核员" />
        </Form.Item>
        <Form.Item name="code" label="角色标识" rules={standardRules.roleCode}>
          <Input disabled={!!row} maxLength={48} placeholder="例如 content-reviewer" />
        </Form.Item>
        <Form.Item name="description" label="描述">
          <Input.TextArea rows={3} maxLength={255} showCount placeholder="描述此角色的职责与适用范围" />
        </Form.Item>
      </Form>
    </Modal>
  );
}

function flattenMenuTree(menus, depth = 0) {
  return menus.flatMap(({ children, ...menu }) => [{ ...menu, depth }, ...flattenMenuTree(children ?? [], depth + 1)]);
}

function permissionGroups(options) {
  const menus = options?.menus ?? [];
  return (options?.modules ?? []).map((module) => {
    const access = `${module.code}.access`;
    const children = flattenMenuTree(toTree(menus.filter((menu) => menu.moduleId === module.id))).map((menu) => ({
      ...menu,
      read: `${menu.code}.read`,
      operations: (menu.actions ?? []).map((action) => ({ ...action, key: `${menu.code}.${action.code}` })),
    }));
    return { ...module, access, children, keys: [access, ...children.flatMap((menu) => [menu.read, ...menu.operations.map((operation) => operation.key)])] };
  });
}

function PermissionDrawer({ role, options, canGrant, onClose, mutate }) {
  const groups = permissionGroups(options);
  const [selected, setSelected] = useState(() => new Set(role.permissionKeys ?? []));
  const [saving, setSaving] = useState(false);
  const stableKeys = role.permissionKeys ?? [];
  const dirty = stableKeys.length !== selected.size || stableKeys.some((key) => !selected.has(key));

  function change(enable, keys, prerequisites = []) {
    setSelected((current) => {
      const next = new Set(current);
      if (enable && prerequisites.every((key) => canGrant(key) || current.has(key))) {
        for (const key of [...prerequisites, ...keys]) if (canGrant(key)) next.add(key);
      }
      if (!enable && keys.every((key) => canGrant(key) || !current.has(key))) {
        for (const key of keys) next.delete(key);
      }
      return next;
    });
  }

  function selectGroup(group) {
    const keys = [group.access];
    for (const menu of group.children) {
      if (canGrant(menu.read) || selected.has(menu.read)) {
        keys.push(menu.read, ...menu.operations.map(({ key }) => key));
      }
    }
    change(true, keys, [group.access]);
  }

  async function save() {
    setSaving(true);
    try {
      await mutate(`/api/roles/${role.id}/permissions`, 'PUT', { permissionKeys: [...selected] }, '角色权限已保存');
      onClose();
    } catch {
      // Preserve the pending selection after a request error.
    } finally {
      setSaving(false);
    }
  }

  return (
    <Drawer
      open
      width="min(620px, 100vw)"
      title={<div className="people-drawer-title"><SafetyCertificateOutlined /> 配置角色权限</div>}
      onClose={() => !saving && onClose()}
      keyboard={!saving}
      maskClosable={!saving}
      footer={(
        <div className="people-drawer-footer">
          <span className="hint-text">已选 {selected.size} 项权限</span>
          <div><Button onClick={onClose} disabled={saving}>取消</Button><Button type="primary" onClick={save} loading={saving} disabled={!dirty}>保存权限</Button></div>
        </div>
      )}
    >
      <div className="people-permission-intro">
        <strong>{role.name}</strong><code>{role.code}</code>
        <p>勾选需要开放的模块、菜单和操作。选择操作时会同时勾选对应的菜单与模块。</p>
      </div>
      {!groups.length && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无可配置的权限" />}
      {groups.map((group) => {
        const count = group.keys.filter((key) => selected.has(key)).length;
        const moduleAvailable = canGrant(group.access) || selected.has(group.access);
        const locked = group.keys.some((key) => selected.has(key) && !canGrant(key));
        const availableKeys = group.keys.filter((key) => canGrant(key));
        return (
          <section className="people-permission-group" key={group.id}>
            <div className="people-permission-heading">
              <Checkbox
                checked={selected.has(group.access)}
                disabled={!canGrant(group.access) || locked}
                onChange={(event) => change(event.target.checked, event.target.checked ? [group.access] : group.keys)}
              >
                <AppstoreOutlined /> <strong>{group.name}</strong>{group.status === 'disabled' && <span className="people-permission-paused">已停用</span>}
              </Checkbox>
              <div className="people-permission-summary">
                <span>{count} / {group.keys.length}</span>
                <Button type="link" size="small" disabled={!moduleAvailable || !availableKeys.some((key) => !selected.has(key))} onClick={() => selectGroup(group)}>全选</Button>
              </div>
            </div>
            {group.children.map((menu) => {
              const operationKeys = menu.operations.map(({ key }) => key);
              const canRead = canGrant(menu.read);
              const readAvailable = canRead || selected.has(menu.read);
              const hasLockedOperations = operationKeys.some((key) => selected.has(key) && !canGrant(key));
              return (
                <div className="people-permission-menu" key={menu.id} style={{ '--menu-indent': `${Math.min(menu.depth, 4) * 16}px` }}>
                  <Checkbox
                    checked={selected.has(menu.read)}
                    disabled={!moduleAvailable || !canRead || hasLockedOperations}
                    onChange={(event) => change(event.target.checked, event.target.checked ? [menu.read] : [menu.read, ...operationKeys], [group.access])}
                  >{menu.name}{menu.status === 'disabled' && <span className="people-permission-paused">已停用</span>}</Checkbox>
                  {!!menu.operations.length && (
                    <div className="people-permission-actions">
                      {menu.operations.map((operation) => (
                        <Checkbox
                          key={operation.key}
                          checked={selected.has(operation.key)}
                          disabled={!moduleAvailable || !readAvailable || !canGrant(operation.key)}
                          onChange={(event) => change(event.target.checked, [operation.key], [group.access, menu.read])}
                        >{operation.name}</Checkbox>
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </section>
        );
      })}
    </Drawer>
  );
}

export function RolePage({ data, options, session, can, mutate, refresh, loading }) {
  const { modal } = App.useApp();
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [dialog, setDialog] = useState(null);
  const [permissions, setPermissions] = useState(null);
  const roles = data ?? [];
  const enabledCount = roles.filter((role) => role.status === 'enabled').length;
  const query = search.trim().toLowerCase();
  const rows = roles.filter((role) => (
    (status === 'all' || role.status === status)
    && (!query || [role.name, role.code, role.description].some((value) => value?.toLowerCase().includes(query)))
  ));

  function filterStatus(value) {
    setStatus(value);
    setPage(1);
  }

  const columns = [
    {
      title: '角色', dataIndex: 'name', width: 215,
      render: (_, row) => (
        <div className="people-identity">
          <span className={`people-avatar ${row.system ? 'people-tone--amber' : 'people-tone--green'}`}>
            {row.system ? <LockOutlined /> : <SafetyCertificateOutlined />}
          </span>
          <span className="people-identity-text">
            <span className="people-identity-name" title={row.name}>{row.name}</span>
            <span className="people-identity-meta" title={row.code}>{row.code}{row.system && <span className="people-system-indicator">内置</span>}</span>
          </span>
        </div>
      ),
    },
    { title: '描述', dataIndex: 'description', width: 225, ellipsis: true, render: (value) => value || <span className="hint-text">—</span> },
    { title: '管理员', dataIndex: 'adminCount', width: 95, render: (value) => <span className="people-time">{value ?? 0} 人</span> },
    {
      title: '权限', dataIndex: 'permissionKeys', width: 95,
      render: (keys, role) => role.system ? <span className="people-role-badge people-role-badge--system">全部</span> : `${keys?.length ?? 0} 项`,
    },
    { title: '状态', dataIndex: 'status', width: 95, render: (status) => <Status status={status} /> },
    {
      title: '操作', key: 'actions', width: 158,
      render: (_, row) => (
        <RowActions
          unavailable={row.system || row.manageable === false}
          primary={can('roles.grant') && { label: '配置权限', onClick: () => setPermissions(row) }}
          secondary={can('roles.update') && { label: '编辑', onClick: () => setDialog({ row }) }}
          extra={mutationActions(can, 'roles', row)}
          onExtra={({ key }) => confirmMutation(modal, mutate, 'roles', row, key)}
        />
      ),
    },
  ];

  return (
    <>
      <PageHeading
        title="角色管理"
        description="将模块、菜单和操作权限组合为角色，再分配给管理员。"
        actions={can('roles.create') && <Button type="primary" icon={<PlusOutlined />} onClick={() => setDialog({})}>添加角色</Button>}
      />
      <StatCards
        selected={status}
        onSelect={filterStatus}
        items={[
          { key: 'all', label: '角色总数', value: roles.length, icon: <SafetyCertificateOutlined />, tone: 'green' },
          { key: 'enabled', label: '已启用', value: enabledCount, icon: <CheckCircleOutlined />, tone: 'blue' },
          { key: 'disabled', label: '已停用', value: roles.length - enabledCount, icon: <StopOutlined />, tone: 'amber' },
        ]}
      />
      <ListPanel
        rows={rows}
        columns={columns}
        search={search}
        onSearch={(value) => { setSearch(value); setPage(1); }}
        placeholder="搜索角色名称、标识或描述"
        filters={<StateFilter value={status} onChange={filterStatus} />}
        page={page}
        setPage={setPage}
        pageSize={pageSize}
        setPageSize={setPageSize}
        refresh={refresh}
        scrollWidth={883}
        emptyText={roles.length ? '没有符合条件的角色' : '暂无角色'}
        loading={loading}
      />
      {dialog && <RoleDialog row={dialog.row} onClose={() => setDialog(null)} mutate={mutate} />}
      {permissions && <PermissionDrawer role={permissions} options={options} canGrant={(key) => session?.user?.system || can(key)} onClose={() => setPermissions(null)} mutate={mutate} />}
    </>
  );
}
