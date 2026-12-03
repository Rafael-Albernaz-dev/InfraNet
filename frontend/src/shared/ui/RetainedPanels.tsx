import {
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { NavigationGuard } from '../navigation-guard';
import {
  ScreenPreload,
  ScreenVisibility,
  useScreenActive,
  useScreenPreload,
} from '../screen-visibility';
import { DetailTitle } from './DetailTitle';

const ignoreTitle = () => {};

export function RetainedPanels({
  current,
  preloadKeys,
  limit,
  render,
}: {
  current?: string;
  preloadKeys?: string[];
  limit: number;
  render: (key: string, active: boolean) => ReactNode;
}) {
  const [keys, setKeys] = useState(current ? [current] : []);
  const pending = (preloadKeys || []).filter((k) => !keys.includes(k));
  if (pending.length > 0) {
    const merged = [...keys, ...pending];
    setKeys(merged.slice(-Math.max(limit, merged.length)));
  } else if (current && !keys.includes(current)) {
    setKeys([...keys, current].slice(-limit));
  }
  return (
    <>
      {keys.map((key) => (
        <RetainedPanel
          key={key}
          visible={key === current}
          preload={Boolean(preloadKeys?.includes(key))}
        >
          {render(key, key === current)}
        </RetainedPanel>
      ))}
    </>
  );
}

function RetainedPanel({
  visible,
  preload,
  children,
}: {
  visible: boolean;
  preload: boolean;
  children: ReactNode;
}) {
  const active = useScreenActive() && visible;
  const parentPreload = useScreenPreload();
  const guard = useContext(NavigationGuard);
  const title = useContext(DetailTitle);
  const [snapshot, setSnapshot] = useState(children);
  if ((visible || preload) && snapshot !== children) setSnapshot(children);
  const [content, setContent] = useState<HTMLDivElement | null>(null);
  const host = useRef<HTMLDivElement>(null);
  const attach = useCallback((node: HTMLDivElement | null) => {
    host.current = node;
    if (node)
      setContent((old) => old ?? node.ownerDocument.createElement('div'));
  }, []);
  useLayoutEffect(() => {
    if (!visible || !host.current || !content) return;
    host.current.append(content);
    return () => content.remove();
  }, [content, visible]);
  return (
    <>
      <div ref={attach} hidden={!visible} />
      {content &&
        createPortal(
          <ScreenPreload.Provider
            value={(preload && !visible) || (visible && parentPreload)}
          >
            <ScreenVisibility.Provider value={active}>
              <NavigationGuard.Provider value={active ? guard : null}>
                <DetailTitle.Provider value={active ? title : ignoreTitle}>
                  {visible || preload ? children : snapshot}
                </DetailTitle.Provider>
              </NavigationGuard.Provider>
            </ScreenVisibility.Provider>
          </ScreenPreload.Provider>,
          content,
        )}
    </>
  );
}
