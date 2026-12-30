import { StatusBar } from 'expo-status-bar';
import { useState } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { useAppFocusBridge } from './src/hooks/useAppActive';
import { createQueryClient } from './src/queryClient';
import { ScoreboardScreen } from './src/screens/ScoreboardScreen';

function AppShell() {
  // Refetch stale boards when the app returns to the foreground.
  useAppFocusBridge();

  return (
    <>
      <ScoreboardScreen />
      <StatusBar style="auto" />
    </>
  );
}

export default function App() {
  const [queryClient] = useState(() => createQueryClient());

  return (
    <SafeAreaProvider>
      <QueryClientProvider client={queryClient}>
        <AppShell />
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}
