import { useEffect, useState } from 'react';

import { CLOCK_TICK_MS } from '../config';

/**
 * Returns the current epoch time, refreshed every `intervalMs`. Keep the hook in
 * a small leaf component so ticking only re-renders that label.
 */
export function useNow(intervalMs: number = CLOCK_TICK_MS): number {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), intervalMs);
    return () => clearInterval(id);
  }, [intervalMs]);

  return now;
}
