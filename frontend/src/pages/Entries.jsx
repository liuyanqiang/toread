import { useEffect, useRef, useState } from 'react';
import {
  Alert, App, Button, Drawer, Empty, Form, Grid, Input, InputNumber, Pagination,
  Select, Table, Tooltip, Typography,
} from 'antd';
import {
  AppstoreOutlined, BranchesOutlined, DatabaseOutlined, DownOutlined, FileSearchOutlined, FileTextOutlined, KubernetesOutlined,
  LineChartOutlined, LinkOutlined, LockOutlined, PlusOutlined, ProfileOutlined, ReloadOutlined, RobotOutlined, SafetyCertificateOutlined,
  SearchOutlined, UnlockOutlined, UpOutlined, UserOutlined,
} from '@ant-design/icons';
import { EnvironmentTag, PageHeading, Status } from '../ui';
import { usePageState } from '../PageMemory';
import { CatalogRowActions, FormDialog, nameRequired } from './Catalog';
import { credentialLabels, credentialStatus, ResourceCredentials } from './ResourceCredentials';
import './entries.css';

export { Address, ApplicationAccess, endpoint, label, noCredentials, icons, safeLink };

export function EnvironmentSwitch({ label, options, value, onChange }) {
  return (
    <div className="entry-environments" role="group" aria-label={label}>
      {[{ value: '', label: '全部环境' }, ...options].map(option => (
        <button type="button" key={option.value} data-env={option.value} aria-pressed={(value || '') === option.value}
          onClick={() => onChange(option.value)}>{option.label}</button>
      ))}
    </div>
  );
}

const icons = {
  repository: BranchesOutlined, monitor: LineChartOutlined, database: DatabaseOutlined, k8s: KubernetesOutlined,
  ticket: ProfileOutlined, contact: UserOutlined, document: FileTextOutlined, platform: AppstoreOutlined, log: FileSearchOutlined,
  ai_application: RobotOutlined, security_audit: SafetyCertificateOutlined,
};
const linkTypes = ['repository', 'monitor', 'ticket', 'document', 'k8s'];
const applicationKinds = ['ai_application', 'security_audit'];
const applicationIdPattern = /^[\w.-]{1,64}$/;
const warning = '普通字段和链接中请勿填写密码、密钥或令牌。';
const secret = /(?:password|passwd|pwd|token|secret(?:[-_]?key)?|api[-_ ]?key|app[-_]?key|access[-_]?key(?:[-_]?id)?|signature|authorization|\b[as]k|密码|密钥)\s*[:=：]|\bsk-[\w-]{16,}|:\/\/[^/\s]*@|-----BEGIN [A-Z ]*PRIVATE KEY-----/i;
const required = message => ({ required: true, whitespace: true, message });
const noCredentials = {
  validator: (_, value) => secret.test(value)
    ? Promise.reject(new Error('请移除密码、密钥或令牌'))
    : Promise.resolve(),
};
const label = (choices, value) => choices.find(choice => choice.value === value)?.label || value;
const optionFor = item => ({ value: item.id, label: item.name, disabled: item.status !== 'enabled' });

function safeLink(value) {
  if (!/^https?:\/\/[^/\s]/i.test(value)) return false;
  try {
    const url = new URL(value);
    return !url.username && !url.password && !/[\s\\]/.test(value)
      && !secret.test(decodeURIComponent(value.replace(/\+/g, ' ')));
  } catch { return false; }
}

function applicationIdFromLink(value) {
  if (!safeLink(value)) return undefined;
  const ids = new URL(value).searchParams.getAll('id');
  if (!ids.length) return undefined;
  return ids.length === 1 && applicationIdPattern.test(ids[0]) ? ids[0] : null;
}

function shortLink(value) {
  if (!safeLink(value)) return '';
  const url = new URL(value);
  return url.host + url.pathname.replace(/\/$/, '');
}

function Address({ value, title, disabled, link, linkText }) {
  if (!value || (link && !safeLink(value))) return null;
  return (
    <Typography.Text className="entry-address" copyable={!disabled && { text: value, tooltips: [`复制${title}`, '已复制'] }}>
      {link && !disabled ? (
        <a href={value} target="_blank" rel="noopener noreferrer" title={value}><LinkOutlined /> {linkText || value}</a>
      ) : <span title={value}>{linkText || value}</span>}
    </Typography.Text>
  );
}

function ApplicationAccess({ item, disabled }) {
  return (
    <div className="application-access">
      <div className="application-id">
        <span className="hint-text">应用 ID</span>
        <Address title="应用 ID" value={item.applicationId} disabled={disabled} />
      </div>
      <Address title="K8s 地址" value={item.url} link linkText="打开 K8s" disabled={disabled} />
    </div>
  );
}

function endpoint(item) {
  return item.host && `${item.host.includes(':') ? `[${item.host}]` : item.host}:${item.port}`;
}

// Only a matching database endpoint can select the protocol. A separate
// admin portal's path, parameters and credentials never enter the URI.
function databaseProtocol(item) {
  if (!safeLink(item.url)) return '';
  const url = new URL(item.url);
  const port = url.port || (url.protocol === 'https:' ? '443' : '80');
  const host = url.hostname.replace(/^\[|\]$/g, '');
  return host === item.host.toLowerCase() && port === String(item.port) ? url.protocol : '';
}

export function connectionUri(item) {
  if (item.kind !== 'database' || !item.host || !item.port || !/^[\w.:-]+$/.test(item.host)) return '';
  if (['milvus', 'elasticsearch'].includes(item.engine)) return `${databaseProtocol(item) || 'https:'}//${endpoint(item)}`;
  if (item.engine === 'clickhouse') {
    const protocol = databaseProtocol(item);
    const db = /^[\w][\w.-]{0,127}$/.test(item.databaseNames || '') ? `?database=${item.databaseNames}` : '';
    return protocol && `${protocol}//${endpoint(item)}/${db}`;
  }
  const protocol = ['starrocks', 'oceanbase'].includes(item.engine) ? 'mysql' : item.engine;
  if (!['mysql', 'postgresql', 'mongodb', 'redis'].includes(protocol)) return '';
  if (!/^[\p{L}\p{N}_.-]+$/u.test(item.databaseNames || '')) return '';
  if (item.engine === 'redis' && !/^\d+$/.test(item.databaseNames)) return '';
  return `${protocol}://${endpoint(item)}/${encodeURIComponent(item.databaseNames)}`;
}

const modelNames = value => (value || '').split(/[,，\r\n]+/).map(name => name.trim()).filter(Boolean);

export function ResourceValue({ title, value, disabled, link }) {
  const [expanded, setExpanded] = useState(false);
  if (title === '命令行连接') return (
    <div className="connection-command" data-expanded={expanded}>
      <Address title={title} value={value} disabled={disabled} />
      <Button type="text" size="small" aria-expanded={expanded} aria-label={expanded ? '收起命令' : '展开命令'}
        icon={expanded ? <UpOutlined /> : <DownOutlined />} onClick={() => setExpanded(!expanded)} />
      {expanded && <small className="hint-text">复制到终端运行，按提示输入账号和密码或密钥。</small>}
    </div>
  );
  if (title === '模型名称') {
    const models = modelNames(value);
    return (
      <div className="resource-models">
        {(expanded ? models : models.slice(0, 4)).map((model, index) => (
          <Address key={index} title="模型名称" value={model} disabled={disabled} />
        ))}
        {models.length > 4 && <Button type="link" size="small" aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}>{expanded ? '收起' : `展开其余 ${models.length - 4} 个模型`}</Button>}
      </div>
    );
  }
  return <Address title={title} value={value} disabled={disabled} link={link} />;
}

function EntryIcon({ kind }) {
  const Icon = Object.hasOwn(icons, kind) ? icons[kind] : LinkOutlined;
  return <span className="entry-icon" aria-hidden="true"><Icon /></span>;
}

export function DetailLink({ title, value, disabled }) {
  const [expanded, setExpanded] = useState(false);
  const short = shortLink(value);
  return (
    <div className="entry-detail-link">
      <Address title={title} value={value} link disabled={disabled}
        linkText={value.length > 72 && !expanded ? short.slice(0, 60) + '…' : value} />
      {value.length > 72 && <button type="button" className="entry-name" aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}>{expanded ? '收起链接' : '显示完整链接'}</button>}
    </div>
  );
}

function EntrySection({ title, fields, disabled, children }) {
  const rows = fields.filter(([, value]) => value);
  if (!rows.length && !children) return null;
  return (
    <section className="entry-section">
      <h3>{title}</h3>
      {rows.length > 0 && <dl>
        {rows.map(([name, value, mode]) => (
          <div key={name} className={name === '命令行连接' ? 'entry-command-row' : undefined}>
            <dt>{name}</dt>
            <dd>{mode === 'link' ? <DetailLink title={name} value={value} disabled={disabled} />
              : mode === 'text' ? value : <ResourceValue title={name} value={value} disabled={disabled} />}</dd>
          </div>
        ))}
      </dl>}
      {children}
    </section>
  );
}

function EntryDetails({ item, options, close, disabled, can, refresh, setup }) {
  const database = item.kind === 'database';
  const k8s = item.kind === 'k8s';
  return (
    <Drawer open title="资源详情" onClose={close} width="min(532px, 100vw)" extra={
      <div className="entry-state"><EnvironmentTag value={item.environment} options={options.environment} /><Status status={item.status} /></div>
    }>
      <div className="entry-details">
        <header>
          <EntryIcon kind={item.kind} />
          <div>
            <h2>{item.name}</h2>
            <p>{[label(options.resource_type, item.kind), item.project,
              item.service || '项目共用'].join('  /  ')}</p>
          </div>
        </header>
        <EntrySection title={database ? '连接信息' : '访问地址与配置'} disabled={disabled} fields={[
          ['数据库类型', label(options.database_engine, item.engine), 'text'],
          ['连接地址', endpoint(item)], ['库名', item.databaseNames], ['连接串', connectionUri(item)],
          [k8s ? '应用 ID' : '应用标识', item.applicationId], ['模型名称', item.modelNames],
          [k8s ? 'K8s 地址' : '资源链接', safeLink(item.url) && item.url, 'link'],
          ['连接方式', item.connectionMethod, 'text'], ['命令行连接', item.connectionCommand],
        ]} />
        <EntrySection title="访问凭据" disabled={disabled}
          fields={[['账号别名', item.accountAlias], ['密码管理器条目名', item.credentialRef]]}>
          {credentialLabels(item.kind) && <ResourceCredentials item={item} environments={options.environment} can={can} refresh={refresh} disabled={disabled} setup={setup} />}
        </EntrySection>
        <EntrySection title="对接信息" disabled={disabled} fields={[['对接人', item.owner, 'text'], ['联系方式', item.contact]]} />
      </div>
    </Drawer>
  );
}

function EntryFields({ form, options, projects, services, locked }) {
  const kind = Form.useWatch('kind', form);
  const projectId = Form.useWatch('projectId', form);
  const choices = services.filter(item => item.projectId === projectId).map(optionFor);
  const needsLink = linkTypes.includes(kind);
  const k8s = kind === 'k8s';
  const application = applicationKinds.includes(kind);
  const credential = credentialLabels(kind);
  const address = Form.useWatch('url', form);
  const linkedId = k8s ? applicationIdFromLink(address) : undefined;
  const previousId = useRef();

  useEffect(() => {
    // Follow edits to an imported ID, while preserving an ID typed by the user.
    const current = form.getFieldValue('applicationId');
    if (k8s && (!current || current === previousId.current)) {
      form.setFieldValue('applicationId', linkedId || '');
    }
    previousId.current = linkedId;
  }, [form, k8s, linkedId]);

  const select = (field, title, choices) => (
    <Form.Item name={field} label={title} rules={[required(`请选择${title}`)]}>
      <Select disabled={locked} placeholder={`选择${title}`}
        labelRender={field === 'environment' ? ({ value }) => <EnvironmentTag value={value} options={choices} /> : undefined}
        options={choices.map(option => ({
        ...option, disabled: option.status !== 'enabled',
      }))} />
    </Form.Item>
  );
  return (
    <div className="entry-form">
      <Alert className="page-alert" showIcon type={locked ? 'warning' : 'info'} message={locked
        ? '已加密保存凭据。更换资源归属、类型、环境、链接、应用标识或数据库连接目标前，请由超级管理员在详情中清除凭据。'
        : credential ? `资源保存后，超级管理员可在详情中单独加密保存${credential.label}。${warning}` : warning} />
      <div className="inline-form-row">
        <Form.Item name="projectId" label="项目" rules={[required('请选择项目')]}>
          <Select disabled={locked} showSearch optionFilterProp="label" placeholder="选择项目" options={projects.map(optionFor)}
            onChange={() => form.setFieldValue('serviceId', '')} />
        </Form.Item>
        <Form.Item name="serviceId" label="服务">
          <Select showSearch optionFilterProp="label" disabled={locked || !projectId} placeholder="先选择项目"
            options={[{ value: '', label: '项目共用（所有服务）' }, ...choices]} />
        </Form.Item>
        {select('kind', '资源类型', options.resource_type)}
        {select('environment', '环境', options.environment)}
      </div>
      <Form.Item name="name" label={k8s ? '应用名称' : '资源名称'} rules={[nameRequired, noCredentials]}>
        <Input maxLength={96} placeholder={k8s ? '请输入部署平台中的应用名称' : application ? '请输入应用或审核服务名称' : '请输入资源名称'} />
      </Form.Item>
      {kind === 'database' && (
        <>
          <div className="inline-form-row">
            {select('engine', '数据库类型', options.database_engine)}
            <Form.Item name="port" label="端口" rules={[{ required: true, type: 'integer', min: 1, max: 65535, message: '请输入 1 至 65535 的整数' }]}>
              <InputNumber disabled={locked} placeholder="例如 3306" style={{ width: '100%' }} />
            </Form.Item>
          </div>
          <Form.Item name="host" label="主机地址" rules={[required('请输入主机地址'), noCredentials]}>
            <Input disabled={locked} maxLength={255} placeholder="数据库主机名或 IP 地址" />
          </Form.Item>
          <Form.Item name="databaseNames" label="库名" rules={[required('请输入库名'), noCredentials]}>
            <Input disabled={locked} maxLength={512} placeholder="可填多个，例如 course, course_task" />
          </Form.Item>
          <Form.Item name="connectionMethod" label="连接方式" rules={[noCredentials]}
            extra="保存后会为支持的数据库生成不带密码的命令行连接方式，可在详情中复制。">
            <Input maxLength={255} placeholder="例如 先申请只读权限，再通过数据库平台连接（选填）" />
          </Form.Item>
        </>
      )}
      <Form.Item name="url" label={k8s ? 'K8s 地址' : '资源链接'} normalize={value => value.trim()} rules={[
        ...(needsLink ? [required(k8s ? '请输入 K8s 地址' : '请输入资源链接')] : []),
        { validator: (_, value) => !value || safeLink(value) ? Promise.resolve()
          : Promise.reject(new Error('请输入不含账号、密码或令牌的 HTTP 或 HTTPS 链接')) },
        { validator: (_, value) => k8s && applicationIdFromLink(value) === null
          ? Promise.reject(new Error('K8s 地址中的 id 参数需要唯一且有效')) : Promise.resolve() },
      ]}>
        <Input disabled={locked} placeholder={k8s ? '粘贴应用详情地址，自动读取 id 参数' : `请输入 HTTP 或 HTTPS 链接${needsLink ? '' : '（选填）'}`} maxLength={1024} />
      </Form.Item>
      {k8s && (
        <Form.Item name="applicationId" label="应用 ID" preserve={false} dependencies={['url']}
          normalize={value => value.trim()} rules={[
            required('请输入应用 ID'),
            { pattern: applicationIdPattern, message: '应用 ID 限 1 至 64 位，可用字母、数字、点、下划线和短横线' },
            { validator: (_, value) => {
              const id = applicationIdFromLink(form.getFieldValue('url'));
              return id && value && id !== value ? Promise.reject(new Error('应用 ID 与 K8s 地址中的 id 不一致')) : Promise.resolve();
            } },
          ]}>
          <Input maxLength={64} placeholder="地址中没有 id 时请手动填写" />
        </Form.Item>
      )}
      {application && (
        <>
          <Form.Item name="applicationId" label="应用标识" preserve={false} normalize={value => value.trim()}
            rules={[noCredentials, { pattern: applicationIdPattern, message: '应用标识限 1 至 64 位，可用字母、数字、点、下划线和短横线' }]}>
            <Input disabled={locked} maxLength={64} placeholder="选填，填写非保密的应用 ID，请勿粘贴密钥" />
          </Form.Item>
          <Form.Item name="modelNames" label="模型名称" preserve={false}
            rules={[noCredentials, { max: 2048, message: '模型名称合计最多 2048 个字符' }]}>
            <Input.TextArea maxLength={2048} autoSize={{ minRows: 2, maxRows: 5 }} placeholder="选填，多个模型用逗号或换行分隔" />
          </Form.Item>
        </>
      )}
      <div className="inline-form-row">
        <Form.Item name="owner" label="对接人" dependencies={['url', 'kind']} rules={[
          noCredentials,
          { validator: (_, value) => {
            const type = form.getFieldValue('kind');
            if (!type || value?.trim() || linkTypes.includes(type) || credentialLabels(type)) return Promise.resolve();
            if (type === 'contact') return Promise.reject(new Error('请输入对接人'));
            return form.getFieldValue('url') ? Promise.resolve() : Promise.reject(new Error('请填写资源链接或对接人'));
          } },
        ]}>
          <Input maxLength={96} placeholder={kind === 'contact' ? '姓名或团队' : '姓名或团队（选填）'} />
        </Form.Item>
        <Form.Item name="contact" label="联系方式" rules={[noCredentials]}><Input maxLength={128} placeholder="例如 课程研发群（选填）" /></Form.Item>
        <Form.Item name="accountAlias" label="账号别名" rules={[noCredentials]}><Input autoComplete="off" maxLength={96} placeholder="选填，仅填写便于识别的别名" /></Form.Item>
        <Form.Item name="credentialRef" label="密码管理器条目名" rules={[noCredentials]}><Input autoComplete="off" maxLength={128} placeholder="例如 团队密码库 / 课程只读（选填）" /></Form.Item>
      </div>
    </div>
  );
}

export function matchesEnvironment(item, environment) {
  return !environment || item.environment === environment || item.environment === 'shared';
}

export function matchesEntry(item, options, term) {
  if (!term.trim()) return true;
  const text = [
    item.project, item.service, item.name, item.owner, item.contact, item.url, item.applicationId, item.modelNames,
    endpoint(item), item.databaseNames, item.connectionMethod, credentialStatus(item),
    credentialLabels(item.kind) && (item.hasCredentials ? '已保存凭据' : '未保存凭据'),
    label(options.environment, item.environment), label(options.resource_type, item.kind), label(options.database_engine, item.engine),
  ].join(' ').toLowerCase();
  return term.trim().toLowerCase().split(/\s+/).every(word => text.includes(word));
}

function EntryAccess({ item, disabled }) {
  if (item.kind === 'k8s') return <ApplicationAccess item={item} disabled={disabled} />;
  const url = shortLink(item.url);
  const database = item.kind === 'database';
  const models = modelNames(item.modelNames);
  const application = applicationKinds.includes(item.kind);
  const info = database ? item.databaseNames : application ? [
    url && item.applicationId,
    models.length && `${models[0]}${models.length > 1 ? ` +${models.length - 1}` : ''}`,
  ].filter(Boolean).join(' · ') : item.contact && url ? item.contact : '';
  const value = database ? endpoint(item) : url ? item.url : item.applicationId || item.contact || item.owner;
  const title = database ? '连接地址' : url ? '链接' : item.applicationId ? '应用标识' : '对接信息';
  return (
    <div className="entry-stack entry-access">
      <Address title={title} value={value} link={!database && !!url} linkText={database ? '' : url} disabled={disabled} />
      {info && <span className="hint-text" title={models.length ? models.join('、') : info}>{info}</span>}
      {!value && !info && <span className="hint-text">—</span>}
    </div>
  );
}

const pageSize = 20;

export function EntryPage({ data, can, mutate, refresh, loading, navigate, search }) {
  const { modal } = App.useApp();
  const { entries, options, projects = [], services = [] } = data;
  const params = new URLSearchParams(search);
  const serviceId = params.get('serviceId');
  const projectId = params.get('projectId');
  const entryId = params.get('entryId');
  const scoped = services.find(item => item.id === serviceId);
  const project = projects.find(item => item.id === (scoped?.projectId || projectId));
  const [term, setTerm] = usePageState('term', '');
  const [selection, setSelection] = usePageState('selection', {});
  const [source] = usePageState('source');
  const [page, setPage] = usePageState('page', 1);
  const listRef = useRef(null);
  const byService = can('services.read') && !scoped;
  const selectedService = byService && services.find(item => item.id === selection.serviceId);
  const filters = { ...selection, projectId: project?.id || selection.projectId };
  const selectedProject = filters.projectId || selectedService?.projectId;
  const [editor, setEditor] = useState(null);
  const [drawer, setDrawer] = useState(() => entryId ? { id: entryId } : null);
  const { lg, xl } = Grid.useBreakpoint();
  const inactive = new Set([...projects, ...services].filter(item => item.status !== 'enabled').map(item => item.id));
  const unavailable = item => item.status !== 'enabled' || inactive.has(item.projectId) || inactive.has(item.serviceId);
  const noProject = !projects.some(item => item.status === 'enabled');
  const blocked = noProject || inactive.has(selectedProject) || inactive.has(serviceId || selectedService?.id);
  if (!can('entries.read')) return <Alert showIcon type="warning" message="当前账号没有项目资源查看权限。" />;
  if ((serviceId && (!scoped || !project)) || (projectId && project?.id !== projectId)) return <Empty className="surface empty-page" description="项目或服务不存在或已移除">
    <Button onClick={() => navigate('/entries')}>查看全部资源</Button>
  </Empty>;
  const inScope = entries.filter(item => (!project || item.projectId === project.id) &&
    (!scoped || !item.serviceId || item.serviceId === scoped.id));
  const detail = drawer && inScope.find(item => item.id === drawer.id);
  const hasOwners = inScope.some(item => item.owner);
  const rows = inScope.filter(item => (!selectedProject || selectedProject === item.projectId)
    && (!byService || !selection.serviceId || (selectedService && (!item.serviceId || item.serviceId === selectedService.id)))
    && (!selection.kind || selection.kind === item.kind)
    && matchesEnvironment(item, selection.environment) && matchesEntry(item, options, term));
  const includeShared = selection.environment && selection.environment !== 'shared';
  const current = Math.max(1, Math.min(page, Math.ceil(rows.length / pageSize)));
  const filtered = term || Object.values(selection).some(Boolean);

  function closeDrawer() {
    setDrawer(null);
    if (entryId) {
      params.delete('entryId');
      const query = params.toString();
      navigate(query ? `/entries?${query}` : '/entries', true);
    }
  }

  function changeFilters(next, query = term) {
    if (drawer) closeDrawer();
    if (listRef.current?.getBoundingClientRect().top < 58) listRef.current.scrollIntoView({ block: 'start' });
    setSelection(next);
    setTerm(query);
    setPage(1);
  }

  function confirm(action, item) {
    const deleting = action === 'delete';
    if (deleting && item.hasCredentials) {
      modal.info({
        title: '请先清除凭据', content: '该资源仍保存了加密凭据。请由超级管理员在资源详情中清除凭据后再删除资源。',
        okText: '查看详情', onOk: () => setDrawer({ id: item.id }),
      });
      return;
    }
    const enabling = item.status === 'disabled';
    const verb = deleting ? '删除' : enabling ? '启用' : '停用';
    const path = `/api/entries/${item.id}`;
    modal.confirm({
      title: `${verb}资源`, content: <>
        <p className="entry-state"><EnvironmentTag value={item.environment} options={options.environment} />
          {[item.project, item.service || '项目共用'].join(' / ')}</p>
        确定{verb}「{item.name}」？{deleting && '删除后无法恢复。'}
      </>,
      okText: verb, okButtonProps: { danger: deleting },
      onOk: () => deleting ? mutate(path, 'DELETE', undefined, '资源已删除')
        : mutate(`${path}/status`, 'PATCH', { status: enabling ? 'enabled' : 'disabled' }, `资源已${verb}`),
    });
  }

  function identity(item) {
    const credentials = credentialStatus(item);
    const category = label(options.resource_type, item.kind);
    return (
      <div className="entry-identity">
        <EntryIcon kind={item.kind} />
        <div className="entry-stack">
          <div className="entry-title">
            <button className="entry-name cell-title" type="button" title={item.name} onClick={() => setDrawer({ id: item.id })}>{item.name}</button>
            {credentials && <Tooltip title={credentials}>
              <span className="entry-credential-icon" aria-label={credentials} role="img">
                {item.hasCredentials ? <LockOutlined /> : <UnlockOutlined />}
              </span>
            </Tooltip>}
          </div>
          <span className="hint-text">
            {lg && !xl && item.status === 'disabled' && '停用 · '}{category}
            {item.engine && ` · ${label(options.database_engine, item.engine)}`}
          </span>
        </div>
      </div>
    );
  }

  const environment = item => <EnvironmentTag value={item.environment} options={options.environment} />;
  function openService(id) {
    if (scoped && source?.includes('serviceId=')) return navigate(source);
    navigate('/services?serviceId=' + encodeURIComponent(id), false, {
      source: '/entries' + search, selection: { environment: selection.environment, kind: selection.kind }, term,
    });
  }
  const association = item => (
    <div className="entry-stack entry-association">
      <span title={item.project}>{item.project}</span>
      {item.service && can('services.read')
        ? <button type="button" className="entry-name hint-text" onClick={() => openService(item.serviceId)}>{item.service}</button>
        : <span className="hint-text" title={item.service}>{item.service || '项目共用'}</span>}
    </div>
  );
  const actions = item => (
    <div className="action-row entry-actions">
      <Button type="link" onClick={() => setDrawer({ id: item.id })}>详情</Button>
      <CatalogRowActions item={item} resource="entries" can={can} edit={item => setEditor({ item })} confirm={confirm} hideEmpty />
    </div>
  );
  const columns = !lg ? [
    { key: 'entry', render: (_, item) => (
      <div className="entry-card">
        <div className="entry-card-edge">{identity(item)}{environment(item)}</div>
        {association(item)}
        <EntryAccess item={item} disabled={unavailable(item)} />
        <div className="entry-card-edge"><Status status={item.status} /><span title={item.owner}>{item.owner}</span>{actions(item)}</div>
      </div>
    ) },
  ] : [
    { title: '资源名称', key: 'name', render: (_, item) => identity(item) },
    { title: '项目 / 服务', key: 'project', width: hasOwners && xl ? '15%' : '17%', render: (_, item) => association(item) },
    { title: '环境', key: 'environment', width: 68, render: (_, item) => environment(item) },
    { title: '地址 / 连接信息', key: 'address', width: hasOwners && xl ? '23%' : '29%',
      render: (_, item) => <EntryAccess item={item} disabled={unavailable(item)} /> },
    { title: '对接人', dataIndex: 'owner', hidden: !hasOwners || !xl, width: '9%', ellipsis: true, render: value => value || '—' },
    { title: '状态', dataIndex: 'status', hidden: !xl, width: 76, render: value => <Status status={value} /> },
    { title: '操作', key: 'actions', width: 138, align: 'right', render: (_, item) => actions(item) },
  ];
  const filter = (key, title, choices) => (
    <Select allowClear showSearch optionFilterProp="label" value={filters[key]} aria-label={`按${title}筛选`}
      popupMatchSelectWidth={key === 'serviceId' ? 246 : true}
      labelRender={key === 'serviceId' ? ({ label }) => selectedService?.name || label : undefined}
      placeholder={lg || scoped ? `全部${title}` : key === 'kind' ? '类型' : title} options={choices} onChange={value => changeFilters(key === 'projectId'
        ? { ...selection, projectId: value, serviceId: undefined } : { ...selection, [key]: value })} />
  );
  const enabledValue = (choices, value) => choices.find(option => option.status === 'enabled' && option.value === value)?.value;

  return (
    <>
      {project && <div className="entry-context">
        {scoped && can('services.read') && <Button type="link" onClick={() => navigate(source || `/services?serviceId=${encodeURIComponent(scoped.id)}`)}>
          {source && !source.includes('serviceId=') ? '返回服务列表' : '返回服务详情'}
        </Button>}
        {!scoped && can('projects.read') && <Button type="link" onClick={() => navigate('/projects')}>返回项目列表</Button>}
        <Button type="link" onClick={() => navigate('/entries', false, {})}>查看全部资源</Button>
      </div>}
      <PageHeading title="项目资源" count={rows.length} description={scoped ? `${project.name} / ${scoped.name} · 含项目共用资源` : project?.name}
        actions={<>
          <Tooltip title="刷新列表">
            <Button aria-label="刷新列表" icon={<ReloadOutlined />} onClick={refresh} loading={loading} />
          </Tooltip>
          {can('entries.create') && <Button type="primary" disabled={blocked} icon={<PlusOutlined aria-hidden="true" />}
            onClick={() => setEditor({})}>新建资源</Button>}
        </>} />
      {!loading && drawer && !detail && <Alert type="warning" className="page-alert" showIcon closable
        message="资源已移除或不在当前项目和服务范围内。" onClose={closeDrawer} />}
      {blocked && can('entries.create') && <Alert showIcon type="info" className="page-alert"
        message={noProject ? '请先创建或启用一个项目，再添加资源。' : '当前项目或服务已停用，无法新增资源。'}
        action={can('projects.read') && <Button size="small" onClick={() => navigate('/projects')}>项目列表</Button>} />}
      <section ref={listRef} className="surface entry-list">
        <div className="table-toolbar" style={{ '--filter-count': 1 + Number(!project) + Number(byService) }}>
          <Input allowClear prefix={<SearchOutlined />} value={term} onChange={event => changeFilters(selection, event.target.value)}
            aria-label="搜索项目资源" placeholder="搜索资源、服务、库名、地址或模型" />
          {!project && filter('projectId', '项目', projects.map(item => ({ value: item.id, label: item.name })))}
          {byService && filter('serviceId', '服务', services.filter(item => !filters.projectId || item.projectId === filters.projectId)
            .map(item => ({ value: item.id, label: filters.projectId ? item.name :
              [item.name, projects.find(p => p.id === item.projectId)?.name].filter(Boolean).join(' · ') })))}
          {filter('kind', '资源类型', options.resource_type)}
          <EnvironmentSwitch label="按环境筛选" options={options.environment} value={selection.environment}
            onChange={environment => changeFilters({ ...selection, environment })} />
        </div>
        {filtered && <div className="hint-text entry-filter-hint" aria-live="polite">
          <span>匹配 {rows.length} 项{includeShared && `，含通用 ${rows.filter(item => item.environment === 'shared').length} 项`}
            {selectedService && ` · 项目共用 ${rows.filter(item => !item.serviceId).length} 项`}</span>
          <button type="button" className="entry-name list-action" onClick={() => changeFilters({}, '')}>清空筛选</button>
        </div>}
        <Table rowKey="id" tableLayout="fixed" columns={columns} showHeader={Boolean(lg)} loading={loading}
          size="middle" pagination={false} dataSource={rows.slice((current - 1) * pageSize, current * pageSize)}
          locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={inScope.length ? '没有匹配的资源' : '暂无项目资源'} /> }} />
        <div className="table-footer">
          <span className="hint-text">共 {rows.length} 条资源</span>
          <Pagination hideOnSinglePage current={current} pageSize={pageSize}
            showSizeChanger={false} simple={!lg} size="small" total={rows.length} onChange={next => {
              setPage(next);
              listRef.current?.scrollIntoView({ block: 'start' });
            }} />
        </div>
      </section>
      {detail && <EntryDetails key={detail.id} item={detail} options={options} disabled={unavailable(detail)}
        can={can} refresh={refresh} setup={drawer.setup} close={closeDrawer} />}
      {editor && (
        <FormDialog editor={editor} resource="entries" name="资源" width={620} close={() => setEditor(null)} mutate={mutate}
          onSaved={item => {
            if (!editor.item && credentialLabels(item?.kind) && can('entries.credential_edit')) {
              setDrawer({ id: item.id, setup: true });
            }
          }}
          initialValues={editor.item || {
            projectId: selectedProject, serviceId: scoped?.id || selectedService?.id || '', kind: enabledValue(options.resource_type, filters.kind),
            environment: enabledValue(options.environment, filters.environment || 'shared'),
          }}>
          {form => <EntryFields form={form} options={options} projects={projects} services={services} locked={!!editor.item?.hasCredentials} />}
        </FormDialog>
      )}
    </>
  );
}
