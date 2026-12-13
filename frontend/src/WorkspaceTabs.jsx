import { useLayoutEffect, useRef, useState } from 'react';
import { Button, Dropdown } from 'antd';
import { CloseOutlined, DownOutlined } from '@ant-design/icons';
import { ResourceIcon } from './ui';
import './workspace-tabs.css';

export const workspacePanelId = 'workspace-page';
export const workspaceTabId = key => `workspace-tab-${encodeURIComponent(key)}`;

export function WorkspaceTabs({ tabs, activeKey, select, close }) {
  const buttons = useRef(new Map());
  const strip = useRef(null);
  const [overflow, setOverflow] = useState(false);
  const activeIndex = tabs.findIndex(tab => tab.key === activeKey);
  const canClose = tabs.length > 1;

  useLayoutEffect(() => {
    const list = strip.current;
    if (!list) return;
    function sync() {
      const active = buttons.current.get(activeKey)?.parentElement;
      if (active) {
        const start = active.offsetLeft;
        const end = start + active.offsetWidth;
        if (start < list.scrollLeft) list.scrollLeft = start;
        else if (end > list.scrollLeft + list.clientWidth) list.scrollLeft = end - list.clientWidth;
      }
      const last = list.lastElementChild;
      const available = list.clientWidth + (list.nextElementSibling ? list.nextElementSibling.offsetWidth : 0);
      setOverflow(Boolean(last && last.offsetLeft + last.offsetWidth > available + 1));
    }
    sync();
    const observer = new ResizeObserver(sync);
    // A clipped tab can otherwise leave a close button visible without its label.
    const visibility = new IntersectionObserver(entries => {
      for (const entry of entries) entry.target.toggleAttribute('data-clipped', entry.intersectionRatio < 0.98);
    }, { root: list, threshold: 0.98 });
    observer.observe(list);
    for (const item of list.children) {
      observer.observe(item);
      visibility.observe(item);
    }
    return () => {
      observer.disconnect();
      visibility.disconnect();
    };
  }, [activeKey, tabs.length]);

  function remove(index) {
    const key = tabs[index].key;
    const neighbour = tabs[index + 1] || tabs[index - 1];
    const nextFocus = key === activeKey ? neighbour?.key : activeKey || neighbour?.key;
    close(key);
    requestAnimationFrame(() => buttons.current.get(nextFocus)?.focus());
  }

  function onTabKeyDown(event, index) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    if (canClose && (event.key === 'Delete' || event.key === 'Backspace')) {
      event.preventDefault();
      remove(index);
      return;
    }
    const positions = {
      ArrowLeft: (index + tabs.length - 1) % tabs.length,
      ArrowRight: (index + 1) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    };
    const tab = tabs[positions[event.key]];
    if (!tab) return;
    event.preventDefault();
    select(tab.path);
    buttons.current.get(tab.key)?.focus();
  }

  if (!tabs.length) return null;
  return (
    <div className="tab-strip">
      <div className="workspace-tabs" role="tablist" aria-label="页面选项卡" ref={strip}>
        {tabs.map((tab, index) => {
          const active = tab.key === activeKey;
          return (
            <div className={`workspace-tab ${active ? 'is-active' : ''}`} role="presentation" key={tab.key}>
              <button type="button" className="workspace-tab-select" role="tab" id={workspaceTabId(tab.key)}
                aria-selected={active} aria-controls={active ? workspacePanelId : undefined}
                aria-keyshortcuts={canClose ? 'Delete Backspace' : undefined}
                tabIndex={index === Math.max(0, activeIndex) ? 0 : -1} title={tab.label}
                ref={button => { if (button) buttons.current.set(tab.key, button); else buttons.current.delete(tab.key); }}
                onClick={() => select(tab.path)} onKeyDown={event => onTabKeyDown(event, index)}>
                <span className="workspace-tab-icon" aria-hidden="true"><ResourceIcon icon={tab.icon} path={tab.path} /></span>
                <span className="workspace-tab-label">{tab.label}</span>
              </button>
              {canClose && <button type="button" className="workspace-tab-close" tabIndex={-1}
                title={`关闭${tab.label}（Delete）`} aria-label={`关闭${tab.label}`} onClick={() => remove(index)}>
                <CloseOutlined />
              </button>}
            </div>
          );
        })}
      </div>
      {overflow && (
        <Dropdown trigger={['click']} placement="bottomRight" autoFocus menu={{
          selectedKeys: [activeKey], onClick: ({ key }) => select(tabs.find(tab => tab.key === key).path),
          items: tabs.map(tab => ({ key: tab.key, label: tab.label, icon: <ResourceIcon path={tab.path} icon={tab.icon} /> })),
        }}>
          <Button type="text" size="small" aria-label="已打开的页面" icon={<DownOutlined />} />
        </Dropdown>
      )}
    </div>
  );
}
