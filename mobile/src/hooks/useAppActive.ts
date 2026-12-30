import { useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { focusManager } from '@tanstack/react-query';

/**
 * Background/inactive states pause polling and focus refetches. A null or
 * unknown state (e.g. while the native bridge is still starting) counts as
 * active, matching TanStack Query's default focused state.
 */
export function isAppStateActive(state: string | null | undefined): boolean {
  return state !== 'background' && state !== 'inactive';
}

/** True while the app is in the foreground. Used to pause live polling. */
export function useAppActive(): boolean {
  const [active, setActive] = useState(() => isAppStateActive(AppState.currentState));

  useEffect(() => {
    const subscription = AppState.addEventListener('change', (state) => {
      setActive(isAppStateActive(state));
    });
    return () => subscription.remove();
  }, []);

  return active;
}

/**
 * Bridges React Native's AppState to TanStack Query's focusManager so queries
 * refetch when the app returns to the foreground (and pause when backgrounded).
 */
export function useAppFocusBridge(): void {
  useEffect(() => {
    const subscription = AppState.addEventListener('change', (state) => {
      focusManager.setFocused(state === 'active');
    });
    return () => {
      subscription.remove();
      focusManager.setFocused(undefined);
    };
  }, []);
}
