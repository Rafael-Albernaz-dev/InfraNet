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
  retain,
  render,
}: {
  current?: string;
  preloadKeys?: string[];
  limit: number;
  retain?: (key: string) => boolean;
  render: (key: string, active: boolean) => ReactNode;
}) {
  const [keys, setKeys] = useState(current ? [current] : []);
  const kept = retain ? keys.filter(retain) : keys;
  const pending = (preloadKeys || []).filter((key) => !kept.includes(key));
  if (pending.length > 0) {
    setKeys([...kept, ...pending]);
  } else if (current && !kept.includes(current)) {
    setKeys([...kept, current].slice(-limit));
  } else if (kept.length !== keys.length) {
    setKeys(kept);
  }
  return (
    <>
      {keys.map((key) => (
        <RetainedPanel
          key={key}
          visible={key === current}
          preload={Boolean(preloadKeys?.includes(key))}
        >
          {key === current || preloadKeys?.includes(key)
            ? render(key, key === current)
            : null}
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
  const displayed = visible || preload ? children : snapshot;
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
                  {displayed}
                </DetailTitle.Provider>
              </NavigationGuard.Provider>
            </ScreenVisibility.Provider>
          </ScreenPreload.Provider>,
          content,
        )}
    </>
  );
}
