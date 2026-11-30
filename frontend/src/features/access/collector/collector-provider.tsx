import { useEffect, useState, type ReactNode } from 'react';
import { collectorAPI } from '../../../platform/wails/collector';
import { CollectorContext, localCollector } from './collector-context';

export function CollectorProvider(p: {
  account: string;
  technician: boolean;
  settings: boolean;
  children: ReactNode;
}) {
  const [status, setStatus] = useState(localCollector);
  const interval = p.settings ? 1000 : 5000;
  useEffect(() => {
    let alive = true;
    let pending = false;
    const update = async () => {
      if (pending) return;
      pending = true;
      try {
        const latest = await collectorAPI.status();
        if (alive && latest?.code === 'OK') setStatus(latest);
      } catch {
        // The next poll refreshes the collector state.
      } finally {
        pending = false;
      }
    };
    void update();
    const timer = setInterval(() => void update(), interval);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [interval]);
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
