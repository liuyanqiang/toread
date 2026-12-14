import { createHash } from 'node:crypto';
import { createServer } from 'node:net';
import concurrently from 'concurrently';

const host = '127.0.0.1';

function port(name, fallback) {
  const value = process.env[name] || String(fallback);
  if (!/^[1-9]\d*$/.test(value) || Number(value) > 65535) {
    throw new Error(`${name} 必须是 1 到 65535 之间的整数`);
  }
  return Number(value);
}

function inUse(port) {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once('error', err => err.code === 'EADDRINUSE' ? resolve(true) : reject(err));
    server.listen(port, host, () => server.close(() => resolve(false)));
  });
}

async function alreadyRunning(url, id) {
  // Only reuse this checkout's Vite server and a functioning proxied API.
  const options = { redirect: 'error', signal: AbortSignal.timeout(2000) };
  try {
    const web = await fetch(url, { ...options, method: 'HEAD' });
    if (!web.ok || web.headers.get('x-toread-dev') !== id) return false;
    const api = await fetch(new URL('/api/session', url), options);
    return api.ok && (await api.json()).user === null;
  } catch {
    return false;
  }
}

async function main() {
  const api = port('PORT', 4010);
  const web = port('WEB_PORT', 5173);
  if (api === web) throw new Error('PORT 和 WEB_PORT 需要使用不同端口');

  const url = `http://${host}:${web}/`;
  const id = createHash('sha256').update(`${process.cwd()}:${api}:${web}`).digest('hex');
  const [apiBusy, webBusy] = await Promise.all([inUse(api), inUse(web)]);
  if (apiBusy && webBusy && await alreadyRunning(url, id)) {
    console.log(`探路后台已在运行，打开 ${url}`);
    return;
  }
  if (apiBusy || webBusy) {
    const busy = [apiBusy && `API ${api}`, webBusy && `前端 ${web}`].filter(Boolean).join('、');
    throw new Error(`${busy} 端口已占用。请检查已有进程，或用 PORT 和 WEB_PORT 指定空闲端口。`);
  }

  const { result } = concurrently([
    { command: 'npm run api', name: 'API', env: { ENV: 'test' } },
    { command: 'vite', name: 'WEB', env: { TOREAD_DEV_ID: id } },
  ], { killOthersOn: ['failure', 'success'] });
  await result.catch(() => { process.exitCode = 1; });
}

main().catch(err => {
  console.error(err.message);
  process.exitCode = 1;
});
