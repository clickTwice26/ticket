'use client';

import { useCallback, useEffect, useRef, useState } from 'react';

// Loads data with load(); reload() fetches it again after a change.
// Stale responses from earlier calls or after unmount are ignored.
export function useLoad(load) {
  const [data, setData] = useState(null);
  const [error, setError] = useState(null);
  const seq = useRef(0);
  const reload = useCallback(() => {
    const id = ++seq.current;
    load()
      .then((d) => {
        if (seq.current !== id) return;
        setData(d);
        setError(null);
      })
      .catch((err) => {
        if (seq.current !== id) return;
        setError(err.message);
      });
  }, [load]);
  useEffect(() => {
    reload();
    return () => {
      seq.current += 1;
    };
  }, [reload]);
  return { data, error, reload };
}
