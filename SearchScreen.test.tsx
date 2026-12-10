import React from 'react';
import {Text, TextInput} from 'react-native';
import {act, create} from 'react-test-renderer';
import App from './SearchScreen';

function deferred() {
  let resolve!: (items: string[]) => void;
  let reject!: (cause: Error) => void;
  const promise = new Promise<string[]>((yes, no) => {resolve = yes; reject = no;});
  return {promise, resolve, reject};
}
const makeSearch = () => {
  const requests: ReturnType<typeof deferred>[] = [];
  const signals: AbortSignal[] = [];
  return {
    requests, signals,
    search: jest.fn((_q: string, signal: AbortSignal) => {
      signals.push(signal);
      const entry = deferred();
      requests.push(entry);
      // Deliberately ignores abort: the screen still has to discard stale results.
      return entry.promise;
    }),
  };
};
let screen: ReturnType<typeof create>;
async function mount(search: ReturnType<typeof makeSearch>['search']) {
  await act(async () => {screen = create(<App search={search} />);});
}
async function type(q: string) {
  await act(async () => {screen.root.findByType(TextInput).props.onChangeText(q);});
}
function text() {
  return screen.root.findAllByType(Text).map(node => node.props.children).join(' ');
}
afterEach(async () => {if (screen) await act(async () => {screen.unmount();});});

test('slower old result cannot overwrite a newer result', async () => {
  const {search, requests, signals} = makeSearch();
  await mount(search);
  await type('ca');
  await type('camera');
  expect(signals[0].aborted).toBe(true);
  await act(async () => {requests[1].resolve(['Camera']);});
  await act(async () => {requests[0].resolve(['Stale category']);});
  expect(text()).toContain('Camera');
  expect(text()).not.toContain('Stale category');
});
test('clearing cancels work and ignores a late rejection', async () => {
  const {search, requests, signals} = makeSearch();
  await mount(search);
  await type('old');
  await type(' ');
  expect(signals[0].aborted).toBe(true);
  await act(async () => {requests[0].reject(new Error('offline'));});
  expect(text()).not.toContain('Search failed');
  expect(text()).not.toContain('Searching');
});
test('latest failure is visible and a new query can recover', async () => {
  const {search, requests} = makeSearch();
  await mount(search);
  await type('old');
  await act(async () => {requests[0].reject(new Error('offline'));});
  expect(text()).toContain('Search failed');
  await type('new');
  expect(text()).toContain('Searching');
  await act(async () => {requests[1].resolve([]);});
  expect(text()).toContain('No matches');
});
test('unmount aborts active work', async () => {
  const {search, requests, signals} = makeSearch();
  await mount(search);
  await type('camera');
  await act(async () => {screen.unmount();});
  expect(signals[0].aborted).toBe(true);
  await act(async () => {requests[0].resolve(['Late']);});
});
