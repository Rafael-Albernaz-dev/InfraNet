import { useEffect, useState } from 'react';
import type { EventSeverity } from '../../platform/wails/events';
import { useScreenActive } from '../../shared/screen-visibility';

export function useEventPriority() {
  const [levels, setLevels] = useState<EventSeverity[]>(['critical', 'medium']);
  const [openOnly, setOpenOnly] = useState(false);
  return {
    levels,
    openOnly,
    setOpenOnly,
    onlyHigh: !levels.includes('low'),
    toggle: (value: EventSeverity) =>
      setLevels((prev) => {
        if (!prev.includes(value)) return [...prev, value];
        return prev.length > 1 ? prev.filter((level) => level !== value) : prev;
      }),
  };
}

export function useEventsClock(running: boolean) {
  const active = useScreenActive();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!active || !running) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [active, running]);
  return now;
}
