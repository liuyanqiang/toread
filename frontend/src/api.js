export const demoPassword = 'Demo1234!';

export const demoAccounts = [
  { username: 'admin', label: '超级管理员', description: '管理全部模块和权限', color: '#197e65' },
  { username: 'ops', label: '运营管理员', description: '查看并按授权管理账号', color: '#426fbd' },
  { username: 'auditor', label: '审计员', description: '查看概览和操作日志', color: '#9361b2' },
];

export async function request(path, method = 'GET', body) {
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (response.status === 204) return null;

  const result = await response.json().catch(() => null);
  if (!response.ok) throw new Error(result?.message || `请求失败（${response.status}）`);
  if (result === null) throw new Error('接口响应无效，请确认本地 API 正在运行');
  return result;
}
