import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  Button, Dropdown, Empty, Form, Input, InputNumber, Modal, Popover, Select, Space, Table, Tooltip,
} from 'antd';
import {
  AppstoreOutlined, DeleteOutlined, EllipsisOutlined, MinusCircleOutlined, PlusOutlined, ReloadOutlined, SearchOutlined,
  StopOutlined,
} from '@ant-design/icons';
import { PageHeading, ResourceIcon, Status, iconChoices, isLoginLogPlan, toTree, useDiscardChanges } from '../ui';
import { usePageState } from '../PageMemory';

export { CatalogRowActions, CatalogToolbar, FormDialog, codeRules, nameRequired, statusOptions };

const statusOptions = [{ value: 'enabled', label: '启用' }, { value: 'disabled', label: '停用' }];
const codeRules = [
  { required: true, message: '请输入标识' },
  { pattern: /^[a-z][a-z0-9_-]{1,47}$/, message: '用 2–48 个小写字母、数字、下划线或短横线，以字母开头' },
];
const pathRules = [{ pattern: /^\/[a-zA-Z0-9_-]+(?:\/[a-zA-Z0-9_-]+)*$/, message: '请输入站内路由，例如 /reports/overview' }];
const iconOptions = iconChoices.map(([value, text]) => ({
  value, label: <Space><ResourceIcon icon={value} />{text}</Space>,
}));
const nameRequired = { required: true, whitespace: true, message: '请输入名称' };

function CatalogToolbar({ term, setTerm, status, setStatus, placeholder, refresh, loading }) {
  return (
    <div className="table-toolbar">
      <div className="table-filters">
        <Input className="table-search" prefix={<SearchOutlined />} allowClear value={term}
          onChange={event => setTerm(event.target.value)} placeholder={placeholder} aria-label={placeholder} />
        <Select className="table-filter" allowClear value={status} onChange={setStatus} options={statusOptions}
          placeholder="全部状态" aria-label="状态筛选" />
      </div>
      <Tooltip title="刷新列表">
        <Button icon={<ReloadOutlined />} aria-label="刷新列表" onClick={refresh} loading={loading} />
      </Tooltip>
    </div>
  );
}

function CatalogRowActions({ item, resource, can, edit, addChild, confirm, editLabel = '编辑', hideEmpty = false }) {
  const enabled = item.status === 'enabled';
  const overflow = [];
  if (!item.system && can(`${resource}.toggle`)) {
    overflow.push({ key: 'toggle', label: enabled ? '停用' : '启用', icon: <StopOutlined /> });
  }
  if (!item.system && can(`${resource}.delete`)) {
    overflow.push({ key: 'delete', label: '删除', icon: <DeleteOutlined />, danger: true });
  }
  const actions = [
    can(`${resource}.update`) && <Button key="edit" type="link" onClick={() => edit(item)}>{editLabel}</Button>,
    addChild && can('menus.create') && <Button key="child" type="link" onClick={() => addChild(item)}>添加子菜单</Button>,
    overflow.length > 0 && (
      <Dropdown key="more" trigger={['click']} menu={{
        items: overflow, onClick: ({ key }) => confirm(key, item),
      }}>
        <Button type="text" size="small" icon={<EllipsisOutlined />} aria-label={`${item.name}的更多操作`} />
      </Dropdown>
    ),
  ].filter(Boolean);
  if (actions.length) return <div className="action-row">{actions}</div>;
  return hideEmpty ? null : <span className="hint-text">—</span>;
}

function ConfirmDialog({ target, resource, name, close, mutate }) {
  const [busy, setBusy] = useState(false);
  const deleting = target?.action === 'delete';
  const enabling = target?.item.status === 'disabled';
  const action = deleting ? '删除' : enabling ? '启用' : '停用';
  const description = deleting ? '已被引用的项目需要先解除关联。'
    : enabling ? '启用后，已获授权的管理员可以使用它。'
      : '停用期间，相关菜单和操作权限会暂停生效。';
  async function submit() {
    setBusy(true);
    try {
      const endpoint = `/api/${resource}/${target.item.id}`;
      if (deleting) await mutate(endpoint, 'DELETE', undefined, `已删除${name}`);
      else await mutate(`${endpoint}/status`, 'PATCH', { status: enabling ? 'enabled' : 'disabled' }, `已${action}${name}`);
      close();
    } catch {
      // Keep confirmation open when the server rejects the mutation.
    } finally { setBusy(false); }
  }
  return (
    <Modal open={Boolean(target)} title={`${action}${name}`} onCancel={busy ? undefined : close} onOk={submit}
      closable={!busy} maskClosable={!busy} keyboard={!busy} confirmLoading={busy} okText={action} okButtonProps={{ danger: deleting }} width={430}>
      {target && <p>确定{action}「{target.item.name}」？{description}</p>}
    </Modal>
  );
}

function FormDialog({ editor, resource, name, initialValues, close, mutate, children, width, onSaved }) {
  const [form] = Form.useForm();
  const [busy, setBusy] = useState(false);
  const dirty = useRef(false);
  const tryClose = useDiscardChanges(close, name);
  const item = editor.item;
  async function submit(values) {
    setBusy(true);
    try {
      const payload = resource === 'menus' ? {
        ...values, path: values.path || '', parentId: values.parentId || null,
        actions: values.path ? values.actions || [] : [],
      } : values;
      const endpoint = item ? `/api/${resource}/${item.id}` : `/api/${resource}`;
      const saved = await mutate(endpoint, item ? 'PUT' : 'POST', payload, `${name}已${item ? '更新' : '创建'}`);
      onSaved?.(saved);
      close();
    } catch {
      // Preserve the form values so the user can correct the error.
    } finally { setBusy(false); }
  }
  return (
    <Modal open centered className="record-dialog" title={`${item ? '编辑' : '新建'}${name}`}
      onCancel={() => !busy && tryClose(dirty.current)} onOk={() => !busy && form.submit()}
      afterOpenChange={opened => {
        if (opened && window.matchMedia('(pointer: fine)').matches) {
          form.getFieldInstance('name')?.focus?.({ preventScroll: true });
        }
      }}
      cancelButtonProps={{ disabled: busy }}
      closable={!busy} maskClosable={!busy} keyboard={!busy} confirmLoading={busy} okText={item ? '保存' : '创建'} width={width}>
      <Form form={form} layout="vertical" initialValues={initialValues} onFinish={submit}
        onValuesChange={() => { dirty.current = true; }} scrollToFirstError={{ focus: true, block: 'center' }}>
        {children(form)}
      </Form>
    </Modal>
  );
}

function CommonFields({ name, editing }) {
  return (
    <>
      <div className="inline-form-row">
        <Form.Item name="name" label={`${name}名称`} rules={[nameRequired]}>
          <Input placeholder={`输入${name}名称`} maxLength={64} />
        </Form.Item>
        <Form.Item name="code" label={`${name}标识`} rules={codeRules}>
          <Input placeholder={name === '模块' ? '例如 reports' : '例如 report_overview'} disabled={editing} maxLength={48} />
        </Form.Item>
      </div>
      <div className="inline-form-row">
        <Form.Item name="icon" label="图标"><Select options={iconOptions} /></Form.Item>
        <Form.Item name="sort" label="排序" rules={[{ required: true, message: '请输入排序值' }]}>
          <InputNumber min={0} max={65535} precision={0} style={{ width: '100%' }} />
        </Form.Item>
      </div>
    </>
  );
}

function filteredTree(items, predicate) {
  return items.flatMap(item => {
    const children = filteredTree(item.children || [], predicate);
    if (!predicate(item) && !children.length) return [];
    return [children.length ? { ...item, children } : { ...item, children: undefined }];
  });
}

function isInBranch(item, branch, byId) {
  for (let current = item; current; current = byId.get(current.parentId)) {
    if (current.id === branch) return true;
  }
  return false;
}

function MenuFields({ form, editor, modules, menus }) {
  const moduleId = Form.useWatch('moduleId', form);
  const path = Form.useWatch('path', form);
  const readonly = Boolean(editor.item?.system);
  const byId = useMemo(() => new Map(menus.map(menu => [menu.id, menu])), [menus]);
  const moduleOptions = modules.map(module => ({ value: module.id, label: module.name }));
  const parentOptions = menus.filter(menu => menu.moduleId === moduleId && !isInBranch(menu, editor.item?.id, byId))
    .map(menu => ({ value: menu.id, label: menu.name }));
  return (
    <>
      <CommonFields name="菜单" editing={Boolean(editor.item)} />
      <div className="inline-form-row">
        <Form.Item name="moduleId" label="所属模块" rules={[{ required: true, message: '请选择所属模块' }]}>
          <Select options={moduleOptions} placeholder="选择模块" disabled={readonly} onChange={() => form.setFieldValue('parentId', null)} />
        </Form.Item>
        <Form.Item name="parentId" label="父级菜单">
          <Select options={parentOptions} placeholder="留空为一级菜单" disabled={readonly || !moduleId} allowClear showSearch optionFilterProp="label" />
        </Form.Item>
      </div>
      <Form.Item name="path" label="菜单路由" rules={pathRules} extra={readonly ? undefined : '留空后用作目录，填写路由后可配置操作权限。'}>
        <Input placeholder="/reports/overview" maxLength={180} disabled={readonly} />
      </Form.Item>
      {!editor.item && <Form.Item name="status" label="状态"><Select options={statusOptions} /></Form.Item>}
      <Form.List name="actions">
        {(fields, { add, remove }) => (path || readonly) && (
          <Form.Item label="操作权限" style={{ marginBottom: 6 }}>
            {fields.map(({ key, name, ...field }) => (
              <div className="action-field-row" key={key}>
                <Form.Item {...field} name={[name, 'name']} rules={[nameRequired]}>
                  <Input aria-label="操作名称" maxLength={64} placeholder="操作名称，如导出" disabled={readonly} />
                </Form.Item>
                <Form.Item {...field} name={[name, 'code']} rules={[
                  ...codeRules, { validator: (_, value) => ['read', 'access'].includes(value)
                    ? Promise.reject(new Error('此标识为系统保留')) : Promise.resolve() },
                ]}>
                  <Input aria-label="操作标识" maxLength={48} placeholder="操作标识，如 export" disabled={readonly} />
                </Form.Item>
                {!readonly && <Button type="text" danger icon={<MinusCircleOutlined />} aria-label="移除此操作" onClick={() => remove(name)} />}
              </div>
            ))}
            {!fields.length && readonly && <span className="hint-text">只有查看权限</span>}
            {!readonly && fields.length < 40 && <Button type="dashed" icon={<PlusOutlined aria-hidden="true" />} onClick={() => add()} block>添加操作权限</Button>}
          </Form.Item>
        )}
      </Form.List>
    </>
  );
}

function ModuleList({ modules, menus, activeId, select, showAll, search, setSearch }) {
  const [status, setStatus] = usePageState('moduleStatus');
  const query = search.trim().toLowerCase();
  const visible = modules.filter(module => (!status || module.status === status)
    && [module.name, module.code, module.description].some(value => value?.toLowerCase().includes(query)));
  const counts = new Map();
  for (const menu of menus) counts.set(menu.moduleId, (counts.get(menu.moduleId) || 0) + 1);

  return (
    <section className="catalog-modules" aria-label="模块列表">
      <div className="catalog-module-heading">
        <h2>模块</h2>
        <Select size="small" allowClear value={status} onChange={setStatus} options={statusOptions}
          placeholder="全部状态" aria-label="模块状态筛选" />
      </div>
      <div className="catalog-module-search">
        <Input prefix={<SearchOutlined />} allowClear value={search} onChange={event => setSearch(event.target.value)}
          placeholder="搜索模块" aria-label="搜索模块" />
      </div>
      <div className="catalog-module-list">
        {showAll && (
          <button type="button" className="catalog-module-choice" aria-pressed={!activeId} onClick={() => select(null)}>
            <span className="resource-icon-box"><AppstoreOutlined aria-hidden="true" /></span>
            <strong className="cell-title">全部模块</strong>
            <span className="catalog-choice-count" title={`共 ${menus.length} 个菜单`}>{menus.length}</span>
          </button>
        )}
        {visible.map(module => (
          <button key={module.id} type="button" className="catalog-module-choice" aria-pressed={activeId === module.id}
            onClick={() => select(module.id)}>
            <span className="resource-icon-box"><ResourceIcon icon={module.icon} fallback="app" /></span>
            <strong className="cell-title">{module.name}</strong>
            {module.status === 'disabled' && <span className="catalog-module-disabled">停用</span>}
            <span className="catalog-choice-count" title={`共 ${counts.get(module.id) || 0} 个菜单`}>
              {counts.get(module.id) || 0}
            </span>
          </button>
        ))}
        {!visible.length && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配模块" />}
      </div>
    </section>
  );
}

function MenuTable({ menus, modules, activeModule, can, refresh, loading, edit, addChild, confirm }) {
  const scope = activeModule?.id || 'all';
  const [term, setTerm] = usePageState(scope + ':term', '');
  const [status, setStatus] = usePageState(scope + ':status');
  const [expanded, setExpanded] = usePageState(scope + ':expanded', () => menus.flatMap(menu => menu.parentId ? [menu.parentId] : []));
  const byId = new Map(modules.map(module => [module.id, module]));
  const scoped = activeModule ? menus.filter(menu => menu.moduleId === activeModule.id) : menus;
  const query = term.trim().toLowerCase();
  const matches = item => (!status || status === item.status)
    && [item.name, item.code, item.path].some(value => (value || '').toLowerCase().includes(query));
  const roots = toTree(scoped).sort((left, right) => (byId.get(left.moduleId)?.sort ?? 0) - (byId.get(right.moduleId)?.sort ?? 0));
  const tree = filteredTree(roots, matches);
  const pane = useRef(null);
  const [compact, setCompact] = useState(false);
  const minimumWidth = activeModule ? 700 : 800;
  useLayoutEffect(() => {
    const update = () => setCompact(pane.current.clientWidth < minimumWidth);
    const observer = new ResizeObserver(update);
    observer.observe(pane.current);
    update();
    return () => observer.disconnect();
  }, [minimumWidth]);

  const menuName = item => (
    <span className="catalog-menu-name">
      <span className="resource-icon-box"><ResourceIcon path={item.path} icon={item.icon} fallback={item.path ? 'file' : 'folder'} /></span>
      <span className="cell-title">{item.name}</span>
      {isLoginLogPlan(item) && <span className="hint-text">待上线</span>}
    </span>
  );
  const permissions = item => item.actions.length ? (
    <Popover trigger="click" title={item.name + ' · 操作权限'} placement="bottomRight" content={
      <div className="catalog-permissions">{item.actions.map(action => (
        <div key={action.code}><span>{action.name}</span><code>{item.code}.{action.code}</code></div>
      ))}</div>
    }>
      <button className="permission-count" type="button" aria-label={'查看' + item.name + '操作权限'}>{item.actions.length} 项{compact && '权限'}</button>
    </Popover>
  ) : '—';
  const actions = item => (
    <CatalogRowActions item={item} resource="menus" can={can} edit={edit}
      addChild={selected => {
        setExpanded(value => value.includes(selected.id) ? value : [...value, selected.id]);
        addChild(selected);
      }} confirm={confirm} />
  );
  const columns = compact ? [{
    key: 'menu', render: (_, item) => (
      <div className="catalog-mobile">
        <div>{menuName(item)}<Status status={item.status} /></div>
        <div className="hint-text">
          {!activeModule && <span>{byId.get(item.moduleId)?.name}</span>}
          {item.path && <code>{item.path}</code>}
          <span>{item.code}</span>
          <span>排序 {item.sort}</span>
        </div>
        <div>{item.actions.length > 0 && permissions(item)}{actions(item)}</div>
      </div>
    ),
  }] : [
    { title: '菜单名称', dataIndex: 'name', width: 174, render: (_, item) => menuName(item) },
    ...(!activeModule ? [{ title: '所属模块', dataIndex: 'moduleId', width: 98, render: value => byId.get(value)?.name || '—' }] : []),
    { title: '路由 / 标识', key: 'route', render: (_, item) => (
      <div className="stack-cell"><span className="code-text">{item.path || '—'}</span><span className="hint-text">{item.code}</span></div>
    ) },
    { title: '操作权限', key: 'permission', width: 83, render: (_, item) => permissions(item) },
    { title: '排序', dataIndex: 'sort', width: 58 },
    { title: '状态', dataIndex: 'status', width: 74, render: value => <Status status={value} /> },
    { title: '操作', key: 'actions', width: 163, render: (_, item) => actions(item) },
  ];
  return (
    <div ref={pane}>
      <CatalogToolbar term={term} status={status} setTerm={setTerm} setStatus={setStatus}
        placeholder="搜索菜单、标识或路由" refresh={refresh} loading={loading} />
      <Table rowKey="id" columns={columns} dataSource={tree} pagination={false} loading={loading}
        showHeader={!compact} tableLayout="fixed"
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={scoped.length ? '暂无匹配菜单' : '当前模块还没有菜单'} /> }}
        expandable={{
          indentSize: compact ? 7 : 15,
          expandedRowKeys: query || status ? scoped.map(item => item.id) : expanded,
          onExpandedRowsChange: setExpanded,
        }} />
      <div className="table-footer"><span className="hint-text">共 {scoped.filter(matches).length} 个菜单</span></div>
    </div>
  );
}

export function CatalogPage({ data, options, resource, can, mutate, refresh, loading }) {
  const [moduleId, setModuleId] = usePageState('moduleId', null);
  const [moduleSearch, setModuleSearch] = usePageState('moduleSearch', '');
  const [editor, setEditor] = useState(null);
  const [confirmation, setConfirmation] = useState(null);
  const showModules = can('modules.read');
  const showMenus = can('menus.read');
  const modules = [...(resource === 'modules' ? data : options.modules || [])]
    .sort((left, right) => left.sort - right.sort || left.name.localeCompare(right.name, 'zh-CN'));
  const menus = resource === 'menus' ? data : options.menus || [];
  const activeModule = modules.find(module => module.id === moduleId) || (showMenus ? undefined : modules[0]);

  const editingModule = editor?.resource === 'modules';
  const initialValues = editor?.item || (editingModule
    ? { icon: 'app', sort: 100, status: 'enabled' }
    : {
      icon: 'menu', sort: 100, status: 'enabled', actions: [],
      moduleId: editor?.parent?.moduleId || activeModule?.id, parentId: editor?.parent?.id || null,
    });

  return (
    <>
      <PageHeading title="菜单与模块" count={showMenus ? menus.length : modules.length}
        actions={
          <>
            {can('modules.create') && <Button icon={<PlusOutlined aria-hidden="true" />} type={can('menus.create') ? 'default' : 'primary'}
              onClick={() => setEditor({ resource: 'modules' })}>新建模块</Button>}
            {can('menus.create') && <Button type="primary" icon={<PlusOutlined aria-hidden="true" />}
              onClick={() => setEditor({ resource: 'menus' })}>新建菜单</Button>}
          </>
        } />
      <div className="catalog-layout surface">
        <ModuleList modules={modules} menus={menus} activeId={activeModule?.id} select={setModuleId}
          showAll={showMenus} search={moduleSearch} setSearch={setModuleSearch} />
        <section className="catalog-content" aria-label="模块与菜单详情">
          <div className="catalog-content-heading">
            <div className="catalog-detail">
              <div className="catalog-detail-name">
                <h2>{activeModule?.name || (showMenus ? '全部菜单' : '模块详情')}</h2>
                {activeModule && showModules && <Status status={activeModule.status} />}
              </div>
              {activeModule && showModules && (
                <div className="catalog-detail-meta">
                  <code className="code-text">{activeModule.code}</code>
                  <span>排序 {activeModule.sort}</span>
                  {activeModule.description && <span>{activeModule.description}</span>}
                </div>
              )}
            </div>
            <div className="catalog-detail-actions">
              {activeModule && showModules && (
                <CatalogRowActions item={activeModule} resource="modules" can={can} editLabel="编辑模块" hideEmpty
                  edit={item => setEditor({ resource: 'modules', item })}
                  confirm={(action, item) => setConfirmation({ resource: 'modules', action, item })} />
              )}
              {!showMenus && <Tooltip title="刷新模块">
                <Button icon={<ReloadOutlined />} aria-label="刷新模块" onClick={refresh} loading={loading} />
              </Tooltip>}
            </div>
          </div>
          {showMenus ? (
            <MenuTable key={activeModule?.id || 'all'} menus={menus} modules={modules} activeModule={activeModule}
              can={can} refresh={refresh} loading={loading}
              edit={item => setEditor({ resource: 'menus', item })}
              addChild={parent => setEditor({ resource: 'menus', parent })}
              confirm={(action, item) => setConfirmation({ resource: 'menus', action, item })} />
          ) : activeModule ? (
            <div className="catalog-module-summary">
              <span className="hint-text">关联菜单</span>
              <strong>{menus.filter(menu => menu.moduleId === activeModule.id).length} 个</strong>
            </div>
          ) : <Empty className="empty-page" image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无模块" />}
        </section>
      </div>
      {editor && <FormDialog editor={editor} resource={editor.resource} name={editingModule ? '模块' : '菜单'}
        close={() => setEditor(null)} mutate={mutate} initialValues={initialValues} width={editingModule ? 520 : 620}
        onSaved={editingModule && !editor.item ? item => { setModuleSearch(''); setModuleId(item.id); } : undefined}>
        {form => editingModule ? (
          <>
            <CommonFields name="模块" editing={Boolean(editor.item)} />
            <Form.Item name="description" label="描述">
              <Input.TextArea rows={3} maxLength={255} showCount placeholder="说明模块包含的业务范围" />
            </Form.Item>
            {!editor.item && <Form.Item name="status" label="状态"><Select options={statusOptions} /></Form.Item>}
          </>
        ) : <MenuFields form={form} editor={editor} modules={modules} menus={menus} />}
      </FormDialog>}
      {confirmation && <ConfirmDialog target={confirmation} resource={confirmation.resource}
        name={confirmation.resource === 'modules' ? '模块' : '菜单'}
        close={() => setConfirmation(null)} mutate={mutate} />}
    </>
  );
}
