import { useEffect, useRef } from 'react';
import { CloseOutlined } from '@ant-design/icons';
import { ResourceIcon } from './ui';
import './workspace-tabs.css';

export const workspacePanelId = 'workspace-page';
export const workspaceTabId = key => `workspace-tab-${encodeURIComponent(key)}`;

export function WorkspaceTabs({ tabs, activeKey, select, close }) {
  const buttons = useRef(new Map());
  const activeIndex = tabs.findIndex(tab => tab.key === activeKey);
  const canClose = tabs.length > 1;

  useEffect(() => {
    buttons.current.get(activeKey)?.parentElement.scrollIntoView({ block: 'nearest', inline: 'nearest' });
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
    if (event.key === 'Delete' && canClose) {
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
    <div className="workspace-tabs" role="tablist" aria-label="页面选项卡">
      {tabs.map((tab, index) => {
        const active = tab.key === activeKey;
        return (
          <div className={`workspace-tab ${active ? 'is-active' : ''}`} role="presentation" key={tab.key}>
            <button type="button" className="workspace-tab-select" role="tab" id={workspaceTabId(tab.key)}
              aria-selected={active} aria-controls={active ? workspacePanelId : undefined}
              tabIndex={index === Math.max(0, activeIndex) ? 0 : -1} title={tab.label}
              ref={button => { if (button) buttons.current.set(tab.key, button); else buttons.current.delete(tab.key); }}
              onClick={() => select(tab.path)} onKeyDown={event => onTabKeyDown(event, index)}>
              <span className="workspace-tab-icon" aria-hidden="true"><ResourceIcon icon={tab.icon} path={tab.path} /></span>
              <span className="workspace-tab-label">{tab.label}</span>
            </button>
            {canClose && <button type="button" className="workspace-tab-close" aria-label={`关闭${tab.label}`} onClick={() => remove(index)}>
              <CloseOutlined />
            </button>}
          </div>
        );
      })}
    </div>
  );
}
