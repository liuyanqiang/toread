import { useState } from 'react';
import { Button, Descriptions, Drawer, Empty, Input, Pagination, Select, Table, Tag, Tooltip } from 'antd';
import { ArrowRightOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { formatDate, PageHeading, ResourceIcon } from '../ui';

const resources = [
  { key: 'admins', name: '管理员', path: '/admins' },
  { key: 'roles', name: '角色', path: '/roles' },
  { key: 'modules', name: '模块', path: '/modules' },
  { key: 'menus', name: '菜单', path: '/menus' },
];

const actionColors = {
  新建: 'green', 启用: 'green', 编辑: 'blue', 分配角色: 'purple', 配置权限: 'purple', 删除: 'red', 停用: 'orange',
};

const auditColumns = [
  { title: '操作人', dataIndex: 'actor', width: 126, ellipsis: true },
  { title: '操作', dataIndex: 'action', width: 112, render: value => <Tag color={actionColors[value]} bordered={false}>{value}</Tag> },
  { title: '资源类型', dataIndex: 'resource', width: 112 },
  { title: '操作对象', dataIndex: 'target', ellipsis: true },
  { title: '操作时间', dataIndex: 'createdAt', width: 172, render: value => formatDate(value, true) },
];

export function OverviewPage({ data, can, navigate }) {
  const available = resources.filter(resource => can(`${resource.key}.read`));
  const catalogPath = can('menus.read') ? '/menus' : can('modules.read') ? '/modules' : null;
  const canReadAudit = can('audit.read');

  return (
    <>
      <PageHeading title="工作台" description="查看管理资源与近期操作，快速进入常用页面。" />
      {available.length > 0 && (
        <div className="overview-grid">
          {available.map(({ key, name, path }) => (
            <section className="overview-card surface" key={key}>
              <div className="overview-card-top">
                <span>{name}总数</span>
                <span className="resource-icon-box" aria-hidden="true"><ResourceIcon path={path} /></span>
              </div>
              <div className="overview-number">{data.counts?.[key] ?? '—'}</div>
            </section>
          ))}
        </div>
      )}
      {available.length > 0 && (
        <section className="surface" style={{ marginBottom: 22 }}>
          <div className="section-heading"><h2>常用入口</h2></div>
          <div className="table-toolbar">
            <div className="overview-actions">
              {available.filter(({ key }) => key === 'admins' || key === 'roles').map(({ key, name, path }) => (
                <Button key={key} icon={<ResourceIcon path={path} />} onClick={() => navigate(path)}>{name}管理</Button>
              ))}
              {catalogPath && (
                <Button icon={<ResourceIcon icon="menu" />} onClick={() => navigate(catalogPath)}>菜单与模块</Button>
              )}
            </div>
          </div>
        </section>
      )}
      {canReadAudit && (
        <section className="surface">
          <div className="section-heading">
            <h2>近期操作</h2>
            <Button type="text" size="small" icon={<ArrowRightOutlined />} iconPosition="end" onClick={() => navigate('/audit')}>查看日志</Button>
          </div>
          <Table columns={auditColumns} dataSource={data.activities} rowKey="id" size="middle" pagination={false}
            scroll={{ x: 620 }} locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无操作记录" /> }} />
        </section>
      )}
      {!available.length && !canReadAudit && (
        <section className="surface empty-page">
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="当前账号暂无可查看的资源" />
        </section>
      )}
    </>
  );
}

export function AuditPage({ data, refresh, loading }) {
  const [search, setSearch] = useState('');
  const [action, setAction] = useState(undefined);
  const [resource, setResource] = useState(undefined);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [selected, setSelected] = useState(null);
  const [detailOpen, setDetailOpen] = useState(false);

  const term = search.trim().toLocaleLowerCase();
  const rows = data.filter(row => (
    (!action || row.action === action) && (!resource || row.resource === resource) &&
    [row.actor, row.target, row.detail].some(value => value.toLocaleLowerCase().includes(term))
  ));
  const current = Math.min(page, Math.max(1, Math.ceil(rows.length / pageSize)));
  const start = (current - 1) * pageSize;
  const options = field => Array.from(new Set(data.map(row => row[field])))
    .sort((left, right) => left.localeCompare(right, 'zh-CN')).map(value => ({ label: value, value }));

  function showDetail(row) {
    setSelected(row);
    setDetailOpen(true);
  }

  const columns = [...auditColumns, {
    title: '详情', key: 'detail', width: 76,
    render: (_, row) => <Button type="link" size="small" onClick={() => showDetail(row)} aria-label={`查看${row.target}的操作详情`}>查看</Button>,
  }];

  return (
    <>
      <PageHeading title="操作日志" description="查看管理员登录、资源变更与权限配置记录。" />
      <section className="surface">
        <div className="table-toolbar">
          <div className="table-filters">
            <Input className="table-search" prefix={<SearchOutlined />} allowClear value={search} aria-label="搜索操作人、对象或详情"
              placeholder="搜索操作人、对象或详情" onChange={event => { setSearch(event.target.value); setPage(1); }} />
            <Select className="table-filter" style={{ width: 132 }} placeholder="全部操作" allowClear aria-label="按操作筛选"
              value={action} options={options('action')} onChange={value => { setAction(value); setPage(1); }} />
            <Select className="table-filter" style={{ width: 132 }} placeholder="全部资源" allowClear aria-label="按资源类型筛选"
              value={resource} options={options('resource')} onChange={value => { setResource(value); setPage(1); }} />
          </div>
          <Tooltip title="刷新列表">
            <Button icon={<ReloadOutlined />} aria-label="刷新列表" loading={loading} onClick={refresh} />
          </Tooltip>
        </div>
        <Table columns={columns} dataSource={rows.slice(start, start + pageSize)} rowKey="id" size="middle" loading={loading}
          pagination={false} scroll={{ x: 690 }} locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE}
            description={data.length ? '没有匹配的操作记录' : '暂无操作记录'} /> }} />
        <div className="table-footer">
          <span className="hint-text">{rows.length ? `显示第 ${start + 1}–${Math.min(start + pageSize, rows.length)} 条，共 ${rows.length} 条` : '共 0 条'}</span>
          <Pagination current={current} total={rows.length} pageSize={pageSize} pageSizeOptions={[10, 20, 50]} size="small" showSizeChanger
            onChange={(nextPage, nextSize) => { setPage(nextSize === pageSize ? nextPage : 1); setPageSize(nextSize); }} />
        </div>
      </section>
      <Drawer title="操作详情" width="min(460px, 100vw)" open={detailOpen} onClose={() => setDetailOpen(false)}
        afterOpenChange={open => { if (!open) setSelected(null); }}>
        {selected && (
          <Descriptions className="audit-detail" column={1} bordered size="small" items={[
            { key: 'actor', label: '操作人', children: selected.actor },
            { key: 'action', label: '操作', children: <Tag color={actionColors[selected.action]} bordered={false}>{selected.action}</Tag> },
            { key: 'resource', label: '资源类型', children: selected.resource },
            { key: 'target', label: '操作对象', children: selected.target },
            { key: 'createdAt', label: '操作时间', children: formatDate(selected.createdAt, true) },
            { key: 'detail', label: '变更说明', children: selected.detail || '—' },
          ]} />
        )}
      </Drawer>
    </>
  );
}
