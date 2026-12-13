import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Alert, App as AntApp, Button, ConfigProvider, Dropdown, Empty, Form, Input,
  Modal, Result, Skeleton, Space, Tooltip, theme,
} from 'antd';
import zhCN from 'antd/locale/zh_CN';
import {
  DownOutlined, FullscreenExitOutlined, FullscreenOutlined, SearchOutlined,
  LockOutlined, LogoutOutlined, MenuFoldOutlined, MenuUnfoldOutlined,
  QuestionCircleOutlined, RightOutlined, UserOutlined,
} from '@ant-design/icons';
import 'antd/dist/reset.css';
import './style.css';
import QuickFind, { shortcut } from './QuickFind';
import { request } from './api';
import { PasswordDialog } from './PasswordDialog';
import { ProjectPage, ServicePage } from './pages/Projects';
import { Brand, PageHeading, ResourceIcon, isLoginLogPlan, toTree } from './ui';
import { AdminPage, RolePage } from './pages/People';
import { CatalogPage } from './pages/Catalog';
import { DictionaryPage } from './pages/Dictionaries';
import { EntryPage } from './pages/Entries';
import { AuditPage, OverviewPage } from './pages/Overview';
import { LoginLogPlan } from './pages/Governance';
import { WorkspaceTabs, workspacePanelId, workspaceTabId } from './WorkspaceTabs';
import { PageMemory, viewKey } from './PageMemory';

const pages = {
  '/dashboard': ['dashboard', OverviewPage],
  '/projects': ['projects', ProjectPage],
  '/services': ['services', ServicePage],
  '/entries': ['entries', EntryPage],
  '/dictionaries': ['dictionaries', DictionaryPage],
  '/admins': ['admins', AdminPage],
  '/roles': ['roles', RolePage],
  '/modules': ['modules', CatalogPage],
  '/menus': ['menus', CatalogPage],
  '/audit': ['audit', AuditPage],
};
const currentLocation = () => window.location.pathname + window.location.search;
const menuPath = location => location?.split('?')[0];
const emptyOptions = { roles: [], modules: [], menus: [] };
const catalogName = '菜单与模块';
const emptyTabs = { userId: null, paths: [] };

function tabKey(location) {
  const path = menuPath(location);
  return path === '/modules' ? '/menus' : path;
}

function reconcileTabPaths(paths, currentPath, availableMenus) {
  const authorized = new Map();
  for (const path of paths) {
    const key = tabKey(path);
    if (availableMenus.has(menuPath(path))) authorized.set(key, path);
    else if (key === '/menus') {
      const fallback = availableMenus.has('/menus') ? '/menus' : '/modules';
      if (availableMenus.has(fallback)) authorized.set(key, fallback);
    }
  }
  if (currentPath && availableMenus.has(menuPath(currentPath))) authorized.set(tabKey(currentPath), currentPath);
  return [...authorized.values()];
}

function sidebarMenus(menus) {
  const entries = menus.filter(item => item.path === '/modules' || item.path === '/menus');
  if (!entries.length) return menus;

  const anchor = entries.find(item => item.path === '/modules') || entries[0];
  const available = entries.filter(item => item.accessible);
  const preferred = available.find(item => item.path === '/menus') || available[0];
  const entryIds = new Set(entries.map(item => item.id));
  const catalog = {
    ...anchor,
    name: catalogName,
    path: preferred?.path,
    paths: available.map(item => item.path),
    icon: 'menu',
    accessible: Boolean(preferred),
    sort: Math.min(...entries.map(item => item.sort)),
  };

  return [
    catalog,
    ...menus.filter(item => !entryIds.has(item.id)).map(item => (
      entryIds.has(item.parentId) ? { ...item, parentId: catalog.id } : item
    )),
  ];
}

function NavigationItem({ item, depth, collapsed, path, navigate }) {
  const current = item.paths ? item.paths.includes(path) : path === item.path;
  const [expanded, setExpanded] = useState(true);
  const hasChildren = Boolean(item.children?.length);
  const clickable = item.accessible && item.path;
  const planned = isLoginLogPlan(item);
  const label = planned ? item.name + '（待上线）' : item.name;

  return (
    <div className="nav-node">
      <div className="nav-item-row" style={{ '--nav-depth': depth }}>
        <Tooltip title={collapsed ? label : undefined} placement="right">
          <button type="button" className={`nav-item ${current ? 'is-current' : ''}`}
            aria-current={current ? 'page' : undefined}
            aria-label={label}
            aria-expanded={!clickable && hasChildren ? expanded : undefined}
            onClick={() => clickable ? navigate(current ? path : item.path) : setExpanded(value => !value)}>
            <ResourceIcon icon={item.icon} path={item.path} fallback={hasChildren ? 'folder' : 'file'} />
            {!collapsed && <span className="nav-item-name">{item.name}</span>}
            {!collapsed && planned && <span className="nav-planned">待上线</span>}
            {!collapsed && !clickable && hasChildren && (expanded ? <DownOutlined className="nav-caret" /> : <RightOutlined className="nav-caret" />)}
          </button>
        </Tooltip>
        {!collapsed && clickable && hasChildren && (
          <button type="button" className="nav-expand" aria-label={expanded ? '收起子菜单' : '展开子菜单'}
            aria-expanded={expanded} onClick={() => setExpanded(value => !value)}>
            {expanded ? <DownOutlined /> : <RightOutlined />}
          </button>
        )}
      </div>
      {hasChildren && expanded && item.children.map(child => (
        <NavigationItem key={child.id} item={child} depth={depth + 1} collapsed={collapsed} path={path} navigate={navigate} />
      ))}
    </div>
  );
}

function NavigationGroup({ module, userId, path, navigate, compact }) {
  const panelId = React.useId();
  const preference = `toread:nav:${userId}:${module.id}`;
  const [folded, setFolded] = useState(() => {
    try { return localStorage.getItem(preference) === 'folded'; }
    catch { return false; }
  });
  const active = module.menus.some(menu => menu.accessible && menu.path === path);
  const previousPath = React.useRef(path);
  const open = compact || !folded;

  // Reveal the destination of a tab or history change, but allow folding the current group.
  useEffect(() => {
    if (active && previousPath.current !== path) setFolded(false);
    previousPath.current = path;
  }, [active, path]);

  useEffect(() => {
    try {
      if (folded) localStorage.setItem(preference, 'folded');
      else localStorage.removeItem(preference);
    } catch { /* Keep the in-memory preference when browser storage is unavailable. */ }
  }, [folded, preference]);

  return (
    <section className={`nav-group${active ? ' is-active' : ''}`} aria-label={module.name}>
      {!compact && (
        <button type="button" className="nav-group-title" aria-expanded={open} aria-controls={panelId}
          onClick={() => setFolded(value => !value)}>
          <span title={module.name}>{module.name}</span>
          <RightOutlined className="nav-group-caret" aria-hidden="true" />
        </button>
      )}
      <div id={panelId} className={`nav-group-panel${open ? ' is-open' : ''}`} inert={open ? undefined : ''}>
        <div className="nav-group-items">
          {toTree(sidebarMenus(module.menus)).map(item => (
            <NavigationItem key={item.id} item={item} depth={0} collapsed={compact} path={path} navigate={navigate} />
          ))}
        </div>
      </div>
    </section>
  );
}

function Sidebar({ session, path, navigate, collapsed, mobileOpen, closeMobile, dropdown }) {
  const compact = collapsed && !mobileOpen;
  const nav = React.useRef(null);
  React.useLayoutEffect(() => {
    // The governance section may be below the fold when opening a tab or a direct link.
    nav.current.querySelector('.nav-group-panel.is-open [aria-current="page"]')?.scrollIntoView({ block: 'nearest' });
  }, [path, compact, mobileOpen]);
  return (
    <>
      {mobileOpen && <button type="button" className="sidebar-overlay" onClick={closeMobile} aria-label="关闭导航" />}
      <aside className={`sidebar ${compact ? 'is-collapsed' : ''} ${mobileOpen ? 'is-mobile-open' : ''}`}>
        <div className="sidebar-brand"><Brand compact={compact} /></div>
        <nav ref={nav} aria-label="主导航" className="sidebar-nav">
          {session.navigation.map(module => (
            <NavigationGroup key={module.id} module={module} userId={session.user.id}
              compact={compact} path={path} navigate={navigate} />
          ))}
        </nav>
        <div className="sidebar-bottom">
          <Dropdown menu={dropdown} trigger={['click']} placement={compact ? 'topLeft' : 'top'}>
            <button type="button" className="profile-button" aria-label="账号菜单" title={compact ? '账号菜单' : undefined}>
              {compact ? '账号' : <>
                <span className="profile-text">
                  <strong className="cell-title">{session.user.name}</strong>
                  <small className="hint-text">{session.user.roleNames?.join('、') || '未分配角色'}</small>
                </span>
                <DownOutlined className="profile-caret" />
              </>}
            </button>
          </Dropdown>
        </div>
      </aside>
    </>
  );
}

function HeaderTools({ showSearch, help }) {
  const [full, setFull] = useState(Boolean(document.fullscreenElement));
  useEffect(() => {
    const update = () => setFull(Boolean(document.fullscreenElement));
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
  }, []);
  const { message } = AntApp.useApp();
  async function toggleFullscreen() {
    try {
      if (full) await document.exitFullscreen();
      else await document.documentElement.requestFullscreen();
    } catch { message.warning('当前浏览器无法切换全屏'); }
  }
  return (
    <div className="topbar-tools">
      <button className="search-launch" type="button" aria-label="快速查找" onClick={showSearch}>
        <SearchOutlined /><span>快速查找</span><kbd>{shortcut}</kbd>
      </button>
      {document.fullscreenEnabled && <Tooltip title={full ? '退出全屏' : '全屏'}>
        <Button type="text" className="full-button" icon={full ? <FullscreenExitOutlined /> : <FullscreenOutlined />}
          aria-label={full ? '退出全屏' : '全屏'} onClick={toggleFullscreen} />
      </Tooltip>}
      <Tooltip title="使用说明"><Button type="text" className="help-button" icon={<QuestionCircleOutlined />}
        aria-label="使用说明" onClick={help} /></Tooltip>
    </div>
  );
}

function LoginScreen({ login }) {
  const [busy, setBusy] = useState(false);
  async function submit(values) {
    setBusy(true);
    try { await login(values.username, values.password); } finally { setBusy(false); }
  }
  return (
    <div className="login-screen">
      <div className="login-illustration" aria-hidden="true" />
      <main className="login-panel">
        <Brand />
        <div className="login-card">
          <div className="login-heading"><h1>管理员登录</h1><p>请输入账号和密码，登录探路后台。</p></div>
          <Form layout="vertical" requiredMark={false} onFinish={submit}>
            <Form.Item name="username" label="账号" rules={[{ required: true, message: '请输入账号' }]}>
              <Input size="large" autoComplete="username" placeholder="请输入账号" />
            </Form.Item>
            <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}>
              <Input.Password size="large" autoComplete="current-password" placeholder="请输入密码" />
            </Form.Item>
            <Button size="large" block type="primary" htmlType="submit" loading={busy}>登录</Button>
          </Form>
        </div>
      </main>
    </div>
  );
}

function ConsoleApp() {
  const { message } = AntApp.useApp();
  const [session, setSession] = useState(null);
  const [bootError, setBootError] = useState('');
  const [location, setLocation] = useState(currentLocation);
  const path = menuPath(location);
  const search = location.slice(path.length);
  const [revision, setRevision] = useState(0);
  const [pageData, setPageData] = useState(null);
  const [pageError, setPageError] = useState('');
  const [loading, setLoading] = useState(true);
  const [collapsed, setCollapsed] = useState(() => {
    try { return localStorage.getItem('toread:sidebar') === 'compact'; } catch { return false; }
  });
  const [finding, setFinding] = useState(false);
  function toggleSidebar() {
    if (window.matchMedia('(max-width: 760px)').matches) return setMobileOpen(value => !value);
    try { localStorage.setItem('toread:sidebar', collapsed ? 'open' : 'compact'); } catch { /* optional preference */ }
    setCollapsed(!collapsed);
  }
  const [mobileOpen, setMobileOpen] = useState(false);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [openTabs, setOpenTabs] = useState(emptyTabs);
  const currentUserId = session?.user?.id;
  const [views] = useState(() => new Map());
  useEffect(() => () => views.clear(), [views, currentUserId]);

  const navigate = useCallback((next, replace = false, initialView) => {
    if (currentLocation() !== next) {
      if (initialView) views.set(viewKey(next), initialView);
      if (replace) window.history.replaceState(null, '', next);
      else window.history.pushState(null, '', next);
    }
    setLocation(currentLocation());
    setMobileOpen(false);
  }, [views]);

  const homeFor = useCallback(identity => {
    const available = (identity.navigation || []).flatMap(module => sidebarMenus(module.menus))
      .filter(menu => menu.accessible && menu.path);
    return available.find(menu => menu.path === '/projects')?.path || available[0]?.path || '/';
  }, []);

  const boot = useCallback(async () => {
    setBootError('');
    try {
      const identity = await request('/api/session');
      setSession(identity);
      if (identity.user && window.location.pathname === '/') navigate(homeFor(identity), true);
    } catch (error) { setBootError(error.message); }
  }, [homeFor, navigate]);

  useEffect(() => { boot(); }, [boot]);
  useEffect(() => {
    const previous = window.history.scrollRestoration;
    window.history.scrollRestoration = 'manual';
    const onPop = () => {
      setMobileOpen(false);
      setFinding(false);
      setHelpOpen(false);
      setLocation(currentLocation());
    };
    window.addEventListener('popstate', onPop);
    return () => {
      window.history.scrollRestoration = previous;
      window.removeEventListener('popstate', onPop);
    };
  }, []);

  const selectedModule = session?.navigation?.find(module => module.menus.some(menu => menu.path === path));
  const selectedMenu = selectedModule?.menus.find(menu => menu.path === path && menu.accessible);
  const [endpoint, Page] = selectedMenu?.system ? pages[path] || [] : [];
  const loginLogPlan = isLoginLogPlan(selectedMenu);
  useEffect(() => {
    if (!currentUserId) return;
    function listen(event) {
      if (event.key === 'Escape') setMobileOpen(false);
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        if (!finding && [...document.querySelectorAll('.ant-modal-wrap, .ant-drawer-open')]
          .some(panel => panel.getClientRects().length)) return;
        event.preventDefault();
        setFinding(value => !value);
        setMobileOpen(false);
      }
    }
    window.addEventListener('keydown', listen);
    return () => window.removeEventListener('keydown', listen);
  }, [currentUserId, finding]);
  const currentTabPath = selectedMenu && location;
  const activeTabKey = tabKey(currentTabPath);
  const navigation = session?.navigation;
  const availableMenus = useMemo(() => new Map((navigation || []).flatMap(module => module.menus)
    .filter(menu => menu.accessible && menu.path).map(menu => [menu.path, menu])), [navigation]);

  useEffect(() => {
    if (!currentUserId) return;
    for (const key of views.keys()) {
      if (!availableMenus.has(menuPath(key))) views.delete(key);
    }
    setOpenTabs(previous => {
      const paths = reconcileTabPaths(previous.userId === currentUserId ? previous.paths : [], currentTabPath, availableMenus);
      if (previous.userId === currentUserId && paths.length === previous.paths.length
        && paths.every((path, index) => path === previous.paths[index])) return previous;
      return { userId: currentUserId, paths };
    });
  }, [currentUserId, currentTabPath, availableMenus, views]);

  useEffect(() => {
    if (!endpoint || !currentUserId) return;
    let current = true;
    setLoading(true);
    setPageError('');
    Promise.all([request(`/api/${endpoint}`), request('/api/options')])
      .then(([data, options]) => {
        if (current) setPageData({ endpoint, currentUserId, data, options });
      })
      .catch(error => { if (current) setPageError(error.message); })
      .finally(() => { if (current) setLoading(false); });
    return () => { current = false; };
  }, [endpoint, currentUserId, revision]);

  async function login(username, password) {
    try {
      const identity = await request('/api/login', 'POST', { username, password });
      setPageData(null);
      setOpenTabs(emptyTabs);
      setSession(identity);
      setRevision(value => value + 1);
      const allowed = identity.navigation.some(group => group.menus.some(item => item.accessible && item.path === path));
      if (!allowed) navigate(homeFor(identity), true);
      return true;
    } catch (error) {
      message.error(error.message);
      return false;
    }
  }

  function clearSession() {
    setFinding(false);
    setPasswordOpen(false);
    setHelpOpen(false);
    setSession({ user: null });
    setPageData(null);
    setOpenTabs(emptyTabs);
    navigate('/', true);
  }

  async function logout() {
    try {
      await request('/api/logout', 'POST');
      clearSession();
      message.success('已退出登录');
    } catch (error) { message.error(error.message); }
  }

  async function refresh() {
    try {
      setSession(await request('/api/session'));
      setRevision(value => value + 1);
    } catch (error) { message.error(error.message); }
  }

  async function mutate(url, method, data, success) {
    try {
      const result = await request(url, method, data);
      if (success) message.success(success);
      await refresh();
      return result;
    } catch (error) {
      message.error(error.message);
      throw error;
    }
  }

  const can = key => Boolean(session?.permissionKeys?.includes(key));
  if (bootError) return <main className="startup"><Result status="error" title="连接服务失败"
    subTitle={bootError} extra={<Button type="primary" onClick={boot}>重试</Button>} /></main>;
  if (!session) return <main className="startup"><Skeleton active paragraph={{ rows: 3 }} /></main>;
  if (!session.user) return <LoginScreen login={login} />;

  const samePage = pageData?.endpoint === endpoint && pageData?.currentUserId === currentUserId;
  const heading = Page === CatalogPage ? catalogName : selectedMenu?.name || '管理后台';
  const tabs = reconcileTabPaths(openTabs.userId === currentUserId ? openTabs.paths : [], currentTabPath, availableMenus)
    .map(path => {
      const key = tabKey(path);
      const menu = availableMenus.get(menuPath(path));
      return { key, path, label: key === '/menus' ? catalogName : menu.name, icon: key === '/menus' ? 'menu' : menu.icon };
    });
  const dropdown = {
    items: [
      { key: 'password', label: '修改密码', icon: <LockOutlined /> },
      { type: 'divider' },
      { key: 'logout', label: '退出登录', icon: <LogoutOutlined /> },
    ],
    onClick: ({ key }) => key === 'password' ? setPasswordOpen(true) : logout(),
  };

  function closeTab(key) {
    if (tabs.length < 2) return;
    const index = tabs.findIndex(tab => tab.key === key);
    if (index < 0) return;
    for (const saved of views.keys()) {
      if (tabKey(saved) === key) views.delete(saved);
    }
    setOpenTabs({ userId: currentUserId, paths: tabs.filter(tab => tab.key !== key).map(tab => tab.path) });
    if (activeTabKey === key) navigate((tabs[index + 1] || tabs[index - 1]).path, true);
  }

  return (
    <div className="console-layout">
      <Sidebar session={session} path={path} navigate={navigate} collapsed={collapsed} dropdown={dropdown}
        mobileOpen={mobileOpen} closeMobile={() => setMobileOpen(false)} />
      <div className="workspace">
        <header className="workspace-header">
          <Button type="text" className="sidebar-toggle" onClick={toggleSidebar}
            aria-label={collapsed ? '展开侧栏' : '收起侧栏'} icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />} />
          <Button type="text" className="mobile-nav-button" onClick={toggleSidebar}
            aria-label="切换导航" icon={<MenuUnfoldOutlined />} />
          <WorkspaceTabs tabs={tabs} activeKey={activeTabKey} select={navigate} close={closeTab} />
          <HeaderTools showSearch={() => setFinding(true)} help={() => setHelpOpen(true)} />
        </header>
        <div id={workspacePanelId} role={activeTabKey ? 'tabpanel' : undefined}
          aria-labelledby={activeTabKey ? workspaceTabId(activeTabKey) : undefined}>
          <main className="content" aria-busy={Boolean(Page && loading)}>
            {!selectedMenu && (path === '/' ? (
              <Result status="info" title="暂无可用菜单" subTitle="当前账号还没有可访问的页面。" />
            ) : (
              <Result status="403" title="无法访问此页面" subTitle="该页面不存在或当前账号没有访问权限。"
                extra={<Button type="primary" onClick={() => navigate(homeFor(session))}>返回工作台</Button>} />
            ))}
            {loginLogPlan && <LoginLogPlan title={heading} canViewAudit={availableMenus.has('/audit')} navigate={navigate} />}
            {selectedMenu && !Page && !loginLogPlan && (
              <>
                <PageHeading title={heading} description={`所属模块 · ${selectedModule.name}`} />
                <div className="surface empty-page"><Empty description="菜单已分配，等待接入业务页面" /></div>
              </>
            )}
            {Page && pageError && <Alert type="error" showIcon message={pageError}
              action={<Button size="small" onClick={refresh}>重试</Button>} className="page-alert" />}
            {Page && samePage && (
              <PageMemory key={`${location}:${currentUserId}`} views={views} location={location}>
                <Page search={search} data={pageData.data} options={pageData.options || emptyOptions} resource={endpoint}
                  session={session} can={can} mutate={mutate} refresh={refresh} navigate={navigate} loading={loading} />
              </PageMemory>
            )}
            {Page && !samePage && !pageError && <div className="surface loading-page"><Skeleton active paragraph={{ rows: 8 }} /></div>}
          </main>
        </div>
      </div>
      {finding && <QuickFind menus={availableMenus} can={can} navigate={navigate} close={() => setFinding(false)} />}
      {passwordOpen && <PasswordDialog onClose={() => setPasswordOpen(false)} onChanged={() => {
        clearSession();
        message.success('密码已更新，请重新登录');
      }} />}
      <Modal title="使用说明" open={helpOpen} onCancel={() => setHelpOpen(false)} footer={
        <Button type="primary" onClick={() => setHelpOpen(false)}>知道了</Button>
      }>
        <div className="help-rows">
          <Space align="start"><SearchOutlined /><span>按 {shortcut} 可搜索页面、服务、资源名称或库名，使用方向键选择后按回车打开。</span></Space>
          <Space align="start"><DownOutlined /><span>点击左侧分组标题可收起或展开菜单。切换顶部选项卡时会自动展开对应分组。</span></Space>
          <Space align="start"><ResourceIcon icon="project" /><span>在「项目列表」创建项目，进入项目添加服务，再在服务详情管理各环境的资源。</span></Space>
          <Space align="start"><LockOutlined /><span>先在角色页配置权限，再到管理员页分配角色。</span></Space>
          <Space align="start"><ResourceIcon icon="folder" /><span>在「项目资源」检索服务和对接人。可选的环境、资源类型和数据库类型在「数据字典」中维护。</span></Space>
          <Space align="start"><UserOutlined /><span>首次登录后，请在侧栏底部的账号菜单中修改初始密码。</span></Space>
        </div>
      </Modal>
    </div>
  );
}

const uiTheme = {
  algorithm: theme.defaultAlgorithm,
  token: {
    colorPrimary: '#24262c', colorInfo: '#536886', colorSuccess: '#218664', colorError: '#c23831',
    colorText: '#202126', colorTextSecondary: '#626773', colorTextPlaceholder: '#737785',
    colorTextTertiary: '#767a83', colorBorder: '#dfe0e5', colorBorderSecondary: '#e7e8eb',
    colorBgLayout: '#f7f8f9', colorSplit: '#e9eaed', colorLink: '#343b49', colorLinkHover: '#c74328',
    colorBgMask: 'rgba(18,22,33,0.32)', colorFillAlter: '#f8f8fa', colorFillSecondary: '#f3f4f6',
    borderRadius: 7, borderRadiusLG: 10, borderRadiusSM: 5, fontSize: 14, controlHeight: 35,
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
    boxShadowSecondary: '0 8px 32px rgba(21,24,34,.1), 0 2px 6px rgba(21,24,34,.055)',
  },
  components: {
    Button: {
      primaryShadow: '0 1px 2px #12141c12', defaultShadow: '0 1px 2px #12141c07',
      dangerShadow: 'none', fontWeight: 500, paddingInline: 14, contentFontSize: 13,
      defaultHoverBg: '#fafafb', defaultHoverColor: '#202126', defaultHoverBorderColor: '#bfc2ca',
    },
    Table: { headerBg: '#f8f9fa', headerColor: '#666b76', headerSplitColor: 'transparent', borderColor: '#ecedf0',
      rowHoverBg: '#fafbfc', cellPaddingBlock: 13, cellPaddingBlockMD: 13, cellPaddingInlineMD: 16, cellFontSize: 13, cellFontSizeMD: 13 },
    Input: { activeShadow: '0 0 0 3px #282d3910', activeBorderColor: '#9ea3ad', hoverBorderColor: '#b9bdc5' },
    Select: { optionSelectedBg: '#f1f2f5', optionActiveBg: '#f7f8fa', activeBorderColor: '#9ea3ad', hoverBorderColor: '#b9bdc5' },
    Modal: { titleFontSize: 18, contentPadding: 24 },
    Form: { itemMarginBottom: 18, labelFontSize: 13, verticalLabelPadding: '0 0 6px' },
    Drawer: { footerPaddingBlock: 16 },
  },
};

createRoot(document.getElementById('root')).render(
  <ConfigProvider theme={uiTheme} locale={zhCN} button={{ autoInsertSpace: false }}><AntApp><ConsoleApp /></AntApp></ConfigProvider>,
);
