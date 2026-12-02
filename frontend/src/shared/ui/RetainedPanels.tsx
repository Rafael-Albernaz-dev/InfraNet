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
import { ScreenVisibility, useScreenActive } from '../screen-visibility';
import { DetailTitle } from './DetailTitle';

const ignoreTitle = () => {};

export function RetainedPanels({
  current,
  limit,
  render,
}: {
  current?: string;
  limit: number;
  render: (key: string, active: boolean) => ReactNode;
}) {
  const [keys, setKeys] = useState(current ? [current] : []);
  if (current && !keys.includes(current))
    setKeys([...keys, current].slice(-limit));
  return (
    <>
      {keys.map((key) => (
        <RetainedPanel key={key} visible={key === current}>
          {render(key, key === current)}
        </RetainedPanel>
      ))}
    </>
  );
}

function RetainedPanel({
  visible,
  children,
}: {
  visible: boolean;
  children: ReactNode;
}) {
  const active = useScreenActive() && visible;
  const guard = useContext(NavigationGuard);
  const title = useContext(DetailTitle);
  const [snapshot, setSnapshot] = useState(children);
  if (visible && snapshot !== children) setSnapshot(children);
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
          <ScreenVisibility.Provider value={active}>
            <NavigationGuard.Provider value={active ? guard : null}>
              <DetailTitle.Provider value={active ? title : ignoreTitle}>
                {visible ? children : snapshot}
              </DetailTitle.Provider>
            </NavigationGuard.Provider>
          </ScreenVisibility.Provider>,
          content,
        )}
    </>
  );
}
