import { useEffect, useRef, useState, type ReactNode } from 'react';
import { collectorAPI } from '../../../platform/wails/collector';
import { observeVisibleDocument } from '../../../shared/observe-visible-document';
import { CollectorContext, localCollector } from './collector-context';

export function CollectorProvider(p: {
  account: string;
  doc?: Document;
  technician: boolean;
  settings: boolean;
  onContact: () => void;
  children: ReactNode;
}) {
  const [status, setStatus] = useState(localCollector);
  const interval = p.settings ? 1000 : 5000;
  const { doc, onContact } = p;
  const refreshLost = useRef(() => {});
  useEffect(() => {
    if (!doc) return;
    return observeVisibleDocument(doc, () => {
      let alive = true;
      let pending = false;
      let lost = false;
      const update = async () => {
        if (pending) return;
        pending = true;
        try {
          const latest = await collectorAPI.status();
          if (alive && latest?.code === 'OK') {
            if (lost && latest.selected && latest.connected)
              doc.dispatchEvent(new Event('collector-recovered'));
            lost = latest.selected && !latest.connected;
            setStatus(latest);
          }
        } catch {
          // The next poll refreshes the collector state.
        } finally {
          pending = false;
        }
      };
      void update();
      const timer = setInterval(() => void update(), interval);
      // An answer clears the lost notice now, not on the next poll.
      refreshLost.current = () => {
        if (lost) void update();
      };
      return () => {
        alive = false;
        refreshLost.current = () => {};
        clearInterval(timer);
      };
    });
  }, [doc, interval]);
  useEffect(() => {
    if (!doc) return;
    return observeVisibleDocument(doc, () => {
      let active = true;
      let timer: ReturnType<typeof setTimeout>;
      const poll = async () => {
        try {
          const responding = await collectorAPI.contact();
          if (active && responding) {
            onContact();
            refreshLost.current();
          }
        } catch {
          // The connection deadline covers an unanswered probe.
        } finally {
          if (active) timer = setTimeout(() => void poll(), 2000);
        }
      };
      void poll();
      return () => {
        active = false;
        clearTimeout(timer);
      };
    });
  }, [doc, onContact]);
  return (
    <CollectorContext.Provider
      value={{
        status,
        update: setStatus,
        account: p.account,
        technician: p.technician,
      }}
    >
      {p.children}
    </CollectorContext.Provider>
  );
}
