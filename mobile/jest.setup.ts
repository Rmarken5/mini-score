import mockAsyncStorage from '@react-native-async-storage/async-storage/jest/async-storage-mock';

// AsyncStorage has no native module in Jest; swap in the official in-memory mock.
// The `mock` prefix lets babel-jest hoist this factory above the import.
jest.mock('@react-native-async-storage/async-storage', () => mockAsyncStorage);

// expo-web-browser has no native module in Jest; mock the in-app browser tab.
jest.mock('expo-web-browser', () => ({
  openBrowserAsync: jest.fn(async () => ({ type: 'opened' })),
  dismissBrowser: jest.fn(async () => ({ type: 'dismissed' })),
}));
