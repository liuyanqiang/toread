import { App } from 'antd';
import wordmark from './art/peak.svg';

export function useDiscardChanges(close, subject) {
  const { modal } = App.useApp();
  return dirty => {
    if (!dirty) return close();
    modal.confirm({
      title: '放弃未保存的修改？',
      content: `关闭后，本次对${subject}的修改将丢失。`,
      okText: '放弃修改', cancelText: '继续编辑', okButtonProps: { danger: true },
      autoFocusButton: 'cancel', onOk: () => close(),
    });
  };
}

const paths = {
  dashboard: 'M3 4.5h7v8H3z M14 4.5h7v4h-7z M3 16.5h7v4H3z M14 12.5h7v8h-7z',
  team: 'M2 20v-1a5 5 0 0 1 5-5h4a5 5 0 0 1 5 5v1 M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M16 3.4a4 4 0 0 1 0 7.3 M18 14.4a5 5 0 0 1 4 4.9v.7',
  safety: 'M12 2.5 20 6v5c0 5.5-3.5 8.5-8 10.5C7.5 19.5 4 16.5 4 11V6z M8.7 11.9l2.3 2.3 4.6-4.9',
  app: 'M4 4h6v6H4z M14 4h6v6h-6z M4 14h6v6H4z M14 14h6v6h-6z',
  menu: 'M9 5h12 M9 12h12 M9 19h12 M3 5h1 M3 12h1 M3 19h1',
  audit: 'M5 5a9 9 0 1 1-1.8 9 M3 3v5h5 M12 7v5l3.4 2',
  login: 'M13 4h6a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6 M3 12h12 M10 7l5 5-5 5',
  sessions: 'M4 4h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1Z M12 16v4 M8 20h8',
  permissions: 'M12 21H5V3h13v6 M9 7h5 M9 11h2 M20 15a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M19 18l3 3',
  key: 'M14 14a6 6 0 1 0-4-4l-7 7v4h4v-3h3v-2z M16.5 7.5h.01',
  book: 'M5 18V5a2 2 0 0 1 2-2h12v18H7a2.5 2.5 0 0 1 0-5h12 M14 3v7l-2-1.4L10 10V3',
  project: 'M3 7.5 12 3l9 4.5L12 12z M3 12l9 4.5 9-4.5 M3 16.5l9 4.5 9-4.5',
  service: 'M4 4h16a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1Z M4 14h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1Z M7 7.5h1 M7 17h1',
  folder: 'M3 18V6a2 2 0 0 1 2-2h5l2.5 3H19a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z M3 10h18',
  setting: 'M4 7h4 M12 7h8 M4 17h8 M16 17h4 M12 7a2 2 0 1 1-4 0 2 2 0 0 1 4 0 M16 17a2 2 0 1 1-4 0 2 2 0 0 1 4 0',
  file: 'M5 3h9l5 5v13H5z M14 3v6h5 M9 13h6 M9 17h5',
};
export const iconChoices = [
  ['app', '网格'], ['folder', '文件夹'], ['file', '文档'], ['setting', '设置'],
  ['project', '项目'], ['service', '服务'], ['team', '团队'], ['safety', '安全'], ['dashboard', '概览'], ['audit', '审计'], ['menu', '列表'], ['book', '字典'],
  ['login', '登录'], ['sessions', '终端'], ['permissions', '核查'], ['key', '钥匙'],
];
const routeIcons = {
  '/projects': 'project', '/services': 'service',
  '/dashboard': 'dashboard', '/admins': 'team', '/roles': 'safety', '/modules': 'app',
  '/menus': 'menu', '/audit': 'audit', '/dictionaries': 'book', '/entries': 'folder',
  '/login-logs': 'login',
};
const aliases = {
  appstore: 'app', users: 'team', shield: 'safety', roles: 'safety', grid: 'app',
  list: 'menu', bars: 'menu', unorderedlist: 'menu', history: 'audit', settings: 'setting',
};

export function isLoginLogPlan(menu) {
  return menu?.system && menu.moduleId === 'module-governance' && menu.path === '/login-logs';
}

export function ResourceIcon({ icon, path, fallback = 'file' }) {
  const key = (icon || '').toLowerCase().replace(/outlined$/, '');
  const name = Object.hasOwn(paths, key) ? key : aliases[key] || routeIcons[path] || fallback;
  return (
    <svg className="line-icon" width="1em" height="1em" viewBox="0 0 24 24" fill="none" aria-hidden="true"
      stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
      <path d={paths[name] || paths.file} />
    </svg>
  );
}

export function Brand({ compact = false }) {
  return (
    <div className="brand" aria-label="探路后台管理系统">
      <img src={wordmark} alt="" width="36" height="32" />
      {!compact && <span className="brand-words"><strong>探路</strong><small>后台管理系统</small></span>}
    </div>
  );
}

export function PageHeading({ title, count, description, actions }) {
  return (
    <div className="page-heading">
      <div>
        <h1 className="page-title">{title}{count != null && <span className="page-count">{count}</span>}</h1>
        {description && <p className="page-description">{description}</p>}
      </div>
      {actions && <div className="page-heading-actions">{actions}</div>}
    </div>
  );
}

export function Status({ status }) {
  return <span className={`status-pill ${status === 'enabled' ? 'is-enabled' : ''}`}><i />{status === 'enabled' ? '启用' : '停用'}</span>;
}

export function EnvironmentTag({ value, options }) {
  return <span className="service-env" data-env={value}>{options?.find(item => item.value === value)?.label || value}</span>;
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
