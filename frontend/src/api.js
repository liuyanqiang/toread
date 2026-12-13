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
