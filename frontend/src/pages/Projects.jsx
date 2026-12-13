import { useRef, useState } from 'react';
import { Alert, App, Button, Empty, Form, Grid, Input, Pagination, Select, Table, Tooltip } from 'antd';
import {
  AppstoreOutlined, ArrowLeftOutlined, ExportOutlined, DownOutlined, LinkOutlined, UnorderedListOutlined, PlusOutlined, ReloadOutlined, RightOutlined, SearchOutlined, UserOutlined,
} from '@ant-design/icons';
import { EnvironmentTag, PageHeading, ResourceIcon, Status } from '../ui';
import { usePageState } from '../PageMemory';
import { CatalogRowActions, FormDialog, codeRules, nameRequired, statusOptions } from './Catalog';
import {
  Address, ApplicationAccess, connectionUri, DetailLink, endpoint, EnvironmentSwitch, icons, label, matchesEntry, matchesEnvironment,
  noCredentials, ResourceValue, safeLink,
} from './Entries';
import { ResourceCredentials } from './ResourceCredentials';
import { ProjectIndex, ServiceShortcuts, ServiceSymbol, serviceStats } from './ProjectIndex';
import './projects.css';

const serviceList = projectId => projectId ? `/services?projectId=${encodeURIComponent(projectId)}` : '/services';
const projectOptions = (projects, creating = false) => projects.map(project => ({
  value: project.id, label: project.name + (project.status === 'disabled' ? '（停用）' : ''),
  disabled: creating && project.status !== 'enabled',
}));

function DirectoryFields({ projects, service, editing }) {
  const name = service ? '服务' : '项目';
  return (
    <>
      {service && (
        <Form.Item name="projectId" label="所属项目" rules={[{ required: true, message: '请选择所属项目' }]}>
          <Select disabled={editing} showSearch optionFilterProp="label" placeholder="选择项目，创建后不可更换"
            options={projectOptions(projects, !editing)} />
        </Form.Item>
      )}
      <div className="inline-form-row">
        <Form.Item name="name" label={`${name}名称`} rules={[nameRequired, noCredentials]}>
          <Input placeholder={`输入${name}名称`} maxLength={service ? 96 : 64} />
        </Form.Item>
        <Form.Item name="code" label={`${name}标识`} rules={codeRules}>
          <Input disabled={editing} maxLength={48} placeholder="小写字母开头，创建后不可改" />
        </Form.Item>
      </div>
      <div className={service ? 'inline-form-row' : undefined}>
        <Form.Item name="owner" label={service ? '服务对接人' : '项目负责人'} rules={[noCredentials]}>
          <Input placeholder="姓名或团队（选填）" maxLength={96} />
        </Form.Item>
        {service && (
          <Form.Item name="contact" label="联系方式" rules={[noCredentials]}>
            <Input placeholder="联系群或邮箱（选填）" maxLength={128} />
          </Form.Item>
        )}
      </div>
      <Form.Item name="description" label="描述" rules={[noCredentials]}>
        <Input.TextArea rows={3} showCount maxLength={255} placeholder={`简述${name}的业务范围（选填）`} />
      </Form.Item>
      <span className="hint-text">请勿录入密码、令牌或密钥。</span>
    </>
  );
}

function RefreshButton({ loading, refresh }) {
  return (
    <Tooltip title="刷新">
      <Button aria-label="刷新" icon={<ReloadOutlined />} onClick={refresh} loading={loading} />
    </Tooltip>
  );
}

function DirectoryList({ data, can, resource, project, edit, mutate, navigate, refresh, loading }) {
  const { modal } = App.useApp();
  const { lg, sm } = Grid.useBreakpoint();
  const [view, setView] = useState(() => {
    try { return localStorage.getItem('toread:projects:view') === 'list' ? 'list' : 'grid'; }
    catch { return 'grid'; }
  });
  function changeView(next) {
    setView(next);
    try { localStorage.setItem('toread:projects:view', next); } catch { /* optional preference */ }
  }
  const [term, setTerm] = usePageState('term', '');
  const [status, setStatus] = usePageState('status');
  const [page, setPage] = usePageState('page', 1);
  const [projectPage, setProjectPage] = usePageState('projectPage', 1);
  const [shortcutPage, setShortcutPage] = usePageState('shortcutPage', 1);
  function filter(text, nextStatus) {
    setTerm(text);
    setStatus(nextStatus);
    setPage(1);
    setProjectPage(1);
    setShortcutPage(1);
  }
  const service = resource === 'services';
  const name = service ? '服务' : '项目';
  const { projects, services, entries } = data;
  const choices = projectOptions(projects);
  const projectNames = new Map(choices.map(item => [item.value, item.label]));
  const counts = new Map();
  if (!service && can('services.read')) {
    for (const item of services) counts.set(item.projectId, (counts.get(item.projectId) || 0) + 1);
  }
  const entryCounts = new Map();
  const canViewEntries = can('entries.read');
  const grid = !service && view === 'grid';
  const stats = service && canViewEntries ? serviceStats(services, entries) : new Map();
  if (canViewEntries && (!service || project)) {
    for (const item of entries) entryCounts.set(item.projectId, (entryCounts.get(item.projectId) || 0) + 1);
  }
  const viewEntries = item => (
    <button type="button" className="directory-name list-action resource-count-link" onClick={() => navigate(`/entries?projectId=${encodeURIComponent(item.id)}`, false, {})}>
      {entryCounts.get(item.id) || 0} 项资源
    </button>
  );
  const words = term.trim().toLowerCase().split(/\s+/);
  const canOpen = can('services.read');
  const searchServices = !service && canOpen;
  const matches = (...fields) => {
    const text = fields.join(' ').toLowerCase();
    return words.every(word => text.includes(word));
  };
  const matchingProjects = new Set(projects.filter(p => matches(p.name, p.code, p.description, p.owner)).map(p => p.id));
  const shortcuts = searchServices ? services.filter(s => matchingProjects.has(s.projectId)
    || matches(projectNames.get(s.projectId), s.name, s.code, s.description, s.owner, s.contact)) : [];
  const hitProjects = new Set(shortcuts.map(s => s.projectId));
  const rows = data[resource].filter(item => {
    if ((project && item.projectId !== project.id) || (status && item.status !== status)) return false;
    if (!service) return matchingProjects.has(item.id) || hitProjects.has(item.id);
    return matches(item.name, item.code, item.description, item.owner, item.contact, projectNames.get(item.projectId));
  });
  const open = item => service
    ? navigate(`/services?serviceId=${encodeURIComponent(item.id)}${project ? `&projectId=${encodeURIComponent(project.id)}` : ''}`, false, {})
    : navigate(serviceList(item.id), false, {});
  const serviceEntries = item => (
    <button type="button" className="directory-name list-action resource-count-link"
      onClick={() => navigate('/entries?serviceId=' + encodeURIComponent(item.id), false, { source: serviceList(project?.id) })}>
      {stats.get(item.id)?.count || 0} 项资源
    </button>
  );

  function confirm(action, item) {
    const deleting = action === 'delete';
    const enabling = item.status === 'disabled';
    const verb = deleting ? '删除' : enabling ? '启用' : '停用';
    const path = `/api/${resource}/${item.id}`;
    modal.confirm({
      title: `${verb}${name}`, content: `确定${verb}「${item.name}」？${deleting ? '删除后无法恢复。' : ''}`,
      okText: verb, okButtonProps: { danger: deleting },
      onOk: () => deleting ? mutate(path, 'DELETE', undefined, `${name}已删除`)
        : mutate(`${path}/status`, 'PATCH', { status: enabling ? 'enabled' : 'disabled' }, `${name}已${verb}`),
    });
  }

  const identity = item => (
    <div className="resource-cell">
      {service ? <ServiceSymbol item={item} /> : <span className="resource-icon-box"><ResourceIcon icon="project" /></span>}
      <div className="stack-cell">
        {canOpen ? (
          <button type="button" className="directory-name cell-title" onClick={() => open(item)} title={item.name}>{item.name}</button>
        ) : <span className="cell-title" title={item.name}>{item.name}</span>}
        <code className="code-text" title={item.code}>{item.code}</code>
      </div>
    </div>
  );
  const actions = item => (
    <div className="action-row">
      {canOpen && <Button type="link" onClick={() => open(item)}>{service ? '服务详情' : `查看服务 (${counts.get(item.id) || 0})`}</Button>}
      <CatalogRowActions item={item} resource={resource} can={can} edit={edit} confirm={confirm} hideEmpty={canOpen} />
    </div>
  );
  const owner = item => (
    <div className="stack-cell">
      <span title={item.owner}>{item.owner || '—'}</span>
      {service && item.contact && <span className="hint-text" title={item.contact}>{item.contact}</span>}
    </div>
  );
  const columns = lg ? [
    { title: `${name}名称 / 标识`, key: 'name', width: !service && canViewEntries ? '24%' : '28%', render: (_, item) => identity(item) },
    { title: service ? '所属项目' : '项目描述', key: 'summary', ellipsis: true, render: (_, item) =>
      (service ? projectNames.get(item.projectId) : item.description) || '—' },
    { title: service ? '关联资源' : '项目资源', key: 'entries', hidden: !canViewEntries, width: 106,
      render: (_, item) => service ? serviceEntries(item) : viewEntries(item) },
    { title: service ? '对接人' : '负责人', key: 'owner', hidden: service && !rows.some(s => s.owner || s.contact), width: '14%', render: (_, item) => owner(item) },
    { title: '状态', dataIndex: 'status', width: 80, render: value => <Status status={value} /> },
    { title: '操作', key: 'actions', width: service ? 162 : 185, render: (_, item) => actions(item) },
  ] : [
    { key: 'item', render: (_, item) => (
      <div className="directory-mobile">
        <div>{identity(item)}<Status status={item.status} /></div>
        <div>
          <span className="hint-text">{service ? projectNames.get(item.projectId) : item.description}</span>
          {canViewEntries && (service ? serviceEntries(item) : viewEntries(item))}
        </div>
        <div>{owner(item)}{actions(item)}</div>
      </div>
    ) },
  ];
  const noProject = service && !projects.some(item => item.status === 'enabled');
  const blocked = noProject || project?.status === 'disabled';
  const canCreate = can(`${resource}.create`);
  const filtered = term.trim() || status;
  const firstItem = !filtered && !blocked && canCreate;
  let emptyText = project ? '该项目暂无服务' : `暂无${name}`;
  if (filtered) emptyText = `没有匹配的${name}`;
  if (firstItem) emptyText = service ? '添加服务后，即可按环境维护仓库、监控和数据库。' : '先创建项目，再为项目添加服务。';
  return (
    <>
      {project && <div className="entry-context">
        {can('projects.read') && <Button type="link" icon={<ArrowLeftOutlined aria-hidden="true" />}
          onClick={() => navigate('/projects')}>返回项目列表</Button>}
        {canViewEntries && viewEntries(project)}
      </div>}
      <PageHeading title={service ? '服务管理' : '项目列表'}
        count={rows.length}
        actions={canCreate && <Button type="primary" disabled={blocked}
          icon={<PlusOutlined aria-hidden="true" />} onClick={() => edit()}>新建{name}</Button>} />
      {service && canCreate && blocked && (
        <Alert className="page-alert" showIcon type="info" message={noProject ? '请先创建或启用项目。' : '当前项目已停用，暂时无法新建服务。'}
          action={can('projects.read') && <Button size="small" onClick={() => navigate('/projects')}>项目列表</Button>} />
      )}
      <section className={service ? 'directory-list is-service-list surface' : 'directory-list is-project-list'}>
        <div className="table-toolbar">
          <Input prefix={<SearchOutlined />} allowClear value={term} onChange={event => filter(event.target.value, status)}
            placeholder={service ? '搜索服务、标识或对接人' : searchServices ? '搜索项目、服务、标识或负责人' :
              sm ? '搜索项目、标识或负责人' : '搜索项目'} aria-label={searchServices ? '搜索项目或服务' : `搜索${name}`} />
          {service && <Select allowClear showSearch optionFilterProp="label" options={choices}
            placeholder="全部项目" aria-label="按项目筛选" value={project?.id}
            onChange={id => navigate(serviceList(id), false, { term, status })} />}
          <Select className="directory-status" allowClear value={status} onChange={value => filter(term, value)} options={statusOptions}
            placeholder="全部状态" aria-label="按状态筛选" />
          {!service && <div className="view-switch" role="group" aria-label="项目视图">
            <Tooltip title="卡片视图"><button type="button" aria-label="卡片视图" aria-pressed={grid}
              onClick={() => changeView('grid')}><AppstoreOutlined /></button></Tooltip>
            <Tooltip title="列表视图"><button type="button" aria-label="列表视图" aria-pressed={!grid}
              onClick={() => changeView('list')}><UnorderedListOutlined /></button></Tooltip>
          </div>}
          <RefreshButton refresh={refresh} loading={loading} />
        </div>
        {grid && rows.length ? <ProjectIndex rows={rows} projects={projects}
          page={projectPage} setPage={setProjectPage}
          can={can} navigate={navigate} edit={edit} confirm={confirm} counts={counts} entryCounts={entryCounts} />
          : <div className={service ? undefined : 'surface'}>
              <Table rowKey="id" tableLayout="fixed" columns={columns} showHeader={Boolean(lg)} dataSource={rows} loading={loading}
                size="middle" pagination={{ hideOnSinglePage: true, pageSize: 20, size: 'small', showSizeChanger: false,
                  current: Math.min(page, Math.max(1, Math.ceil(rows.length / 20))), onChange: setPage }}
                locale={{ emptyText: (
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText}>
                    {firstItem && <Button onClick={() => edit()}>创建首个{name}</Button>}
                    {filtered && <Button onClick={() => filter('', undefined)}>清空筛选</Button>}
                  </Empty>
                ) }} />
        </div>}
        {searchServices && (grid || term.trim()) && (
          <ServiceShortcuts services={shortcuts} entries={entries} navigate={navigate} page={shortcutPage}
            setPage={setShortcutPage} readEntries={canViewEntries} names={new Map(rows.map(p => [p.id, p.name]))} />
        )}
      </section>
    </>
  );
}

function ResourceInfo({ item, paused, can, refresh, options }) {
  const disabled = paused || item.status !== 'enabled';
  const fields = [
    ['应用标识', item.kind !== 'k8s' && item.applicationId], ['模型名称', item.modelNames],
    ['连接地址', endpoint(item)], ['库名', item.databaseNames], ['连接串', connectionUri(item)],
    ['命令行连接', item.connectionCommand], ['连接方式', item.connectionMethod],
    ['账号别名', item.accountAlias], ['密码管理器条目名', item.credentialRef],
    ['对接人', item.owner], ['联系方式', item.contact],
  ].filter(([, value]) => value);
  return (
    <div className="service-resource-info">
      {item.kind === 'k8s' ? <ApplicationAccess item={item} disabled={disabled} />
        : item.url && safeLink(item.url) && <DetailLink title="资源链接" value={item.url} disabled={disabled} />}
      {fields.length > 0 && (
        <dl>{fields.map(([title, value]) => (
          <div key={title}>
            <dt>{title}</dt>
            <dd>{title === '连接方式' ? value : <ResourceValue title={title} value={value} disabled={disabled} />}</dd>
          </div>
        ))}</dl>
      )}
      <ResourceCredentials item={item} environments={options.environment} can={can} disabled={disabled} refresh={refresh} />
    </div>
  );
}

const groupPageSize = 5;

function ResourceGroup({ kind, items, order, options, paused, can, refresh, view = {}, update }) {
  const { open = true, expandedId, page = 1 } = view;
  const compact = items.length > 2;
  const current = Math.min(page, Math.ceil(items.length / groupPageSize));
  const start = (current - 1) * groupPageSize;
  const Icon = Object.hasOwn(icons, kind) ? icons[kind] : LinkOutlined;
  return (
    <section className="surface service-group" style={{ '--group-order': order }}>
      <h2>
        <button type="button" className="section-heading" aria-expanded={open} onClick={() => update({ ...view, open: !open })}>
          <span className={`resource-icon-box entry-${Icon === LinkOutlined ? 'link' : kind}`}><Icon /></span>
          {label(options.resource_type, kind)}
          <span className="hint-text">{items.length} 项</span>
          {open ? <DownOutlined /> : <RightOutlined />}
        </button>
      </h2>
      {open && items.slice(start, start + groupPageSize).map(item => {
        const expanded = !compact || item.id === expandedId;
        const heading = (
          <>
            <strong className="cell-title">{item.name}</strong>
            <EnvironmentTag value={item.environment} options={options.environment} />
            {!item.serviceId && <span className="service-env">项目共用</span>}
            {item.engine && <span className="hint-text">{label(options.database_engine, item.engine)}</span>}
            {item.status !== 'enabled' && <Status status={item.status} />}
          </>
        );
        const direct = !paused && item.status === 'enabled' && item.kind !== 'database' && safeLink(item.url);
        const summary = item.databaseNames || item.applicationId || item.modelNames || item.host;
        return (
          <article className={`service-resource list-body${kind === 'k8s' ? ' service-application' : ''}`} key={item.id}>
            {compact ? (
              <div className="resource-inline">
                <button type="button" aria-expanded={expanded} className="resource-toggle"
                  onClick={() => update({ ...view, expandedId: expanded ? null : item.id })}>
                  <span className="resource-heading">{heading}</span>
                  {expanded ? <DownOutlined /> : <RightOutlined />}
                  {!expanded && summary && <span className="resource-summary hint-text">{summary}</span>}
                </button>
                {!expanded && direct && <Tooltip title="在新窗口打开">
                  <a className="resource-open" href={item.url} target="_blank" rel="noopener noreferrer"
                    aria-label={'打开' + item.name}><ExportOutlined /></a>
                </Tooltip>}
              </div>
            ) : <h3 className="resource-heading">{heading}</h3>}
            {expanded && <ResourceInfo item={item} options={options} paused={paused} can={can} refresh={refresh} />}
          </article>
        );
      })}
      {open && items.length > groupPageSize && (
        <Pagination simple={{ readOnly: true }} size="small" className="resource-pagination" current={current}
          total={items.length} pageSize={groupPageSize} onChange={value => update({ page: value })} />
      )}
    </section>
  );
}

function ServiceResources({ data, service, paused, create, can, refresh, selection, setSelection, term, setTerm }) {
  const { entries, options } = data;
  const [groupViews, setGroupViews] = usePageState('groupViews', {});
  const list = useRef(null);
  function filter(filters, text = term) {
    if (list.current?.getBoundingClientRect().top < 58) list.current.scrollIntoView({ block: 'start' });
    setGroupViews({});
    setSelection(filters);
    setTerm(text);
  }
  const related = entries.filter(item => item.projectId === service.projectId
    && (item.serviceId === service.id || item.serviceId === ''));
  if (!related.length) {
    return (
      <section className="surface empty-page">
        <Empty description={create ? '还没有关联资源。可以先添加代码仓库、监控或数据库。' : '该服务暂无资源'}>
          {create && <Button type="primary" onClick={create}>前往添加资源</Button>}
        </Empty>
      </section>
    );
  }
  const environments = options.environment.filter(option =>
    option.status === 'enabled' || related.some(item => item.environment === option.value));
  const selected = selection.environment || '';
  const kindsAvailable = options.resource_type.filter(option => related.some(item => item.kind === option.value));
  const visible = related.filter(item => (!selection.kind || selection.kind === item.kind)
    && matchesEnvironment(item, selected) && matchesEntry(item, options, term));
  const shared = visible.filter(item => item.environment === 'shared').length;
  const groups = new Map();
  for (const item of visible) {
    if (!groups.has(item.kind)) groups.set(item.kind, []);
    groups.get(item.kind).push(item);
  }
  const priority = ['repository', 'platform', 'k8s', 'database', 'ai_application', 'security_audit'];
  const kinds = [...new Set([...priority, ...options.resource_type.map(option => option.value), ...groups.keys()])]
    .filter(kind => groups.has(kind));
  function group(kind) {
    return (
      <ResourceGroup key={kind} kind={kind} order={kinds.indexOf(kind)} items={groups.get(kind)}
        view={groupViews[kind]} update={view => setGroupViews(current => ({ ...current, [kind]: view }))}
        options={options} paused={paused} can={can} refresh={refresh} />
    );
  }
  const left = [];
  const right = [];
  let balance = 0;
  for (const kind of kinds) {
    const onLeft = groups.has('k8s') && ['repository', 'platform', 'k8s'].includes(kind) ? kind !== 'k8s' : balance <= 0;
    (onLeft ? left : right).push(kind);
    const count = groups.get(kind).length;
    const weight = count > 2 ? 1 : kind === 'database' ? 4 : ['ai_application', 'security_audit'].includes(kind) ? 2 : 1;
    balance += (onLeft ? 1 : -1) * (Math.min(count, groupPageSize) * weight + 1);
  }
  return (
    <div ref={list} className="service-browser">
      <div className="service-environments">
        <EnvironmentSwitch label="选择环境" options={environments} value={selected}
          onChange={environment => filter({ ...selection, environment })} />
        {(kindsAvailable.length > 1 || selection.kind) && (
          <Select allowClear showSearch optionFilterProp="label" aria-label="按资源类型筛选" placeholder="全部资源类型"
            options={kindsAvailable} value={selection.kind} onChange={kind => filter({ ...selection, kind })} />
        )}
        {(related.length > groupPageSize || term) && (
          <Input prefix={<SearchOutlined />} aria-label="搜索服务资源" allowClear
            placeholder="搜索资源、库名、模型或地址" value={term} onChange={event => filter(selection, event.target.value)} />
        )}
        <span className="hint-text" aria-live="polite">
          共 {visible.length} 项资源{selected !== 'shared' && shared > 0 && `，含通用 ${shared} 项`}
        </span>
      </div>
      {visible.length ? (
        <div className="service-groups" key={JSON.stringify([selected, selection.kind, term])}>
          {left.length > 0 && <div>{left.map(group)}</div>}
          {right.length > 0 && <div>{right.map(group)}</div>}
        </div>
      ) : (
        <section className="surface empty-page">
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={term || selection.kind ? '没有匹配的资源' : '当前环境暂无资源'}>
            <Button onClick={() => filter({}, '')}>清空筛选</Button>
          </Empty>
        </section>
      )}
    </div>
  );
}

function ServiceDetail({ data, project, service, can, navigate, back, backLabel, edit, refresh, loading, search }) {
  const paused = project.status !== 'enabled' || service.status !== 'enabled';
  const [selection, setSelection] = usePageState('selection', {});
  const [term, setTerm] = usePageState('term', '');
  const manage = () => navigate(`/entries?serviceId=${encodeURIComponent(service.id)}`, false,
    { source: '/services' + search, selection, term });
  return (
    <div className="service-detail">
      <div className="service-context">
        <Button type="link" className="directory-back" icon={<ArrowLeftOutlined aria-hidden="true" />} onClick={back}>{backLabel}</Button>
        <RightOutlined />
        <button type="button" onClick={() => navigate(serviceList(project.id))}>{project.name}</button>
      </div>
      <div className="page-heading">
        <div>
          <div className="service-title">
            <ServiceSymbol item={service} />
            <h1 className="page-title">{service.name}</h1>
            <code className="code-text">{service.code}</code>
            <Status status={service.status} />
          </div>
          {service.description && <p className="page-description">{service.description}</p>}
          {(service.owner || service.contact) && <div className="service-owner">
            <UserOutlined /> 服务对接人
            <strong>{service.owner || '暂未填写'}</strong>
            <Address title="联系方式" value={service.contact} disabled={paused} />
          </div>}
        </div>
        <div className="page-heading-actions">
          <RefreshButton refresh={refresh} loading={loading} />
          {can('services.update') && <Button onClick={() => edit(service)}>编辑服务</Button>}
          {can('entries.read') && (
            <Button type="primary" onClick={manage}>
              {can('entries.create') || can('entries.update') ? '管理资源' : '资源列表'}
            </Button>
          )}
        </div>
      </div>
      {paused && <Alert type="warning" className="page-alert" showIcon
        message={`${project.status !== 'enabled' ? '所属项目' : '服务'}已停用，资源仅供查看，无法打开或复制。`} />}
      {can('entries.read') ? <ServiceResources data={data} service={service} paused={paused} can={can} refresh={refresh}
        term={term} setTerm={setTerm} selection={selection} setSelection={setSelection}
        create={!paused && can('entries.create') && manage} />
        : <Alert type="info" showIcon message="当前账号没有项目资源查看权限。" />}
    </div>
  );
}

function DirectoryPage(props) {
  const { data, resource, search, can, navigate, mutate } = props;
  const [editor, setEditor] = useState(null);
  const edit = item => setEditor({ item });
  const isService = resource === 'services';
  const params = new URLSearchParams(search);
  const projectId = isService && params.get('projectId');
  const serviceId = isService && params.get('serviceId');
  const service = serviceId && data.services.find(item => item.id === serviceId);
  const project = data.projects.find(item => item.id === (service?.projectId || projectId));
  const [source] = usePageState('source');
  const fromProjects = source === '/projects' && can('projects.read');
  const fromEntries = source?.startsWith('/entries') && can('entries.read');
  const back = () => navigate(fromProjects || fromEntries ? source : serviceList(projectId));
  const backLabel = fromProjects ? '返回项目列表' : fromEntries ? '返回项目资源' : '返回服务列表';
  if (!can(`${resource}.read`)) return <Alert showIcon type="warning" message="当前账号没有查看权限。" />;
  if ((serviceId && (!service || !project)) || (projectId && project?.id !== projectId)) {
    return (
      <section className="surface empty-page">
        <Empty description={`${serviceId ? '服务' : '项目'}不存在或已移除`}>
          <Button onClick={() => navigate('/services')}>返回服务列表</Button>
        </Empty>
      </section>
    );
  }
  return (
    <>
      {service ? <ServiceDetail key={service.id} {...props} project={project} service={service} back={back} backLabel={backLabel} edit={edit} />
        : <DirectoryList {...props} project={project} edit={edit} />}
      {editor && (
        <FormDialog editor={editor} name={isService ? '服务' : '项目'} resource={resource} width={560}
          initialValues={editor.item || { projectId: project?.id }} close={() => setEditor(null)} mutate={mutate}
          onSaved={saved => {
            if (isService && !editor.item && project && saved.projectId !== project.id) navigate(serviceList(saved.projectId));
          }}>
          {() => <DirectoryFields projects={data.projects} service={isService} editing={Boolean(editor.item)} />}
        </FormDialog>
      )}
    </>
  );
}

export function ProjectPage(props) {
  return <DirectoryPage {...props} resource="projects" />;
}

export function ServicePage(props) {
  return <DirectoryPage key={props.search} {...props} resource="services" />;
}
