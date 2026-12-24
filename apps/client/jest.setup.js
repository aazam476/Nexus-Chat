// Reanimated needs its native UI-thread runtime, which Jest does not have,
// and its bundled mock loads native code too. The components use only
// few things from it, so they are replaced with plain equivalents here:
// shared values hold a number, and animations jump to their end.
// Tests turn reduced motion on with globalThis.mockReducedMotion = true.
jest.mock("react-native-reanimated", () => {
  const { Text, View } = jest.requireActual("react-native");
  const { useRef } = jest.requireActual("react");
  const sharedValue = (initial) => {
    let value = initial;
    return { get: () => value, set: (next) => (value = next) };
  };
  return {
    __esModule: true,
    default: { View, Text },
    cubicBezier: (x1, y1, x2, y2) => `cubic-bezier(${x1}, ${y1}, ${x2}, ${y2})`,
    useReducedMotion: () => globalThis.mockReducedMotion === true,
    useSharedValue: (initial) => useRef(sharedValue(initial)).current,
    useAnimatedStyle: (style) => style(),
    withSpring: (to) => to,
  };
});
jest.mock("react-native-worklets", () => ({ scheduleOnRN: (fn, ...args) => fn(...args) }));

// Gestures need the native gesture handler. A detector renders its child
// in a view carrying the gesture's configuration, so tests can find it by
// the gesture's testID and call its callbacks as a finger would.
jest.mock("react-native-gesture-handler", () => {
  const { createElement } = jest.requireActual("react");
  const { View } = jest.requireActual("react-native");
  return {
    GestureHandlerRootView: View,
    usePanGesture: (config) => config,
    GestureDetector: ({ gesture, children }) =>
      createElement(View, { testID: gesture.testID, gesture }, children),
  };
});

// Navigation is checked by what the screens ask for, not by a real router.
// Tests set a route's parameters with globalThis.mockSearchParams.
jest.mock("expo-router", () => {
  const { createElement } = jest.requireActual("react");
  const { Text } = jest.requireActual("react-native");
  return {
    router: { replace: jest.fn(), push: jest.fn(), back: jest.fn() },
    useLocalSearchParams: () => globalThis.mockSearchParams ?? {},
    Redirect: ({ href }) => createElement(Text, null, `redirect:${href}`),
    Stack: () => null,
  };
});

// op-sqlite is native code; screens get the database through the messaging
// environment, and the database tests drive a fake of it.
jest.mock("@op-engineering/op-sqlite", () => ({ open: jest.fn() }));
// react-native-quick-crypto is native code; its own mock forwards to Node's crypto.
jest.mock("react-native-quick-crypto", () => jest.requireActual("react-native-quick-crypto/jest"));
// LiveKit's native WebRTC and React Native SDK need a phone; tests use a
// stand-in that records what the app asked of it (src/testing/nativeWebRtc.ts).
jest.mock("@livekit/react-native-webrtc", () => jest.requireActual("./src/testing/nativeWebRtc.ts").webrtc);
jest.mock("@livekit/react-native", () => jest.requireActual("./src/testing/nativeWebRtc.ts").sdk);
