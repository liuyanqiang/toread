import {
  AppstoreOutlined,
  AuditOutlined,
  DashboardOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  MenuOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  TeamOutlined,
} from '@ant-design/icons';

export const icons = {
  dashboard: DashboardOutlined,
  team: TeamOutlined,
  safety: SafetyCertificateOutlined,
  app: AppstoreOutlined,
  menu: MenuOutlined,
  audit: AuditOutlined,
  folder: FolderOpenOutlined,
  setting: SettingOutlined,
  file: FileTextOutlined,
};
export const iconChoices = [
  ['app', '网格'], ['folder', '文件夹'], ['file', '文档'], ['setting', '设置'],
  ['team', '团队'], ['safety', '安全'], ['dashboard', '概览'], ['audit', '审计'], ['menu', '列表'],
];
const routeIcons = {
  '/dashboard': 'dashboard', '/admins': 'team', '/roles': 'safety', '/modules': 'app',
  '/menus': 'menu', '/audit': 'audit',
};
const aliases = {
  appstore: 'app', users: 'team', shield: 'safety', roles: 'safety', grid: 'app',
  list: 'menu', bars: 'menu', unorderedlist: 'menu', history: 'audit', settings: 'setting',
};

export function ResourceIcon({ icon, path, fallback = 'file' }) {
  const normalized = (icon || '').toLowerCase().replace(/outlined$/, '');
  const Icon = icons[normalized] || icons[aliases[normalized]] || icons[routeIcons[path]] || icons[fallback];
  return <Icon />;
}

export function Brand({ compact = false }) {
  return (
    <div className="brand">
      <span className="brand-mark" aria-hidden="true"><span /><span /><span /><span /></span>
      {!compact && <span className="brand-words"><strong>序控</strong><small>ADMIN CONSOLE</small></span>}
    </div>
  );
}

export function PageHeading({ title, description, actions }) {
  return (
    <div className="page-heading">
      <div><h1 className="page-title">{title}</h1><p className="page-description">{description}</p></div>
      {actions && <div className="page-heading-actions">{actions}</div>}
    </div>
  );
}

export function Status({ status }) {
  return <span className={`status-pill ${status === 'enabled' ? 'is-enabled' : ''}`}><i />{status === 'enabled' ? '启用' : '停用'}</span>;
}

export function formatDate(date, withSeconds = false) {
  if (!date) return '—';
  const time = new Date(date);
  if (Number.isNaN(time.getTime())) return '—';
  return new Intl.DateTimeFormat('sv-SE', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
    ...(withSeconds ? { second: '2-digit' } : {}),
  }).format(time);
}

export function toTree(items, parentId = null) {
  return items.filter(item => (item.parentId || null) === parentId)
    .sort((left, right) => left.sort - right.sort || left.name.localeCompare(right.name, 'zh-CN'))
    .map(item => {
      const children = toTree(items, item.id);
      return children.length ? { ...item, children } : item;
    });
}
