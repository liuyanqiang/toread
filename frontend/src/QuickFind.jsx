import { useEffect, useId, useRef, useState } from 'react';
import { Input, Modal, Spin } from 'antd';
import { ArrowRightOutlined, SearchOutlined } from '@ant-design/icons';
import { request } from './api';
import { ResourceIcon, isLoginLogPlan } from './ui';

export const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';

function destinations(data, can) {
  if (!data) return [];
  const projectFor = new Map(data.projects.map(p => [p.id, p.name]));
  const env = new Map(data.options.environment?.map(o => [o.value, o.label]));
  const kinds = new Map(data.options.resource_type?.map(o => [o.value, o.label]));
  return [
    ...(can('projects.read') && (can('services.read') || can('entries.read')) ? data.projects.map(p => ({
      title: p.name, type: '项目', detail: p.code, icon: 'project',
      path: (can('services.read') ? '/services' : '/entries') + '?projectId=' + encodeURIComponent(p.id),
    })) : []),
    ...(can('services.read') ? data.services.map(s => ({
      title: s.name, type: '服务', detail: [projectFor.get(s.projectId), s.code].filter(Boolean).join(' / '),
      icon: 'service', path: '/services?serviceId=' + encodeURIComponent(s.id),
    })) : []),
    ...(can('entries.read') ? data.entries.map(e => ({
      title: e.name, type: '资源', detail: [kinds.get(e.kind), e.service, e.project].filter(Boolean).join(' / '),
      environment: e.environment, environmentName: env.get(e.environment) || e.environment,
      match: [e.applicationId, e.databaseNames, e.modelNames, e.engine, e.host].join(' '),
      icon: 'folder', path: '/entries?entryId=' + encodeURIComponent(e.id),
    })) : []),
  ];
}

function highlight(value, pattern) {
  if (!value || !pattern) return value;
  return value.split(pattern).map((part, i) => i % 2 ? <mark key={i}>{part}</mark> : part);
}

export default function QuickFind({ menus, can, navigate, close }) {
  const [text, setText] = useState('');
  const [index, setIndex] = useState(0);
  const [data, setData] = useState(null);
  const [failed, setFailed] = useState(false);
  const list = useId();
  const input = useRef(null);
  const api = ['projects', 'services', 'entries'].find(key => can(key + '.read') && menus.has('/' + key));
  useEffect(() => {
    let live = true;
    if (api) request('/api/' + api).then(d => { if (live) setData(d); }).catch(() => { if (live) setFailed(true); });
    return () => { live = false; };
  }, [api]);

  const pages = [...menus.values()].filter(item => item.path !== '/modules' || !menus.has('/menus')).map(item => ({
    title: ['/modules', '/menus'].includes(item.path) ? '菜单与模块' : item.name,
    type: isLoginLogPlan(item) ? '页面 · 待上线' : '页面',
    path: item.path, icon: item.icon, match: item.path,
  }));
  const words = text.trim().toLowerCase().split(/\s+/);
  const escaped = words.map(word => word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const pattern = words[0] ? new RegExp('(' + escaped.join('|') + ')', 'gi') : null;
  const results = !words[0] ? pages : [...pages, ...destinations(data, can)]
    .filter(item => {
      const haystack = [item.title, item.type, item.detail, item.environmentName, item.match].join(' ').toLowerCase();
      return words.every(word => haystack.includes(word));
    }).sort((a, b) => Number(b.title.toLowerCase().startsWith(words[0])) - Number(a.title.toLowerCase().startsWith(words[0])));
  const active = Math.min(index, results.length - 1);
  const waiting = api && !data && !failed;
  function go(item) {
    if (!item) return;
    close();
    navigate(item.path, false, item.type === '项目' || item.type === '服务' ? {} : undefined);
  }
  function keyDown(event) {
    if (event.nativeEvent.isComposing) return;
    if (event.key === 'Enter') go(results[active]);
    if (results.length && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
      event.preventDefault();
      const next = (active + (event.key === 'ArrowUp' ? -1 : 1) + results.length) % results.length;
      setIndex(next);
      document.getElementById(list + next)?.scrollIntoView({ block: 'nearest' });
    }
  }
  return (
    <Modal className="quick-find" open footer={null} closable={false} width={580} onCancel={close}
      afterOpenChange={open => { if (open) input.current?.focus(); }} aria-label="快速查找">
      <Input autoFocus allowClear ref={input} value={text} onKeyDown={keyDown} variant="borderless"
        onChange={event => { setText(event.target.value); setIndex(0); document.getElementById(list)?.scrollTo(0, 0); }}
        role="combobox" aria-label="快速查找" aria-controls={list} aria-expanded aria-activedescendant={active >= 0 ? list + active : undefined}
        prefix={<SearchOutlined />} suffix={<>
          {waiting && <Spin size="small" />}
          <button type="button" className="quick-dismiss" aria-label="关闭快速查找" onClick={close}>
            <kbd>Esc</kbd><span>取消</span>
          </button>
        </>}
        placeholder={api ? '搜索页面、项目、服务或资源' : '搜索页面'} />
      <div className="quick-matches" role="listbox" id={list} aria-label="搜索结果">
        {results.map((item, i) => (
          <div role="option" id={list + i} aria-selected={i === active} key={item.path}
            onMouseMove={() => setIndex(i)} onClick={() => go(item)}>
            <ResourceIcon path={item.path} icon={item.icon} />
            <div className="quick-description hint-text">
              <strong className="cell-title" title={item.title}>{highlight(item.title, pattern)}</strong>
              {item.detail && <span title={item.detail}>{highlight(item.detail, pattern)}</span>}
            </div>
            {item.environmentName && <span className="service-env" data-env={item.environment}>
              {highlight(item.environmentName, pattern)}
            </span>}
            <small>{highlight(item.type, pattern)}</small>
            <ArrowRightOutlined />
          </div>
        ))}
        {!results.length && !waiting && <p>没有匹配的结果</p>}
      </div>
      <div className="quick-footer" role={failed ? 'status' : undefined}>{failed ? '暂时无法加载项目数据，可继续搜索页面。' :
        <><kbd>↑</kbd><kbd>↓</kbd> 选择 <kbd>Enter</kbd> 打开</>}</div>
    </Modal>
  );
}
