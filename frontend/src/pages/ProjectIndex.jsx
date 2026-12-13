import { Button, Pagination, Tooltip } from 'antd';
import {
  ApiOutlined, ApartmentOutlined, ArrowRightOutlined, AuditOutlined, BranchesOutlined, CloudServerOutlined,
  DatabaseOutlined, DeploymentUnitOutlined, MobileOutlined, RightOutlined, UserOutlined, VideoCameraOutlined,
} from '@ant-design/icons';
import { ResourceIcon, Status } from '../ui';
import { CatalogRowActions } from './Catalog';
import blueRange from '../art/sierra.webp';
import redRange from '../art/mesa.webp';
import greenRange from '../art/lake.webp';

const ranges = [blueRange, redRange, greenRange];
const symbols = [
  [/video.*review|审核/i, AuditOutlined, 'amber'],
  [/video|视频/i, VideoCameraOutlined, 'purple'],
  [/profile|画像/i, UserOutlined, 'teal'],
  [/algorithm|推荐/i, DeploymentUnitOutlined, 'blue'],
  [/app|移动端/i, MobileOutlined, 'slate'],
  [/api|接口/i, ApiOutlined, 'rust'],
];

export function ServiceSymbol({ item }) {
  const [, Icon, tone] = symbols.find(([pattern]) => pattern.test(item.code + ' ' + item.name)) || [null, ApartmentOutlined, 'slate'];
  return <span className={'service-symbol symbol-' + tone}><Icon /></span>;
}

export function serviceStats(services, entries) {
  const map = new Map();
  const shared = new Map();
  for (const item of entries) {
    const target = item.serviceId ? map : shared;
    const id = item.serviceId || item.projectId;
    const stats = target.get(id) || { count: 0 };
    stats.count++;
    stats[item.kind] = (stats[item.kind] || 0) + 1;
    target.set(id, stats);
  }
  for (const service of services) {
    const common = shared.get(service.projectId);
    if (!common) continue;
    const stats = map.get(service.id) || {};
    for (const [key, value] of Object.entries(common)) stats[key] = (stats[key] || 0) + value;
    map.set(service.id, stats);
  }
  return map;
}

function ProjectCover({ project, art, counts, can, navigate, edit, confirm }) {
  const { name, code, id, description, owner } = project;
  const query = '?projectId=' + encodeURIComponent(id);
  const openServices = () => navigate('/services' + query, false, {});
  const openResources = () => navigate('/entries' + query, false, {});
  const go = can('services.read') ? openServices : can('entries.read') ? openResources : null;
  return (
    <article className="project-cover surface">
      <div className="cover-scene" style={{ backgroundImage: 'url(' + art + ')' }}>
        {go ? <button type="button" title={name} className="cover-title" onClick={go}>{name}</button>
          : <h2 className="cover-title" title={name}>{name}</h2>}
        <code className="code-text" title={code}>{code}</code>
        {description && <p title={description}>{description}</p>}
      </div>
      <div className="cover-info">
        <Status status={project.status} />
        {owner && <span className="cover-owner" title={'负责人 · ' + owner}><UserOutlined /> {owner}</span>}
        <CatalogRowActions resource="projects" item={project} can={can} edit={edit} confirm={confirm} hideEmpty />
      </div>
      {(can('services.read') || can('entries.read')) && <div className="cover-links">
        {can('services.read') && <button type="button" onClick={openServices}>
          <ResourceIcon icon="service" />服务 <b>{counts.services}</b><RightOutlined />
        </button>}
        {can('entries.read') && <button type="button" onClick={openResources}>
          <ResourceIcon icon="folder" />资源 <b>{counts.entries}</b><RightOutlined />
        </button>}
      </div>}
    </article>
  );
}

const categoryColumns = [
  ['repository', BranchesOutlined, '仓库'], ['database', DatabaseOutlined, '数据库'], ['k8s', CloudServerOutlined, 'K8s'],
];

export function ServiceShortcuts({ services, entries, names, navigate, readEntries, page, setPage }) {
  const rows = services.filter(s => names.has(s.projectId));
  if (!rows.length) return null;
  const stats = readEntries ? serviceStats(rows, entries) : new Map();
  const size = 6;
  const current = Math.min(page, Math.ceil(rows.length / size));
  return (
    <section className="service-index">
      <div className="index-heading">
        <h2>服务直达</h2>
        <Button type="link" onClick={() => navigate('/services', false, {})} iconPosition="end" icon={<ArrowRightOutlined />}>全部服务</Button>
      </div>
      <div className="index-list surface">
        <div className="index-row index-labels list-header" aria-hidden="true">
          <span>服务名称</span><span>所属项目</span>
          {readEntries && <span className="index-counts">{categoryColumns.map(([, , name]) => <span key={name}>{name}</span>)}</span>}
          <span>状态</span>
        </div>
        {rows.slice((current - 1) * size, current * size).map(s => (
          <button type="button" key={s.id} className="index-row index-button list-body"
            onClick={() => navigate('/services?serviceId=' + encodeURIComponent(s.id), false, { source: '/projects' })}>
            <span className="index-name"><ServiceSymbol item={s} /><strong className="cell-title" title={s.name}>{s.name}</strong>
              <code className="code-text" title={s.code}>{s.code}</code></span>
            <span className="index-project">{names.get(s.projectId)}</span>
            {readEntries && <span className="index-counts">{categoryColumns.map(([key, Icon, label]) => {
              const count = stats.get(s.id)?.[key] || 0;
              return <Tooltip key={key} title={count + ' 个' + label}><span><Icon /> {count}</span></Tooltip>;
            })}</span>}
            <Status status={s.status} />
            <RightOutlined className="index-open" />
          </button>
        ))}
      </div>
      {rows.length > size && <Pagination size="small" showSizeChanger={false} pageSize={size} total={rows.length}
        current={current} onChange={setPage} />}
    </section>
  );
}

export function ProjectIndex({ rows, projects, can, navigate, edit, confirm, counts, entryCounts, page, setPage }) {
  const pageSize = 6;
  const current = Math.min(page, Math.ceil(rows.length / pageSize));
  const visible = rows.slice((current - 1) * pageSize, current * pageSize);
  return (
    <>
      <div className="project-grid">
        {visible.map(project => (
          <ProjectCover project={project} key={project.id} art={ranges[projects.indexOf(project) % ranges.length]}
            counts={{ services: counts.get(project.id) || 0, entries: entryCounts.get(project.id) || 0 }}
            can={can} navigate={navigate} edit={edit} confirm={confirm} />
        ))}
      </div>
      {rows.length > pageSize && <Pagination size="small" pageSize={pageSize} total={rows.length} showSizeChanger={false}
        current={current} onChange={setPage} />}
    </>
  );
}
