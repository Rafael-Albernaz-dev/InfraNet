import { useEffect, useState } from 'react';
import { useScreenActive } from '../../shared/screen-visibility';

export function useOpeningRow(shown = true) {
  const active = useScreenActive() && shown;
  const [id, setId] = useState('');
  if (!active && id) setId('');
  useEffect(() => {
    if (!id) return;
    const timer = setTimeout(() => setId(''), 10_000);
    return () => clearTimeout(timer);
  }, [id]);
  return [id, setId] as const;
}
