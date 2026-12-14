import { useEffect, useState } from 'react';
import { useScreenActive } from '../../shared/screen-visibility';
import { readingAge } from '../equipment/equipment-reading-format';

export function PPPReadingAge({
  at,
  lastClock,
}: {
  at?: string;
  lastClock?: string;
}) {
  const [now, setNow] = useState(Date.now);
  const active = useScreenActive();
  useEffect(() => {
    if (!active || !at || lastClock) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [active, at, lastClock]);
  const age = lastClock ? `última leitura ${lastClock}` : readingAge(at, now);
  return age ? ` · ${age}` : null;
}
