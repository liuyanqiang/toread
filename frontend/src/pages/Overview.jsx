import { useEffect, useState } from 'react';
import { usePageState } from '../PageMemory';
import {
  Button, Descriptions, Drawer, Empty, Grid, Input, Pagination, Segmented, Select, Skeleton, Table, Tooltip, Typography,
} from 'antd';
import { ArrowRightOutlined, ReloadOutlined, RightOutlined, SearchOutlined } from '@ant-design/icons';
import { request } from '../api';
import { formatDate, PageHeading, ResourceIcon } from '../ui';
import './overview.css';

const directory = [
  { key: 'projects', label: '项目' },
  { key: 'services', label: '服务' },
  { key: 'entries', label: '资源' },
];

function distribution(items, field, options = []) {
  const totals = new Map();
  const labels = new Map(options.map(({ value, label }) => [value, label]));
  for (const item of items) {
    const key = item[field];
    totals.set(key, (totals.get(key) || 0) + 1);
  }
  return Array.from(totals, ([key, count]) => ({ key, count, label: labels.get(key) || key || '未分类' }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, 'zh-CN'));
}

// Keep only totals and dictionary labels in dashboard state.
function summarize(source, result, keys) {
  const counts = Object.fromEntries(keys.map(key => [key, result[key]?.length]));
  if (source === 'entries') {
    return {
      counts,
      kind: distribution(result.entries, 'kind', result.options.resource_type),
      environment: distribution(result.entries, 'environment', result.options.environment),
    };
  }
  return {
    counts,
    status: distribution(result[source], 'status', [
      { value: 'enabled', label: '启用' }, { value: 'disabled', label: '停用' },
    ]),
  };
}

function DirectorySummary({ links, data, navigate }) {
  const { key: source, label: sourceLabel } = links.at(-1);
  const scope = links.map(({ key }) => key).join(',');
  const [summary, setSummary] = useState(null);
  const [field, setField] = usePageState('field', 'kind');
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let active = true;
    setSummary(null);
    request(`/api/${source}`)
      .then(result => { if (active) setSummary(summarize(source, result, scope.split(','))); })
      .catch(() => { if (active) setSummary({ failed: true }); });
    return () => { active = false; };
  }, [source, scope, data, retry]);

  const byResource = source === 'entries';
  const groups = summary?.[byResource ? field : 'status'];
  const max = groups?.[0]?.count;
  return (
    <section className="surface workbench-directory">
      <div className="workbench-links">
        {links.map(({ key, label }) => (
          <button key={key} type="button" onClick={() => navigate(`/${key}`)}>
            <ResourceIcon path={`/${key}`} />
            {label}
            <strong>{summary?.counts?.[key] ?? '—'}</strong>
            <ArrowRightOutlined />
          </button>
        ))}
      </div>
      <div className="workbench-heading">
        <h2>{byResource ? '资源分布' : `${sourceLabel}状态`}</h2>
        {byResource && <Segmented size="small" value={field} onChange={setField}
          options={[{ label: '按类型', value: 'kind' }, { label: '按环境', value: 'environment' }]} />}
      </div>
      <div className="workbench-chart" aria-live="polite">
        {!summary && <Skeleton active title={false} paragraph={{ rows: 3 }} />}
        {summary?.failed && <div className="workbench-message">暂时无法加载统计
          <Button type="link" size="small" onClick={() => setRetry(value => value + 1)}>重试</Button>
        </div>}
        {groups?.length === 0 && <div className="workbench-message">暂无{sourceLabel}记录</div>}
        {groups?.length > 0 && (
          <ul className={groups.length <= 4 ? 'is-short' : undefined}>
            {groups.map(({ key, label, count }) => (
              <li key={key}>
                <span title={label}>{label}</span>
                <span className="workbench-track" aria-hidden="true"><i style={{ width: `${100 * count / max}%` }} /></span>
                <strong>{count}</strong>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function systemLinks(can, counts) {
  const catalog = [can('menus.read') && `${counts.menus} 个菜单`, can('modules.read') && `${counts.modules} 个模块`];
  return [
    can('admins.read') && { path: '/admins', label: '管理员', info: `${counts.admins} 人` },
    can('roles.read') && { path: '/roles', label: '角色管理', info: `${counts.roles} 个角色` },
    catalog.some(Boolean) && {
      path: can('menus.read') ? '/menus' : '/modules', label: '菜单与模块', info: catalog.filter(Boolean).join(' · '),
    },
    can('dictionaries.read') && { path: '/dictionaries', label: '数据字典' },
  ].filter(Boolean);
}

export function OverviewPage({ data, can, navigate, refresh, loading }) {
  const links = directory.filter(({ key }) => can(`${key}.read`));
  const system = systemLinks(can, data.counts);
  const canReadAudit = can('audit.read');

  return (
    <>
      <PageHeading title="工作台" actions={<Button icon={<ReloadOutlined />} loading={loading} onClick={refresh}>刷新</Button>} />
      <div className="workbench">
        {(links.length > 0 || system.length > 0) && (
          <div className={links.length && system.length ? 'workbench-panels' : undefined}>
            {links.length > 0 && <DirectorySummary key={links.at(-1).key} links={links} data={data} navigate={navigate} />}
            {system.length > 0 && (
              <section className="surface workbench-system">
                <div className="workbench-heading"><h2>系统管理</h2></div>
                {system.map(({ path, label, info }) => (
                  <button key={path} type="button" onClick={() => navigate(path)}>
                    <ResourceIcon path={path} />{label}<span>{info}</span><RightOutlined />
                  </button>
                ))}
              </section>
            )}
          </div>
        )}
        {canReadAudit && (
          <section className="surface">
            <div className="workbench-heading">
              <h2>最近操作</h2>
              <Button type="text" size="small" icon={<ArrowRightOutlined />} iconPosition="end" onClick={() => navigate('/audit')}>查看全部</Button>
            </div>
            <AuditRecords rows={data.activities} />
          </section>
        )}
        {!links.length && !system.length && !canReadAudit && (
          <section className="surface empty-page">
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前账号暂无可查看的资源" />
          </section>
        )}
      </div>
    </>
  );
}

function AuditAction({ action }) {
  const tone = action === '启用' ? 'enabled' : /^(删除|停用|清除)/.test(action) ? 'danger' : '';
  return <span className="audit-action" data-tone={tone}>{action}</span>;
}

function AuditRecords({ rows, loading, filtered, reset }) {
  const { lg } = Grid.useBreakpoint();
  const [selected, setSelected] = useState(null);
  const detail = {
    title: '详情', key: 'detail', width: 72, align: 'right',
    render: (_, row) => <Button type="link" size="small" onClick={() => setSelected(row)}
      aria-label={`查看${row.target}的操作详情`}>查看</Button>,
  };
  const columns = lg ? [
    { title: '操作时间', dataIndex: 'createdAt', width: 177, render: value => <time className="hint-text" dateTime={value}>{formatDate(value, true)}</time> },
    { title: '操作人', dataIndex: 'actor', width: '16%', ellipsis: true },
    { title: '操作', dataIndex: 'action', width: 134, render: value => <AuditAction action={value} /> },
    { title: '资源类型', dataIndex: 'resource', width: 100, ellipsis: true },
    { title: '操作对象', dataIndex: 'target', ellipsis: true, render: value => <strong className="cell-title">{value}</strong> },
    detail,
  ] : [{
    title: '操作记录', key: 'record', render: (_, row) => (
      <div className="audit-compact hint-text">
        <div><AuditAction action={row.action} /><strong className="cell-title" title={row.target}>{row.target}</strong></div>
        <div><span>{row.actor}</span> · {row.resource}</div>
        <time dateTime={row.createdAt}>{formatDate(row.createdAt, true)}</time>
      </div>
    ),
  }, detail];

  return (
    <>
      <Table className="audit-records" columns={columns} dataSource={rows} rowKey="id" size="middle" loading={loading}
        tableLayout="fixed" pagination={false} locale={{ emptyText: (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={filtered ? '没有匹配的操作记录' : '暂无操作记录'}>
            {filtered && <Button size="small" onClick={reset}>清空筛选</Button>}
          </Empty>
        ) }} />
      <Drawer title="操作详情" width="min(440px, 100vw)" open={Boolean(selected)} onClose={() => setSelected(null)}>
        {selected && (
          <Descriptions className="audit-inspector" column={1} colon={false} items={[
            { key: 'action', label: '操作', children: <AuditAction action={selected.action} /> },
            { key: 'actor', label: '操作人', children: selected.actor },
            { key: 'createdAt', label: '操作时间', children: formatDate(selected.createdAt, true) },
            { key: 'resource', label: '资源类型', children: selected.resource },
            { key: 'target', label: '操作对象', children: selected.target },
            { key: 'detail', label: '变更说明', children: selected.detail || '—' },
            { key: 'id', label: '日志编号', children: <Typography.Text copyable>{selected.id}</Typography.Text> },
          ]} />
        )}
      </Drawer>
    </>
  );
}

export function AuditPage({ data, refresh, loading }) {
  const [search, setSearch] = usePageState('search', '');
  const [action, setAction] = usePageState('action', undefined);
  const [resource, setResource] = usePageState('resource', undefined);
  const [page, setPage] = usePageState('page', 1);
  const [pageSize, setPageSize] = usePageState('pageSize', 10);

  const term = search.trim().toLocaleLowerCase();
  const filtered = Boolean(term || action || resource);
  const rows = data.filter(row => (
    (!action || row.action === action) && (!resource || row.resource === resource) &&
    [row.actor, row.action, row.resource, row.target, row.detail].some(value => value.toLocaleLowerCase().includes(term))
  ));
  const current = Math.min(page, Math.max(1, Math.ceil(rows.length / pageSize)));
  const start = (current - 1) * pageSize;
  const options = field => Array.from(new Set(data.map(row => row[field])))
    .sort((left, right) => left.localeCompare(right, 'zh-CN')).map(value => ({ label: value, value }));

  function reset() {
    setSearch('');
    setAction(undefined);
    setResource(undefined);
    setPage(1);
  }

  return (
    <>
      <PageHeading title="操作日志" count={data.length} />
      <section className="surface audit-log">
        <div className="table-toolbar">
          <div className="table-filters">
            <Input className="table-search" prefix={<SearchOutlined />} allowClear value={search} aria-label="搜索操作人、对象或详情"
              placeholder="搜索操作人、对象或详情" onChange={event => { setSearch(event.target.value); setPage(1); }} />
            <Select className="table-filter" placeholder="全部操作" allowClear aria-label="按操作筛选"
              value={action} options={options('action')} onChange={value => { setAction(value); setPage(1); }} />
            <Select className="table-filter" placeholder="全部资源" allowClear aria-label="按资源类型筛选"
              value={resource} options={options('resource')} onChange={value => { setResource(value); setPage(1); }} />
            {filtered && <Button type="text" size="small" onClick={reset}>重置</Button>}
          </div>
          <Tooltip title="刷新列表">
            <Button icon={<ReloadOutlined />} aria-label="刷新列表" loading={loading} onClick={refresh} />
          </Tooltip>
        </div>
        <AuditRecords rows={rows.slice(start, start + pageSize)} loading={loading} filtered={filtered} reset={reset} />
        <div className="table-footer">
          <span className="hint-text">{rows.length ? `显示第 ${start + 1}–${Math.min(start + pageSize, rows.length)} 条，共 ${rows.length} 条` : '共 0 条'}</span>
          <Pagination current={current} total={rows.length} pageSize={pageSize} pageSizeOptions={[10, 20, 50]} size="small" showSizeChanger
            onChange={(nextPage, nextSize) => { setPage(nextSize === pageSize ? nextPage : 1); setPageSize(nextSize); }} />
        </div>
      </section>
    </>
  );
}
