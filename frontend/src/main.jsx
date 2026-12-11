import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Alert, App as AntApp, Avatar, Breadcrumb, Button, ConfigProvider, Dropdown, Empty, Form, Input,
  Modal, Result, Skeleton, Space, Tooltip, theme,
} from 'antd';
import zhCN from 'antd/locale/zh_CN';
import {
  CheckCircleFilled, DownOutlined, CodeOutlined, DoubleLeftOutlined, DoubleRightOutlined,
  ExperimentOutlined, LeftOutlined, LockOutlined, LogoutOutlined, MenuFoldOutlined, MenuUnfoldOutlined,
  QuestionCircleOutlined, RightOutlined, SwapOutlined, UserOutlined,
} from '@ant-design/icons';
import 'antd/dist/reset.css';
import './style.css';
import { demoAccounts, demoPassword, request } from './api';
import { Brand, PageHeading, ResourceIcon, toTree } from './ui';
import { AdminPage, RolePage } from './pages/People';
import { CatalogPage } from './pages/Catalog';
import { AuditPage, OverviewPage } from './pages/Overview';
import { WorkspaceTabs, workspacePanelId, workspaceTabId } from './WorkspaceTabs';

const pages = {
  '/dashboard': ['dashboard', OverviewPage],
  '/admins': ['admins', AdminPage],
  '/roles': ['roles', RolePage],
  '/modules': ['modules', CatalogPage],
  '/menus': ['menus', CatalogPage],
  '/audit': ['audit', AuditPage],
};
const rememberedDemo = 'sequence-admin-demo-started';
const emptyOptions = { roles: [], modules: [], menus: [] };
const catalogName = '菜单与模块';
const emptyTabs = { userId: null, paths: [] };

function tabKey(path) {
  return path === '/modules' ? '/menus' : path;
}

function reconcileTabPaths(paths, currentPath, availableMenus) {
  const authorized = new Map();
  for (const path of paths) {
    const key = tabKey(path);
    if (availableMenus.has(path)) authorized.set(key, path);
    else if (key === '/menus') {
      const fallback = availableMenus.has('/menus') ? '/menus' : '/modules';
      if (availableMenus.has(fallback)) authorized.set(key, fallback);
    }
  }
  if (currentPath && availableMenus.has(currentPath)) authorized.set(tabKey(currentPath), currentPath);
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

  return (
    <div className="nav-node">
      <div className="nav-item-row" style={{ '--nav-depth': depth }}>
        <Tooltip title={collapsed ? item.name : undefined} placement="right">
          <button type="button" className={`nav-item ${current ? 'is-current' : ''}`}
            aria-current={current ? 'page' : undefined}
            aria-label={item.name}
            aria-expanded={!clickable && hasChildren ? expanded : undefined}
            onClick={() => clickable ? navigate(current ? path : item.path) : setExpanded(value => !value)}>
            <ResourceIcon icon={item.icon} path={item.path} fallback={hasChildren ? 'folder' : 'file'} />
            {!collapsed && <span className="nav-item-name">{item.name}</span>}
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

function Sidebar({ session, path, navigate, collapsed, setCollapsed, mobileOpen, closeMobile }) {
  return (
    <>
      {mobileOpen && <button type="button" className="sidebar-overlay" onClick={closeMobile} aria-label="关闭导航" />}
      <aside className={`sidebar ${collapsed ? 'is-collapsed' : ''} ${mobileOpen ? 'is-mobile-open' : ''}`}>
        <div className="sidebar-brand"><Brand compact={collapsed && !mobileOpen} /></div>
        <nav aria-label="主导航" className="sidebar-nav">
          {session.navigation.map(module => (
            <section className="nav-group" key={module.id} aria-label={module.name}>
              <div className="nav-group-title">{module.name}</div>
              {toTree(sidebarMenus(module.menus)).map(item => (
                <NavigationItem key={item.id} item={item} depth={0} collapsed={collapsed && !mobileOpen} path={path} navigate={navigate} />
              ))}
            </section>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <button type="button" className="sidebar-toggle" aria-label={collapsed ? '展开侧栏' : '收起侧栏'}
            onClick={() => setCollapsed(value => !value)}>
            {collapsed ? <DoubleRightOutlined /> : <DoubleLeftOutlined />}
            {!collapsed && <span>收起侧栏</span>}
          </button>
          <button type="button" className="sidebar-mobile-close" onClick={closeMobile}><LeftOutlined /> 关闭导航</button>
        </div>
      </aside>
    </>
  );
}

function AccountPicker({ active, onSelect, busy }) {
  return (
    <div className="account-picker">
      {demoAccounts.map(account => (
        <button key={account.username} type="button" className="demo-account" disabled={busy}
          onClick={() => onSelect(account.username)}>
          <Avatar shape="square" style={{ background: account.color }}>{account.label[0]}</Avatar>
          <span><strong>{account.label}</strong><small>{account.description}</small></span>
          {active === account.username ? <CheckCircleFilled className="demo-selected" /> : <RightOutlined className="demo-arrow" />}
        </button>
      ))}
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
      <main className="login-card">
        <Brand />
        <div className="login-heading"><h1>登录管理后台</h1><p>输入管理员账号，或选择一个演示账号。</p></div>
        <Form layout="vertical" requiredMark={false} onFinish={submit}>
          <Form.Item name="username" label="账号" rules={[{ required: true, message: '请输入账号' }]}>
            <Input prefix={<UserOutlined />} size="large" autoComplete="username" placeholder="管理员账号" />
          </Form.Item>
          <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}>
            <Input.Password prefix={<LockOutlined />} size="large" autoComplete="current-password" placeholder="管理员密码" />
          </Form.Item>
          <Button size="large" block type="primary" htmlType="submit" loading={busy}>登录</Button>
        </Form>
        <div className="login-demo-label">演示账号</div>
        <AccountPicker busy={busy} onSelect={username => submit({ username, password: demoPassword })} />
      </main>
    </div>
  );
}

function ConsoleApp() {
  const { message } = AntApp.useApp();
  const [session, setSession] = useState(null);
  const [bootError, setBootError] = useState('');
  const [path, setPath] = useState(window.location.pathname);
  const [revision, setRevision] = useState(0);
  const [pageData, setPageData] = useState(null);
  const [pageError, setPageError] = useState('');
  const [loading, setLoading] = useState(true);
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [switching, setSwitching] = useState(false);
  const [openTabs, setOpenTabs] = useState(emptyTabs);

  const navigate = useCallback((next, replace = false) => {
    if (window.location.pathname !== next) {
      if (replace) window.history.replaceState(null, '', next);
      else window.history.pushState(null, '', next);
    }
    setPath(next);
    setMobileOpen(false);
  }, []);

  const homeFor = useCallback(identity => {
    const available = (identity.navigation || []).flatMap(module => sidebarMenus(module.menus))
      .filter(menu => menu.accessible && menu.path);
    return available.find(menu => menu.path === '/admins')?.path || available[0]?.path || '/';
  }, []);

  const boot = useCallback(async () => {
    setBootError('');
    try {
      let identity = await request('/api/session');
      if (!identity.user && !sessionStorage.getItem(rememberedDemo)) {
        identity = await request('/api/login', 'POST', { username: 'admin', password: demoPassword });
      }
      sessionStorage.setItem(rememberedDemo, '1');
      setSession(identity);
      if (identity.user && window.location.pathname === '/') navigate(homeFor(identity), true);
    } catch (error) { setBootError(error.message); }
  }, [homeFor, navigate]);

  useEffect(() => { boot(); }, [boot]);
  useEffect(() => {
    const onPop = () => setPath(window.location.pathname);
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const selectedModule = session?.navigation?.find(module => module.menus.some(menu => menu.path === path));
  const selectedMenu = selectedModule?.menus.find(menu => menu.path === path && menu.accessible);
  const [endpoint, Page] = selectedMenu ? pages[path] || [] : [];
  const currentUserId = session?.user?.id;
  const currentTabPath = selectedMenu?.path;
  const activeTabKey = tabKey(currentTabPath);
  const navigation = session?.navigation;
  const availableMenus = useMemo(() => new Map((navigation || []).flatMap(module => module.menus)
    .filter(menu => menu.accessible && menu.path).map(menu => [menu.path, menu])), [navigation]);

  useEffect(() => {
    if (!currentUserId) return;
    setOpenTabs(previous => {
      const paths = reconcileTabPaths(previous.userId === currentUserId ? previous.paths : [], currentTabPath, availableMenus);
      if (previous.userId === currentUserId && paths.length === previous.paths.length
        && paths.every((path, index) => path === previous.paths[index])) return previous;
      return { userId: currentUserId, paths };
    });
  }, [currentUserId, currentTabPath, availableMenus]);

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
      sessionStorage.setItem(rememberedDemo, '1');
      setPageData(null);
      setOpenTabs(emptyTabs);
      setSession(identity);
      setRevision(value => value + 1);
      setAccountOpen(false);
      navigate(homeFor(identity), true);
      return true;
    } catch (error) {
      message.error(error.message);
      return false;
    }
  }

  async function logout() {
    try {
      await request('/api/logout', 'POST');
      setSession({ user: null });
      setPageData(null);
      setOpenTabs(emptyTabs);
      navigate('/', true);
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
  if (bootError) return <main className="startup"><Result status="error" title="连接本地 API 失败"
    subTitle={bootError} extra={<Button type="primary" onClick={boot}>重试</Button>} /></main>;
  if (!session) return <main className="startup"><Skeleton active paragraph={{ rows: 3 }} /></main>;
  if (!session.user) return <LoginScreen login={login} />;

  const samePage = pageData?.endpoint === endpoint && pageData?.currentUserId === currentUserId;
  const heading = Page === CatalogPage ? catalogName : selectedMenu?.name || '管理后台';
  const breadcrumb = [{ title: '管理后台' }, ...(selectedModule ? [{ title: selectedModule.name }] : []), { title: heading }];
  const tabs = reconcileTabPaths(openTabs.userId === currentUserId ? openTabs.paths : [], currentTabPath, availableMenus)
    .map(path => {
      const key = tabKey(path);
      const menu = availableMenus.get(path);
      return { key, path, label: key === '/menus' ? catalogName : menu.name, icon: key === '/menus' ? 'menu' : menu.icon };
    });
  const dropdown = {
    items: [
      { key: 'switch', label: '切换演示账号', icon: <SwapOutlined /> },
      { type: 'divider' },
      { key: 'logout', label: '退出登录', icon: <LogoutOutlined /> },
    ],
    onClick: ({ key }) => key === 'switch' ? setAccountOpen(true) : logout(),
  };

  function closeTab(key) {
    if (tabs.length < 2) return;
    const index = tabs.findIndex(tab => tab.key === key);
    if (index < 0) return;
    setOpenTabs({ userId: currentUserId, paths: tabs.filter(tab => tab.key !== key).map(tab => tab.path) });
    if (activeTabKey === key) navigate((tabs[index + 1] || tabs[index - 1]).path, true);
  }

  return (
    <div className="console-layout">
      <Sidebar session={session} path={path} navigate={navigate} collapsed={collapsed} setCollapsed={setCollapsed}
        mobileOpen={mobileOpen} closeMobile={() => setMobileOpen(false)} />
      <div className="workspace">
        <div className="workspace-header">
          <header className="topbar">
            <div className="topbar-left">
              <Button type="text" className="mobile-nav-button" icon={mobileOpen ? <MenuFoldOutlined /> : <MenuUnfoldOutlined />}
                aria-label="切换导航" onClick={() => setMobileOpen(value => !value)} />
              <Breadcrumb items={breadcrumb} separator={<RightOutlined />} />
            </div>
            <div className="topbar-tools">
              <Tooltip title="切换演示账号"><button className="local-badge" onClick={() => setAccountOpen(true)} type="button">
                <i /> 本地演示
              </button></Tooltip>
              <Tooltip title="使用说明"><Button type="text" className="help-button" icon={<QuestionCircleOutlined />}
                aria-label="使用说明" onClick={() => setHelpOpen(true)} /></Tooltip>
              <div className="header-divider" />
              <Dropdown menu={dropdown} trigger={['click']} placement="bottomRight">
                <button type="button" className="profile-button" aria-label="账号菜单">
                  <Avatar className="header-avatar" size={33}>{session.user.name[0]}</Avatar>
                  <span className="profile-text"><strong>{session.user.name}</strong><small>{session.user.roleNames?.join('、') || '未分配角色'}</small></span>
                  <DownOutlined className="profile-caret" />
                </button>
              </Dropdown>
            </div>
          </header>
          <WorkspaceTabs tabs={tabs} activeKey={activeTabKey} select={navigate} close={closeTab} />
        </div>
        <div id={workspacePanelId} role={activeTabKey ? 'tabpanel' : undefined}
          aria-labelledby={activeTabKey ? workspaceTabId(activeTabKey) : undefined}>
          <main className="content" aria-busy={Boolean(Page && loading)}>
            {!selectedMenu && (path === '/' ? (
              <Result status="info" title="暂无可用菜单" subTitle="当前账号还没有可访问的页面。" />
            ) : (
              <Result status="403" title="无法访问此页面" subTitle="该页面不存在或当前账号没有访问权限。"
                extra={<Button type="primary" onClick={() => navigate(homeFor(session))}>返回工作台</Button>} />
            ))}
            {selectedMenu && !Page && (
              <>
                <PageHeading title={heading} description={`所属模块 · ${selectedModule.name}`} />
                <div className="surface empty-page"><Empty description="菜单已分配，等待接入业务页面" /></div>
              </>
            )}
            {Page && pageError && <Alert type="error" showIcon message={pageError}
              action={<Button size="small" onClick={refresh}>重试</Button>} className="page-alert" />}
            {Page && samePage && <Page key={`${path}:${currentUserId}`} data={pageData.data} options={pageData.options || emptyOptions} resource={endpoint}
              session={session} can={can} mutate={mutate} refresh={refresh} navigate={navigate} loading={loading} />}
            {Page && !samePage && !pageError && <div className="surface loading-page"><Skeleton active paragraph={{ rows: 8 }} /></div>}
          </main>
        </div>
      </div>
      <Modal title="切换演示账号" open={accountOpen} onCancel={() => setAccountOpen(false)} footer={null} width={450}>
        <p className="modal-description">切换后可以体验对应的菜单和操作权限。</p>
        <AccountPicker busy={switching} active={session.user.username} onSelect={async username => {
          if (username === session.user.username) { setAccountOpen(false); return; }
          setSwitching(true);
          try { await login(username, demoPassword); } finally { setSwitching(false); }
        }} />
      </Modal>
      <Modal title="使用说明" open={helpOpen} onCancel={() => setHelpOpen(false)} footer={
        <Button type="primary" onClick={() => setHelpOpen(false)}>知道了</Button>
      }>
        <div className="help-rows">
          <Space align="start"><ExperimentOutlined /><span>点击「本地演示」切换账号，查看不同角色的菜单和操作范围。</span></Space>
          <Space align="start"><LockOutlined /><span>先在角色页配置权限，再到管理员页分配角色。</span></Space>
          <Space align="start"><CodeOutlined /><span>演示接口在本机运行，操作会保存在本地 Mock 数据中。</span></Space>
        </div>
      </Modal>
    </div>
  );
}

const uiTheme = {
  algorithm: theme.defaultAlgorithm,
  token: {
    colorPrimary: '#177c64', colorInfo: '#177c64', colorSuccess: '#177c64',
    colorText: '#192721', colorTextSecondary: '#5b6a63', colorBorder: '#dfe6e2',
    borderRadius: 7, fontSize: 14, controlHeight: 35,
    fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif',
  },
  components: {
    Button: { primaryShadow: 'none', defaultShadow: 'none', dangerShadow: 'none', fontWeight: 550 },
    Table: { headerBg: '#f8faf9', headerColor: '#57665e', borderColor: '#eaf0ed', cellPaddingBlock: 14 },
    Modal: { titleFontSize: 18 },
  },
};

createRoot(document.getElementById('root')).render(
  <ConfigProvider theme={uiTheme} locale={zhCN} button={{ autoInsertSpace: false }}><AntApp><ConsoleApp /></AntApp></ConfigProvider>,
);
