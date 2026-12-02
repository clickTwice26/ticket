'use client';

import CssBaseline from '@mui/material/CssBaseline';
import { ThemeProvider } from '@mui/material/styles';
import { AppRouterCacheProvider } from '@mui/material-nextjs/v16-appRouter';
import { useSyncExternalStore } from 'react';
import { DEFAULT_THEME, THEMES } from '../theme/theme';

// The colour theme choice lives in localStorage, read as an external store so
// the static HTML renders the default and a saved choice applies on hydration.
const KEY = 'kachim.theme';
const listeners = new Set();
let memory = DEFAULT_THEME; // used when storage is blocked (private mode)

function read() {
  try {
    const name = window.localStorage.getItem(KEY);
    return name && Object.hasOwn(THEMES, name) ? name : DEFAULT_THEME;
  } catch {
    return memory;
  }
}

function setName(name) {
  memory = name;
  try {
    window.localStorage.setItem(KEY, name);
  } catch {
    // Blocked: the choice lasts until the page is reloaded.
  }
  listeners.forEach((l) => l());
}

function subscribe(listener) {
  listeners.add(listener);
  window.addEventListener('storage', listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', listener);
  };
}

/** The colour theme in use ('kachim' or 'classic') and a setter that saves it. */
export function useThemeChoice() {
  const name = useSyncExternalStore(subscribe, read, () => DEFAULT_THEME);
  return { name, setName };
}

/** The Material theme and the Emotion cache for the App Router. */
export function Providers({ children }) {
  const { name } = useThemeChoice();
  return (
    <AppRouterCacheProvider>
      <ThemeProvider theme={THEMES[name].theme} defaultMode="system">
        <CssBaseline enableColorScheme />
        {children}
      </ThemeProvider>
    </AppRouterCacheProvider>
  );
}
