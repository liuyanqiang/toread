import { useEffect, useState } from 'react';
import { usePageState } from '../PageMemory';
import { Alert, App, Button, Empty, Form, Grid, Input, InputNumber, Modal, Select, Skeleton, Table, Typography } from 'antd';
import { CodeOutlined, LockOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { request } from '../api';
import { PageHeading, Status } from '../ui';
import { CatalogRowActions, CatalogToolbar, FormDialog, codeRules, nameRequired, statusOptions } from './Catalog';
import './dictionaries.css';

function filterRows(rows, term, status) {
  const query = term.trim().toLowerCase();
  return rows.filter(row => (!status || row.status === status)
    && [row.name, row.code ?? row.value, row.description].some(text => text?.toLowerCase().includes(query)))
    .sort((a, b) => a.sort - b.sort);
}

function CopyText({ text, label, children }) {
  return (
    <Typography.Text className="dictionary-copy" copyable={{ text, tooltips: [`复制${label}`, '已复制'] }}>
      {children || <span className="code-text">{text}</span>}
    </Typography.Text>
  );
}

function OptionsDialog({ dictionary, close }) {
  const endpoint = `/api/dictionaries/${dictionary.code}/options`;
  const [json, setJson] = useState('');
  const [error, setError] = useState('');
  useEffect(() => {
    let current = true;
    request(endpoint)
      .then(options => { if (current) setJson(JSON.stringify(options, null, 2)); })
      .catch(reason => { if (current) setError(reason.message); });
    return () => { current = false; };
  }, [endpoint]);

  return (
    <Modal open title={`选项接口 · ${dictionary.name}`} onCancel={close} footer={null} width={580}>
      <div className="dictionary-endpoint"><strong>GET</strong><CopyText text={endpoint} label="接口地址" /></div>
      <p className="modal-description">需字典查看权限。按排序值返回已启用的选项，类型停用时返回空数组。</p>
      {error ? <Alert type="error" showIcon message={error} /> : json ? (
        <>
          <CopyText text={json} label=" JSON">响应 JSON</CopyText>
          <pre className="dictionary-json code-text">{json}</pre>
        </>
      ) : <Skeleton active paragraph={{ rows: 3 }} />}
    </Modal>
  );
}

function DictionaryEditor({ editor, mutate, close, onSaved }) {
  const { item, dictionary } = editor;
  const name = dictionary ? '字典项' : '字典类型';
  const initialValues = item || { sort: 100, status: 'enabled', dictionaryId: dictionary?.id };
  return (
    <FormDialog editor={editor} resource={dictionary ? 'dictionary-items' : 'dictionaries'} name={name}
      close={close} mutate={mutate} initialValues={initialValues} width={520} onSaved={onSaved}>
      {() => (
        <>
          {dictionary && (
            <Form.Item name="dictionaryId" label="所属字典">
              <Select disabled options={[{ value: dictionary.id, label: `${dictionary.name}（${dictionary.code}）` }]} />
            </Form.Item>
          )}
          <div className="inline-form-row">
            <Form.Item name="name" label="名称" rules={[nameRequired]}>
              <Input autoFocus placeholder={dictionary ? '例如 生产' : '例如 部署环境'} maxLength={64} />
            </Form.Item>
            {dictionary ? (
              <Form.Item name="value" label="字典值" rules={[{ required: true, whitespace: true, message: '请输入字典值' }]}
                extra={!item && '按字符串保存，创建后不可修改。'}>
                <Input placeholder="例如 prod 或 01" disabled={Boolean(item)} maxLength={128} />
              </Form.Item>
            ) : (
              <Form.Item name="code" label="字典编码" rules={codeRules} extra={!item && '用于选项接口，创建后不可修改。'}>
                <Input placeholder="例如 deploy_env" disabled={Boolean(item)} maxLength={48} />
              </Form.Item>
            )}
          </div>
          <div className="inline-form-row">
            <Form.Item name="sort" label="排序" rules={[{ required: true, type: 'integer', min: 0, max: 65535, message: '请输入 0 至 65535 的整数' }]}>
              <InputNumber min={0} max={65535} precision={0} style={{ width: '100%' }} />
            </Form.Item>
            {!item && <Form.Item name="status" label="状态"><Select options={statusOptions} /></Form.Item>}
          </div>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={3} maxLength={255} showCount placeholder={`说明${name}的用途（选填）`} />
          </Form.Item>
        </>
      )}
    </FormDialog>
  );
}

function ItemTable({ dictionary, can, refresh, loading, edit, confirm }) {
  const [term, setTerm] = usePageState(dictionary.id + ':term', '');
  const [status, setStatus] = usePageState(dictionary.id + ':status');
  const compact = !Grid.useBreakpoint().sm;
  const rows = filterRows(dictionary.items, term, status);
  const canItem = key => can(key.replace('dictionaries.', 'dictionaries.item_'));
  const editable = ['update', 'toggle', 'delete'].some(action => can(`dictionaries.item_${action}`));
  const actions = item => <CatalogRowActions item={item} resource="dictionaries" can={canItem} edit={edit} confirm={confirm} />;
  const columns = compact ? [
    { key: 'summary', render: (_, item) => (
      <div className="dictionary-item-compact">
        <div><strong className="cell-title">{item.name}</strong><Status status={item.status} /></div>
        <CopyText text={item.value} label="字典值" />
        {item.description && <span className="hint-text">{item.description}</span>}
        <div><span className="hint-text">排序 {item.sort}</span>{editable && actions(item)}</div>
      </div>
    ) },
  ] : [
    { title: '字典项', dataIndex: 'name', render: (name, item) => (
      <div className="stack-cell">
        <span className="cell-title">{name}</span>
        {item.description && <span className="hint-text">{item.description}</span>}
      </div>
    ) },
    { title: '字典值', dataIndex: 'value', render: value => <CopyText text={value} label="字典值" /> },
    { title: '排序', dataIndex: 'sort', width: 74, sorter: (a, b) => a.sort - b.sort },
    { title: '状态', dataIndex: 'status', width: 84, render: value => <Status status={value} /> },
    { title: '操作', key: 'actions', width: 110, hidden: !editable, render: (_, item) => actions(item) },
  ];
  return (
    <>
      <CatalogToolbar term={term} setTerm={setTerm} status={status} setStatus={setStatus}
        placeholder={compact ? '搜索' : '搜索字典项或值'} refresh={refresh} loading={loading} />
      <Table rowKey="id" columns={columns} dataSource={rows} loading={loading} size="middle" showHeader={!compact}
        tableLayout="fixed" pagination={{ hideOnSinglePage: true, pageSize: 20, size: 'small', showSizeChanger: false }}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={dictionary.items.length ? '暂无匹配字典项' : '当前类型还没有字典项'} /> }} />
      {(term || status) && <div className="table-footer">
        <span className="hint-text">匹配 {rows.length} / {dictionary.items.length} 个字典项</span>
        <Button type="link" size="small" onClick={() => { setTerm(''); setStatus(undefined); }}>清除筛选</Button>
      </div>}
    </>
  );
}

export function DictionaryPage({ data, can, mutate, refresh, loading }) {
  const { modal } = App.useApp();
  const [selectedId, setSelectedId] = usePageState('selectedId', null);
  const [search, setSearch] = usePageState('search', '');
  const [status, setStatus] = usePageState('status');
  const [editor, setEditor] = useState(null);
  const [preview, setPreview] = useState(false);
  const stacked = !Grid.useBreakpoint().lg;
  const visible = filterRows(data, stacked ? '' : search, status);
  const active = visible.find(row => row.id === selectedId) || visible[0];
  const canAddItem = can('dictionaries.item_create');

  async function confirm(action, row) {
    const isItem = Boolean(row.dictionaryId);
    const name = isItem ? '字典项' : '字典类型';
    const endpoint = `/api/${isItem ? 'dictionary-items' : 'dictionaries'}/${row.id}`;
    const deleting = action === 'delete';
    const enabling = row.status === 'disabled';
    const verb = deleting ? '删除' : enabling ? '启用' : '停用';
    if (deleting && !isItem && row.items.length) {
      modal.warning({ title: '无法删除字典类型', content: `请先删除「${row.name}」下的 ${row.items.length} 个字典项。` });
      return;
    }
    const note = deleting ? '删除后无法恢复。' : isItem
      ? '选项接口仅返回已启用类型下已启用的字典项。'
      : enabling ? '选项接口将返回已启用的字典项。' : '停用后选项接口将返回空数组，字典项状态保持不变。';
    await modal.confirm({
      title: `${verb}${name}`, content: `确定${verb}「${row.name}」？${note}`,
      okText: verb, okButtonProps: { danger: deleting },
      onOk: () => deleting ? mutate(endpoint, 'DELETE', undefined, `已删除${name}`)
        : mutate(`${endpoint}/status`, 'PATCH', { status: enabling ? 'enabled' : 'disabled' }, `已${verb}${name}`),
    });
  }

  return (
    <div className="dictionary-page">
      <PageHeading title="数据字典" count={data.length}
        actions={
          <>
            {can('dictionaries.create') && <Button type={canAddItem && active ? 'default' : 'primary'}
              icon={<PlusOutlined aria-hidden="true" />} onClick={() => setEditor({})}>新建字典类型</Button>}
            {canAddItem && <Button type="primary" disabled={!active} icon={<PlusOutlined aria-hidden="true" />}
              onClick={() => setEditor({ dictionary: active })}>新建字典项</Button>}
          </>
        } />
      <div className="surface dictionary-layout">
        <section className="dictionary-types" aria-label="字典类型列表">
          <div className="dictionary-types-heading">
            <h2>字典类型</h2>
            <Select size="small" allowClear value={status} onChange={setStatus} options={statusOptions}
              placeholder="全部状态" aria-label="字典类型状态筛选" />
          </div>
          {stacked ? (
            <Select className="dictionary-mobile-select" showSearch optionFilterProp="label"
              placeholder="选择字典类型" aria-label="选择字典类型" value={active?.id} onChange={setSelectedId}
              options={visible.map(row => ({ value: row.id, label: `${row.name} · ${row.code}` }))} />
          ) : (
            <>
              <Input prefix={<SearchOutlined />} allowClear value={search} onChange={event => setSearch(event.target.value)}
                placeholder="搜索名称或编码" aria-label="搜索字典类型" />
              <div className="dictionary-types-list">
                {visible.map(row => (
                  <button key={row.id} type="button" className="dictionary-choice" aria-pressed={active.id === row.id}
                    title={`${row.name}（${row.code}）`} onClick={() => setSelectedId(row.id)}>
                    <span className="dictionary-label"><strong className="cell-title">{row.name}</strong><span className="code-text">{row.code}</span></span>
                    {row.status === 'disabled' && <span className="hint-text">停用</span>}
                    <span className="dictionary-count" title={`共 ${row.items.length} 个字典项`}>{row.items.length}</span>
                  </button>
                ))}
                {!visible.length && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={data.length ? '没有匹配的类型' : '暂无字典类型'} />}
              </div>
            </>
          )}
        </section>
        <section className="dictionary-content" aria-label="字典详情与字典项">
          {active ? (
            <>
              <div className="dictionary-content-heading">
                <div className="dictionary-detail">
                  <div className="dictionary-title">
                    <h2>{active.name}</h2>
                    <Status status={active.status} />
                    {active.protected && <span className="dictionary-protected" title="项目资源依赖此类型，无法删除"><LockOutlined /> 内置</span>}
                  </div>
                  <div className="dictionary-meta">
                    <CopyText text={active.code} label="字典编码" />
                    <span>排序 {active.sort}</span>
                    <span>{active.items.length} 个字典项</span>
                  </div>
                </div>
                <div className="dictionary-detail-actions">
                  <Button size="small" icon={<CodeOutlined aria-hidden="true" />} onClick={() => setPreview(true)}>选项接口</Button>
                  <CatalogRowActions item={active} resource="dictionaries" editLabel="编辑类型" hideEmpty
                    can={key => can(key) && !(active.protected && key === 'dictionaries.delete')}
                    edit={item => setEditor({ item })} confirm={confirm} />
                </div>
                {active.description && <p>{active.description}</p>}
              </div>
              <ItemTable key={active.id} dictionary={active} can={can} refresh={refresh} loading={loading}
                edit={item => setEditor({ item, dictionary: active })} confirm={confirm} />
            </>
          ) : (
            <Empty className="empty-page" image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={data.length ? '请调整字典类型筛选条件' : '暂无可查看的字典项'}>
              <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading}>刷新列表</Button>
            </Empty>
          )}
        </section>
      </div>
      {editor && <DictionaryEditor editor={editor} mutate={mutate} close={() => setEditor(null)}
        onSaved={saved => {
          if (!editor.dictionary && !editor.item) {
            setSelectedId(saved.id);
            setSearch('');
            setStatus(undefined);
          }
        }} />}
      {preview && active && <OptionsDialog key={active.id} dictionary={active} close={() => setPreview(false)} />}
    </div>
  );
}
