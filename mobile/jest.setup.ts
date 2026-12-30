import mockAsyncStorage from '@react-native-async-storage/async-storage/jest/async-storage-mock';

// AsyncStorage has no native module in Jest; swap in the official in-memory mock.
// The `mock` prefix lets babel-jest hoist this factory above the import.
jest.mock('@react-native-async-storage/async-storage', () => mockAsyncStorage);
