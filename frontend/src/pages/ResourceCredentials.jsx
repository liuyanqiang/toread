import { useCallback, useEffect, useState } from 'react';
import { Alert, App, Button, Form, Input, Modal, Tooltip } from 'antd';
import { CopyOutlined, EyeInvisibleOutlined, EyeOutlined, LockOutlined, UnlockOutlined } from '@ant-design/icons';
import { request } from '../api';
import { EnvironmentTag } from '../ui';

const local = ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname);
const revealSeconds = 30;

export function credentialLabels(kind) {
  switch (kind) {
    case 'database':
      return { label: '账号密码', account: '数据库账号', secret: '数据库密码', view: '查看账号密码' };
    case 'ai_application':
      return { label: 'API Key', account: '应用账号', secret: 'API Key', view: '查看 API Key' };
    case 'security_audit':
      return { label: '审核密钥', account: 'AK', secret: 'SK 或单个 AK', view: '查看密钥' };
    default:
      return null;
  }
}

export function credentialStatus(item) {
  const labels = credentialLabels(item.kind);
  if (!labels) return '';
  const gap = item.kind === 'ai_application' ? ' ' : '';
  return item.hasCredentials ? `${labels.label}${gap}已加密保存` : `未保存${gap}${labels.label}`;
}

function SecretValue({ label, value }) {
  const { message } = App.useApp();
  const [visible, setVisible] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      message.success(`${label}已复制`);
    } catch {
      message.error('无法访问剪贴板，请显示后手动复制');
    }
  }

  return (
    <div className="credential-value">
      <span>{label}</span>
      <code>{visible ? value : '••••••••'}</code>
      <Tooltip title={visible ? '隐藏' : '显示'}>
        <Button type="text" size="small" aria-label={`${visible ? '隐藏' : '显示'}${label}`}
          icon={visible ? <EyeInvisibleOutlined /> : <EyeOutlined />} onClick={() => setVisible(!visible)} />
      </Tooltip>
      <Tooltip title="复制">
        <Button type="text" size="small" aria-label={`复制${label}`} icon={<CopyOutlined />} onClick={copy} />
      </Tooltip>
    </div>
  );
}

function CredentialDialog({ item, environments, operation, close, refresh }) {
  const { message } = App.useApp();
  const [form] = Form.useForm();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [revealed, setRevealed] = useState(null);
  const saving = operation === 'save';
  const clearing = operation === 'clear';
  const labels = credentialLabels(item.kind);
  const audit = item.kind === 'security_audit';
  const elastic = item.kind === 'database' && item.engine === 'elasticsearch';
  const accountRequired = item.kind === 'database' && !elastic && item.engine !== 'redis';
  const secretLabel = elastic ? '数据库密码或 API Key' : labels.secret;
  const title = clearing ? '清除凭据' : saving ? (item.hasCredentials ? '更新凭据' : '设置凭据') : labels.view;
  const confirmText = clearing ? '确认清除' : saving ? '加密保存' : '验证并查看';

  useEffect(() => {
    function hide() {
      if (document.hidden) close();
    }
    document.addEventListener('visibilitychange', hide);
    window.addEventListener('pagehide', close);
    const timer = revealed && window.setTimeout(close, revealSeconds * 1000);
    return () => {
      document.removeEventListener('visibilitychange', hide);
      window.removeEventListener('pagehide', close);
      window.clearTimeout(timer);
    };
  }, [close, revealed]);

  async function submit({ currentPassword, account = '', password }) {
    if (busy) return;
    setError('');
    setBusy(true);
    try {
      const result = await request(`/api/entries/${encodeURIComponent(item.id)}/credentials`, 'POST',
        saving ? { operation, currentPassword, account, password } : { operation, currentPassword });
      form.resetFields();
      if (operation === 'reveal') {
        setRevealed(result);
      } else {
        message.success(clearing ? '已清除保存的凭据' : '凭据已加密保存');
        close();
        refresh();
      }
    } catch (err) {
      form.resetFields();
      setError(err.message || '操作失败，请重新输入');
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open title={title} width={460} onCancel={close} maskClosable={false}
      closable={!busy} keyboard={!busy} cancelButtonProps={{ disabled: busy }}
      confirmLoading={busy} onOk={() => form.submit()} okButtonProps={{ danger: clearing, 'aria-label': confirmText }}
      okText={confirmText}
      footer={revealed ? <Button type="primary" onClick={close}>立即关闭</Button> : undefined}>
      <p className="entry-state"><EnvironmentTag value={item.environment} options={environments} />
        {[item.project, item.service || '项目共用'].filter(Boolean).join(' / ')}</p>
      <p className="credential-target">{[item.name, item.applicationId, item.host, item.databaseNames].filter(Boolean).join(' · ')}</p>
      {revealed ? (
        <>
          {revealed.account && <SecretValue label={labels.account} value={revealed.account} />}
          <SecretValue label={audit ? (revealed.account ? 'SK' : 'AK') : secretLabel} value={revealed.password} />
          <p className="hint-text">{revealSeconds} 秒后或切换标签页时自动关闭。复制的内容会保留在剪贴板中。</p>
        </>
      ) : (
        <Form form={form} disabled={busy} layout="vertical" requiredMark={false} autoComplete="off"
          onFinish={submit} onValuesChange={() => setError('')} clearOnDestroy>
          {clearing && <Alert type="warning" className="page-alert" showIcon
            message="确认清除探路保存的凭据？此操作无法撤销，原平台的账号和密钥不受影响。" />}
          {saving && (
            <>
              {item.hasCredentials && <Alert className="page-alert" type="warning" showIcon
                message="保存后将覆盖原凭据，仅更新探路后台记录。" />}
              {audit && <p>使用密钥对时请分别填写 AK 和 SK。只有一个 AK 时，上栏留空，将 AK 填入下栏。</p>}
              {elastic && <p>使用 API Key 时请将账号留空。</p>}
              <Form.Item name="account" label={labels.account}
                rules={[{ required: accountRequired, whitespace: true, message: `请输入${labels.account}` }]}>
                {audit
                  ? <Input.Password autoComplete="new-password" maxLength={128} placeholder="密钥对中的 AK（选填）" />
                  : <Input autoFocus={accountRequired} autoComplete="off" spellCheck={false} maxLength={128}
                      placeholder={`${labels.account}${accountRequired ? '' : '（选填）'}`} />}
              </Form.Item>
              <Form.Item name="password" label={secretLabel} rules={[{ required: true, message: `请输入${secretLabel}` }]}>
                <Input.Password autoFocus={!accountRequired} autoComplete="new-password" maxLength={512} placeholder={`请输入${secretLabel}`} />
              </Form.Item>
            </>
          )}
          <Form.Item name="currentPassword" label="当前后台登录密码" rules={[{ required: true, message: '请输入当前后台登录密码' }]}>
            <Input.Password autoFocus={!saving} prefix={<LockOutlined />} autoComplete="current-password" maxLength={128}
              placeholder="输入探路后台登录密码，验证本人身份" />
          </Form.Item>
          {error && <Alert type="error" showIcon message={error} />}
        </Form>
      )}
    </Modal>
  );
}

export function ResourceCredentials({ item, environments, can, disabled, refresh, setup = false }) {
  const [operation, setOperation] = useState(setup ? 'save' : null);
  const close = useCallback(() => setOperation(null), []);
  const labels = credentialLabels(item.kind);
  if (!labels) return null;
  const view = can('entries.read') && can('entries.credential_view') && item.hasCredentials;
  const edit = can('entries.read') && can('entries.credential_edit');
  const available = local && !disabled;
  const allowed = operation === 'reveal' ? view : edit;
  return (
    <div className="resource-credentials">
      <div className="credential-status">
        {item.hasCredentials ? <LockOutlined /> : <UnlockOutlined />}
        <span>{credentialStatus(item)}</span>
      </div>
      {(view || edit) && (available ? (
        <div className="credential-actions">
          {view && <Button size="small" onClick={() => setOperation('reveal')}>{labels.view}</Button>}
          {edit && <Button size="small" type={view ? 'text' : 'default'} onClick={() => setOperation('save')}>{item.hasCredentials ? '更新凭据' : '设置凭据'}</Button>}
          {edit && item.hasCredentials && <Button size="small" type="text" danger onClick={() => setOperation('clear')}>清除凭据</Button>}
        </div>
      ) : (
        <span className="hint-text">{disabled ? '启用后可管理凭据。' : '请在后台所在电脑上通过 localhost 或 127.0.0.1 管理凭据。'}</span>
      ))}
      {!view && !edit && <span className="hint-text">仅超级管理员可在本机管理凭据。</span>}
      {operation && available && allowed && <CredentialDialog item={item} environments={environments} operation={operation} close={close} refresh={refresh} />}
    </div>
  );
}
