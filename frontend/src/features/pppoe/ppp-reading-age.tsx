import { useEffect, useState } from 'react';
import { readingAge } from '../equipment/equipment-reading-format';

export function PPPReadingAge({
  at,
  lastClock,
}: {
  at?: string;
  lastClock?: string;
}) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!at || lastClock) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [at, lastClock]);
  const age = lastClock ? `última leitura ${lastClock}` : readingAge(at, now);
  return age ? ` · ${age}` : null;
}
