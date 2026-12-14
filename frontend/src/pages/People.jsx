import { useState } from 'react';
import {
  App, Button, Checkbox, Drawer, Dropdown, Empty, Form, Grid, Input, Modal,
  Pagination, Select, Table, Tooltip,
} from 'antd';
import {
  CheckCircleOutlined, DeleteOutlined, DownOutlined, EllipsisOutlined, LockOutlined,
  PlusOutlined, ReloadOutlined, SafetyCertificateOutlined, SearchOutlined,
  StopOutlined,
} from '@ant-design/icons';
import { formatDate, PageHeading, Status, isLoginLogPlan, toTree, useDiscardChanges } from '../ui';
import { usePageState } from '../PageMemory';
import './people.css';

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

function ListPanel({ matches, columns, compactRow, status, onStatus, search, onSearch, placeholder, filters,
  page, setPage, pageSize, setPageSize, refresh, emptyText, loading }) {
  const { lg, sm } = Grid.useBreakpoint();
  const compact = !lg;
  const enabled = matches.filter(row => row.status === 'enabled').length;
  const options = [['all', '全部', matches.length], ['enabled', '启用', enabled], ['disabled', '停用', matches.length - enabled]];
  const rows = status === 'all' ? matches : matches.filter(row => row.status === status);
  const displayPage = Math.max(1, Math.min(page, Math.ceil(rows.length / pageSize)));
  const start = (displayPage - 1) * pageSize;

  return (
    <section className="surface people-list">
      <div className="table-toolbar people-toolbar">
        <div className="people-statuses" role="group" aria-label="按状态筛选">
          {options.map(([key, label, count]) => (
            <button type="button" key={key} aria-pressed={key === status} onClick={() => onStatus(key)}>
              {label} <span>{count}</span>
            </button>
          ))}
        </div>
        <Input
          value={search}
          onChange={event => onSearch(event.target.value)}
          prefix={<SearchOutlined />}
          placeholder={sm ? placeholder : '搜索'}
          aria-label={placeholder}
          allowClear
          className={`people-search${filters ? '' : ' is-wide'}`}
        />
        {filters}
        <Tooltip title="刷新列表">
          <Button className="people-reload" icon={<ReloadOutlined />} loading={loading} onClick={refresh} aria-label="刷新列表" />
        </Tooltip>
      </div>
      <Table
        columns={compact ? [{ key: 'summary', render: (_, row) => compactRow(row) }] : columns}
        tableLayout="fixed"
        showHeader={!compact}
        dataSource={rows.slice(start, start + pageSize)}
        rowKey="id"
        size="middle"
        loading={loading}
        pagination={false}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} /> }}
      />
      {rows.length > pageSizes[0] && <div className="table-footer people-footer">
        <span className="hint-text">
          {start + 1}–{Math.min(start + pageSize, rows.length)} / {rows.length}
        </span>
        <Pagination
          size="small"
          current={displayPage}
          total={rows.length}
          pageSize={pageSize}
          pageSizeOptions={pageSizes}
          showLessItems
          showSizeChanger
          onChange={(nextPage, nextPageSize) => {
            setPage(nextPageSize === pageSize ? nextPage : 1);
            if (nextPageSize !== pageSize) setPageSize(nextPageSize);
          }}
        />
      </div>}
    </section>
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
          className="people-role-badge"
          title={role?.name}
        >{role?.name ?? ids[index]}{role?.status === 'disabled' && '（停用）'}</span>
      ))}
      {assigned.length > 2 && (
        <Tooltip title={assigned.slice(2).map((role, index) => role?.name ?? ids[index + 2]).join('、')}>
          <span className="people-role-badge">+{assigned.length - 2}</span>
        </Tooltip>
      )}
    </div>
  );
}

function RowActions({ row, primary, secondary, extra, onExtra }) {
  if (row.system) return <span className="people-locked"><LockOutlined /> 系统内置</span>;
  if (row.manageable === false || (!primary && !secondary && !extra.length)) return <span className="hint-text">只读</span>;
  return (
    <div className="action-row people-row-actions">
      {primary && <Button type="link" size="small" onClick={primary.onClick}>{primary.label}</Button>}
      {secondary && <Button type="link" size="small" onClick={secondary.onClick}>{secondary.label}</Button>}
      {!!extra.length && (
        <Dropdown menu={{ items: extra, onClick: onExtra }} trigger={['click']} placement="bottomRight">
          <Button size="small" type="text" icon={<EllipsisOutlined />} aria-label={`${row.name}的更多操作`} />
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
  const selectedIds = Form.useWatch('roleIds', form) ?? currentIds;
  const grantsAdmin = roles.some(role => role.code === 'general_admin' && selectedIds.includes(role.id));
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
  const tryClose = useDiscardChanges(onClose, assigning ? '角色分配' : '管理员信息');
  return (
    <Modal
      open
      title={title}
      width={480}
      okText={creating ? '添加' : '保存'}
      cancelText="取消"
      onOk={() => form.submit()}
      onCancel={() => !saving && tryClose(form.isFieldsTouched())}
      confirmLoading={saving}
      maskClosable={!saving}
    >
      {assigning && <div className="people-dialog-note"><AccountIdentity row={row} /></div>}
      <Form
        form={form}
        layout="vertical"
        initialValues={row ? { name: row.name, username: row.username, email: row.email, roleIds: currentIds } : { roleIds: [] }}
        onFinish={save}
        className="people-dialog-form"
      >
        {!assigning && (
          <>
            <div className="inline-form-row">
              <Form.Item name="name" label="姓名" rules={standardRules.name}>
                <Input autoFocus placeholder="请输入姓名" maxLength={64} />
              </Form.Item>
              <Form.Item name="username" label="登录账号" rules={standardRules.username}>
                <Input placeholder="例如 zhangsan" maxLength={40} autoComplete="off" />
              </Form.Item>
            </div>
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
          <Form.Item name="roleIds" label="角色" extra={grantsAdmin
            ? '分配管理员角色后，拥有项目资源查看权限的账号可直接查看密码和密钥。'
            : '多个角色的权限合并生效，停用角色不授予权限。'}>
            <Select
              mode="multiple"
              allowClear
              options={roleOptions}
              optionFilterProp="label"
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

function AccountIdentity({ row, self }) {
  return (
    <div className="people-identity">
      <span className="people-avatar" aria-hidden="true">{avatarLetters(row.name, row.username)}</span>
      <span className="people-identity-text">
        <span className="people-identity-name cell-title" title={row.name}>{row.name}</span>
        <span className="people-identity-meta code-text" title={row.username}>@{row.username}</span>
      </span>
      {self && <span className="people-self">我</span>}
    </div>
  );
}

export function AdminPage({ data, options, session, can, mutate, refresh, loading }) {
  const { modal } = App.useApp();
  const [search, setSearch] = usePageState('admins.search', '');
  const [status, setStatus] = usePageState('admins.status', 'all');
  const [roleId, setRoleId] = usePageState('admins.roleId', 'all');
  const [page, setPage] = usePageState('admins.page', 1);
  const [pageSize, setPageSize] = usePageState('admins.pageSize', 10);
  const [dialog, setDialog] = useState(null);
  const accounts = data ?? [];
  const roles = options?.roles ?? [];
  const rolesById = new Map(roles.map((role) => [role.id, role]));
  const query = search.trim().toLowerCase();
  const matches = accounts.filter((account) => (
    (roleId === 'all' || account.roleIds?.includes(roleId))
    && (!query || [account.name, account.username, account.email].some((value) => value?.toLowerCase().includes(query)))
  ));

  function filterStatus(nextStatus) {
    setStatus(nextStatus);
    setPage(1);
  }

  const identity = row => <AccountIdentity row={row} self={row.id === session?.user?.id} />;
  const badges = row => <RoleBadges ids={row.roleIds} roles={rolesById} />;
  const lastLogin = row => row.lastLoginAt ? formatDate(row.lastLoginAt) : '从未登录';
  const actions = row => (
    <RowActions
      row={row}
      primary={can('admins.update') && { label: '编辑', onClick: () => setDialog({ kind: 'edit', row }) }}
      secondary={can('admins.assign') && row.id !== session?.user?.id && { label: '分配角色', onClick: () => setDialog({ kind: 'assign', row }) }}
      extra={mutationActions(can, 'admins', row, session?.user?.id)}
      onExtra={({ key }) => confirmMutation(modal, mutate, 'admins', row, key)}
    />
  );
  const columns = [
    { title: '管理员', key: 'name', width: '22%', render: (_, row) => identity(row) },
    { title: '邮箱', dataIndex: 'email', ellipsis: true, hidden: !accounts.some(account => account.email),
      render: email => email || <span className="hint-text">—</span> },
    { title: '角色', key: 'roles', width: '18%', render: (_, row) => badges(row) },
    { title: '状态', dataIndex: 'status', width: 86, render: value => <Status status={value} /> },
    { title: '最近登录', key: 'lastLogin', render: (_, row) => <span className="hint-text">{lastLogin(row)}</span> },
    { title: '操作', key: 'actions', width: 168, render: (_, row) => actions(row) },
  ];
  const compactRow = row => (
    <div className="people-compact">
      <div>{identity(row)}<Status status={row.status} /></div>
      {row.email && <span>{row.email}</span>}
      {badges(row)}
      <div><span className="hint-text">最近登录 · {lastLogin(row)}</span>{actions(row)}</div>
    </div>
  );

  return (
    <>
      <PageHeading
        title="管理员"
        count={accounts.length}
        actions={can('admins.create') && <Button type="primary" icon={<PlusOutlined aria-hidden="true" />} onClick={() => setDialog({ kind: 'create' })}>添加管理员</Button>}
      />
      <ListPanel
        matches={matches}
        compactRow={compactRow}
        status={status}
        onStatus={filterStatus}
        columns={columns}
        search={search}
        onSearch={(value) => { setSearch(value); setPage(1); }}
        placeholder="搜索姓名、账号或邮箱"
        filters={(
          <Select
            value={roleId}
            showSearch
            optionFilterProp="label"
            options={[{ value: 'all', label: '全部角色' }, ...roles.map(role => ({ value: role.id, label: role.name }))]}
            onChange={value => { setRoleId(value); setPage(1); }}
            aria-label="按角色筛选"
            className="people-role-filter"
          />
        )}
        page={page}
        setPage={setPage}
        pageSize={pageSize}
        setPageSize={setPageSize}
        refresh={refresh}
        emptyText={accounts.length ? '没有符合条件的管理员' : '暂无管理员'}
        loading={loading}
      />
      {dialog && <AdminDialog dialog={dialog} onClose={() => setDialog(null)} roles={roles} can={can} mutate={mutate} currentUserId={session?.user?.id} />}
    </>
  );
}

function avatarLetters(name, username) {
  const label = (name || username || '?').trim();
  if (/\p{Script=Han}/u.test(label)) return [...label][0];
  return label.split(/\s+/).slice(0, 2).map((part) => [...part][0]).join('').toUpperCase();
}

function RoleDialog({ row, onClose, mutate }) {
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const tryClose = useDiscardChanges(onClose, '角色信息');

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
      onCancel={() => !saving && tryClose(form.isFieldsTouched())}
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
      operations: (menu.actions ?? [])
        .filter(action => menu.code !== 'entries' || !['credential_view', 'credential_edit'].includes(action.code))
        .map((action) => ({ ...action, key: `${menu.code}.${action.code}` })),
    }));
    return { ...module, access, children, keys: [access, ...children.flatMap((menu) => [menu.read, ...menu.operations.map((operation) => operation.key)])] };
  });
}

function PermissionChanges({ groups, added, removed }) {
  const names = new Map();
  for (const group of groups) {
    names.set(group.access, `${group.name} / 访问模块`);
    for (const menu of group.children) {
      const path = `${group.name} / ${menu.name}`;
      names.set(menu.read, `${path} / 查看菜单`);
      for (const operation of menu.operations) names.set(operation.key, `${path} / ${operation.name}`);
    }
  }
  return (
    <ul className="people-changes" aria-label="权限变更明细">
      {[[added, '新增', 'people-added'], [removed, '移除', 'people-removed']].map(([keys, label, tone]) => keys.map(key => (
        <li key={key} title={key}>
          <span className={tone}>{label}</span>
          <span>{names.get(key) ?? key}</span>
        </li>
      )))}
    </ul>
  );
}

function PermissionDrawer({ role, options, canGrant, onClose, mutate }) {
  const groups = permissionGroups(options);
  const tryClose = useDiscardChanges(onClose, '权限配置');
  const [selected, setSelected] = useState(() => new Set(role.permissionKeys ?? []));
  const [search, setSearch] = useState('');
  const [folded, setFolded] = useState([]);
  const [review, setReview] = useState(false);
  const query = search.trim().toLowerCase();
  const matches = (...fields) => fields.some(field => field?.toLowerCase().includes(query));
  const visibleGroups = groups.flatMap(group => {
    if (!query || matches(group.name, group.access)) return [group];
    const menus = group.children.flatMap(menu => {
      if (matches(menu.name, menu.read, menu.path)) return [menu];
      const matchesOps = menu.operations.filter(operation => matches(operation.name, operation.key));
      return matchesOps.length ? [{ ...menu, matchingOperations: matchesOps, partial: matchesOps.length < menu.operations.length }] : [];
    });
    const partial = menus.length < group.children.length || menus.some(menu => menu.partial);
    return menus.length ? [{ ...group, children: menus, partial }] : [];
  });
  const [saving, setSaving] = useState(false);
  const stableKeys = new Set(role.permissionKeys ?? []);
  const added = [...selected].filter(key => !stableKeys.has(key));
  const removed = [...stableKeys].filter(key => !selected.has(key));
  const dirty = added.length > 0 || removed.length > 0;
  const cancel = () => !saving && tryClose(dirty);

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
      width="min(680px, 100vw)"
      rootClassName="people-permissions"
      title="配置角色权限"
      onClose={cancel}
      keyboard={!saving}
      maskClosable={!saving}
      footer={(
        <>
          {dirty && review && <PermissionChanges groups={groups} added={added} removed={removed} />}
          <div className="people-drawer-footer">
            {dirty ? (
              <button type="button" className="people-review" aria-expanded={review}
                onClick={() => setReview(open => !open)}>
                <span>已选 {selected.size} 项</span>
                <span className="people-added">新增 {added.length}</span>
                <span className="people-removed">移除 {removed.length}</span>
                <span>{review ? '收起明细' : '查看明细'} <DownOutlined /></span>
              </button>
            ) : <span className="hint-text">已选 {selected.size} 项</span>}
            <div>
              <Button onClick={cancel} disabled={saving}>取消</Button>
              <Button type="primary" onClick={save} loading={saving} disabled={!dirty}>保存权限</Button>
            </div>
          </div>
        </>
      )}
    >
      <div className="people-permission-intro">
        <strong>{role.name}</strong><code className="code-text">{role.code}</code>
      </div>
      <p className="people-permission-tip">勾选操作会自动选中所属菜单和模块。取消菜单会移除其操作权限，取消模块会清空整组。</p>
      {role.code === 'general_admin' && (
        <p className="people-permission-tip">管理员可直接查看有权访问的项目资源凭据。仅超级管理员可修改或清除凭据。</p>
      )}
      <Input allowClear prefix={<SearchOutlined />} className="people-permission-search"
        value={search} onChange={event => setSearch(event.target.value)}
        placeholder="搜索模块、菜单、操作或权限标识" aria-label="搜索权限" />
      {query && visibleGroups.length > 0 && <p className="people-scope-note">仅显示匹配项，清空搜索后可批量选择。</p>}
      {!visibleGroups.length && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={query ? '没有匹配的权限' : '暂无可配置的权限'} />}
      {visibleGroups.map((group) => {
        const count = group.keys.filter((key) => selected.has(key)).length;
        const moduleAvailable = canGrant(group.access) || selected.has(group.access);
        const locked = group.keys.some((key) => selected.has(key) && !canGrant(key));
        const availableKeys = group.keys.filter((key) => canGrant(key));
        const open = Boolean(query) || !folded.includes(group.id);
        return (
          <section className="people-permission-group" key={group.id}>
            <div className="people-permission-heading">
              {!query && group.children.length > 0 && (
                <button type="button" className="people-fold" aria-expanded={open}
                  aria-label={`${open ? '收起' : '展开'}${group.name}`}
                  onClick={() => setFolded(ids => open ? [...ids, group.id] : ids.filter(id => id !== group.id))}>
                  <DownOutlined />
                </button>
              )}
              <Checkbox
                checked={selected.has(group.access)}
                disabled={saving || group.partial || !canGrant(group.access) || locked}
                onChange={(event) => change(event.target.checked, event.target.checked ? [group.access] : group.keys)}
              >
                <strong title={group.access}>{group.name}</strong>{group.status === 'disabled' && <span className="people-permission-paused">已停用</span>}
              </Checkbox>
              <div className="people-permission-summary">
                <span title="模块内已选权限 / 总数">{count} / {group.keys.length}</span>
                {!query && <Button type="link" size="small"
                  disabled={saving || !moduleAvailable || !availableKeys.some(key => !selected.has(key))}
                  onClick={() => selectGroup(group)}>全选</Button>}
              </div>
            </div>
            {open && group.children.map((menu) => {
              const operationKeys = menu.operations.map(({ key }) => key);
              const canRead = canGrant(menu.read);
              const readAvailable = canRead || selected.has(menu.read);
              const hasLockedOperations = operationKeys.some((key) => selected.has(key) && !canGrant(key));
              return (
                <div className="people-permission-menu" key={menu.id} style={{ '--menu-indent': `${Math.min(menu.depth, 4) * 10}px` }}>
                  <div className="people-permission-read">
                    <Checkbox
                      checked={selected.has(menu.read)}
                      disabled={saving || menu.partial || !moduleAvailable || !canRead || hasLockedOperations}
                      onChange={event => change(event.target.checked, event.target.checked ? [menu.read] : [menu.read, ...operationKeys], [group.access])}
                    >
                      {menu.name}
                      {menu.status === 'disabled' && <span className="people-permission-paused">已停用</span>}
                      {isLoginLogPlan(menu) && <span className="hint-text">（待上线）</span>}
                    </Checkbox>
                    <code className="code-text">{menu.read}</code>
                  </div>
                  {!!menu.operations.length && (
                    <div className="people-permission-actions">
                      {(menu.matchingOperations ?? menu.operations).map((operation) => (
                        <Checkbox
                          key={operation.key}
                          checked={selected.has(operation.key)}
                          disabled={saving || !moduleAvailable || !readAvailable || !canGrant(operation.key)}
                          onChange={(event) => change(event.target.checked, [operation.key], [group.access, menu.read])}
                        ><span title={operation.key}>{operation.name}</span></Checkbox>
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
  const [search, setSearch] = usePageState('roles.search', '');
  const [status, setStatus] = usePageState('roles.status', 'all');
  const [page, setPage] = usePageState('roles.page', 1);
  const [pageSize, setPageSize] = usePageState('roles.pageSize', 10);
  const [dialog, setDialog] = useState(null);
  const [permissions, setPermissions] = useState(null);
  const roles = data ?? [];
  const query = search.trim().toLowerCase();
  const matches = roles.filter(role =>
    !query || [role.name, role.code, role.description].some(value => value?.toLowerCase().includes(query))
  );

  function filterStatus(value) {
    setStatus(value);
    setPage(1);
  }

  const identity = row => (
    <div className="people-identity">
      <span className="people-role-icon" aria-hidden="true"><SafetyCertificateOutlined /></span>
      <span className="people-identity-text">
        <span className="people-identity-name cell-title" title={row.name}>{row.name}</span>
        <span className="people-identity-meta code-text" title={row.code}>{row.code}</span>
      </span>
    </div>
  );
  const permissionsText = row => row.system ? '全部权限' : `${row.permissionKeys?.length ?? 0} 项权限`;
  const actions = row => (
    <RowActions
      row={row}
      primary={can('roles.grant') && { label: '配置权限', onClick: () => setPermissions(row) }}
      secondary={can('roles.update') && { label: '编辑', onClick: () => setDialog({ row }) }}
      extra={mutationActions(can, 'roles', row)}
      onExtra={({ key }) => confirmMutation(modal, mutate, 'roles', row, key)}
    />
  );
  const columns = [
    { title: '角色', key: 'name', width: '25%', render: (_, row) => identity(row) },
    { title: '描述', dataIndex: 'description', ellipsis: true,
      render: value => value || <span className="hint-text">—</span> },
    { title: '管理员', dataIndex: 'adminCount', width: 90, render: value => `${value ?? 0} 人` },
    { title: '权限', key: 'permissions', width: 104, render: (_, row) => permissionsText(row) },
    { title: '状态', dataIndex: 'status', width: 86, render: value => <Status status={value} /> },
    { title: '操作', key: 'actions', width: 168, render: (_, row) => actions(row) },
  ];
  const compactRow = row => (
    <div className="people-compact">
      <div>{identity(row)}<Status status={row.status} /></div>
      {row.description && <span>{row.description}</span>}
      <div><span className="hint-text">{row.adminCount ?? 0} 名管理员 · {permissionsText(row)}</span>{actions(row)}</div>
    </div>
  );

  return (
    <>
      <PageHeading
        title="角色管理"
        count={roles.length}
        actions={can('roles.create') && <Button type="primary" icon={<PlusOutlined aria-hidden="true" />} onClick={() => setDialog({})}>添加角色</Button>}
      />
      <ListPanel
        matches={matches}
        compactRow={compactRow}
        status={status}
        onStatus={filterStatus}
        columns={columns}
        search={search}
        onSearch={(value) => { setSearch(value); setPage(1); }}
        placeholder="搜索角色名称、标识或描述"
        page={page}
        setPage={setPage}
        pageSize={pageSize}
        setPageSize={setPageSize}
        refresh={refresh}
        emptyText={roles.length ? '没有符合条件的角色' : '暂无角色'}
        loading={loading}
      />
      {dialog && <RoleDialog row={dialog.row} onClose={() => setDialog(null)} mutate={mutate} />}
      {permissions && <PermissionDrawer role={permissions} options={options} canGrant={(key) => session?.user?.system || can(key)} onClose={() => setPermissions(null)} mutate={mutate} />}
    </>
  );
}
