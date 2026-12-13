import { useState } from 'react';
import { Alert, Form, Input, Modal } from 'antd';
import { request } from './api';

export function PasswordDialog({ onClose, onChanged }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function submit({ currentPassword, newPassword }) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await request('/api/account/password', 'POST', { currentPassword, newPassword });
    } catch (err) {
      setError(err.message || '修改密码失败，请稍后重试');
      setBusy(false);
      return;
    }
    onChanged();
  }

  return (
    <Modal open title="修改密码" width={430} onCancel={busy ? undefined : onClose}
      closable={!busy} maskClosable={!busy} keyboard={!busy} confirmLoading={busy}
      cancelButtonProps={{ disabled: busy }} okText="确认修改"
      okButtonProps={{ form: 'changePassword', htmlType: 'submit' }}>
      <p>修改后，所有设备都需要使用新密码重新登录。</p>
      <Form name="changePassword" layout="vertical" requiredMark={false} disabled={busy}
        onFinish={submit} onValuesChange={() => setError('')} scrollToFirstError={{ focus: true }}>
        <Form.Item name="currentPassword" label="当前密码" rules={[
          { required: true, message: '请输入当前密码' },
          { max: 128, message: '当前密码最多 128 个字符' },
        ]}>
          <Input.Password autoFocus autoComplete="current-password" placeholder="请输入当前密码" />
        </Form.Item>
        <Form.Item name="newPassword" label="新密码" dependencies={['currentPassword']} rules={[
          { required: true, message: '请输入新密码' },
          ({ getFieldValue }) => ({
            async validator(_, value) {
              if (!value) return;
              if (value.length < 8 || value.length > 128) throw new Error('新密码需为 8 至 128 个字符');
              if (value === getFieldValue('currentPassword')) throw new Error('新密码不能与当前密码相同');
            },
          }),
        ]}>
          <Input.Password autoComplete="new-password" placeholder="8 至 128 个字符" />
        </Form.Item>
        <Form.Item name="confirmPassword" label="确认新密码" dependencies={['newPassword']} rules={[
          { required: true, message: '请再次输入新密码' },
          ({ getFieldValue }) => ({
            async validator(_, value) {
              if (value && value !== getFieldValue('newPassword')) throw new Error('两次输入的新密码不一致');
            },
          }),
        ]}>
          <Input.Password autoComplete="new-password" placeholder="请再次输入新密码" />
        </Form.Item>
        {error && <Alert type="error" showIcon message={error} />}
      </Form>
    </Modal>
  );
}
