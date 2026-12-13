import { createContext, useContext, useLayoutEffect, useState } from 'react';

const PageContext = createContext(null);

// A deep link opens a drawer over the same list. Closing it restores that list.
export function viewKey(location) {
  const [path, search] = location.split('?');
  const params = new URLSearchParams(search);
  params.delete('entryId');
  params.sort();
  return params.size ? path + '?' + params : path;
}

// Keep only explicitly selected UI state in memory. Never cache records, forms or credentials.
export function PageMemory({ views, location, children }) {
  const key = viewKey(location);
  const [view] = useState(() => views.get(key) || {});
  useLayoutEffect(() => {
    views.set(key, view);
    const top = view.scrollTop || 0;
    window.scrollTo(0, top);
    // Responsive tables finish measuring after the initial render.
    const frame = requestAnimationFrame(() => {
      if (window.scrollY !== top) window.scrollTo(0, top);
    });
    const remember = () => { view.scrollTop = window.scrollY; };
    window.addEventListener('scroll', remember, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('scroll', remember);
    };
  }, [views, key, view]);
  return <PageContext.Provider value={view}>{children}</PageContext.Provider>;
}

export function usePageState(name, initial) {
  const view = useContext(PageContext);
  const [value, setValue] = useState(() => {
    if (view && Object.hasOwn(view, name)) return view[name];
    return typeof initial === 'function' ? initial() : initial;
  });
  useLayoutEffect(() => {
    if (view) view[name] = value;
  }, [view, name, value]);
  return [value, setValue];
}
