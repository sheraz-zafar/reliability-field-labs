import React, {useEffect, useRef, useState} from 'react';
import {StyleSheet, Text, TextInput, View} from 'react-native';

type Search = (query: string, signal: AbortSignal) => Promise<string[]>;
type State = {status: 'idle' | 'loading' | 'ready' | 'failed'; items: string[]};

const demoSearch: Search = (query, signal) =>
  new Promise((resolve, reject) => {
    const onAbort = () => {
      clearTimeout(timer);
      reject(new Error('Search cancelled'));
    };
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', onAbort);
      resolve(['Camera', 'Case study', 'Catalog', 'Document', 'Inventory'].filter(
        entry => entry.toLowerCase().includes(query.toLowerCase()),
      ));
    }, 250);
    signal.addEventListener('abort', onAbort, {once: true});
    if (signal.aborted) {
      onAbort();
    }
  });

export default function SearchScreen({search = demoSearch}: {search?: Search}) {
  const [query, setQuery] = useState('');
  const [state, setState] = useState<State>({status: 'idle', items: []});
  const generation = useRef(0);
  const active = useRef<AbortController | null>(null);

  useEffect(() => () => {
    generation.current += 1;
    active.current?.abort();
  }, []);

  const changeQuery = async (value: string) => {
    const latest = ++generation.current;
    active.current?.abort();
    active.current = null;
    setQuery(value);
    const trimmed = value.trim();
    if (!trimmed) {
      setState({status: 'idle', items: []});
      return;
    }
    const request = new AbortController();
    active.current = request;
    setState({status: 'loading', items: []});
    try {
      const items = await search(trimmed, request.signal);
      if (latest === generation.current) {
        setState({status: 'ready', items});
      }
    } catch {
      if (latest === generation.current) {
        setState({status: 'failed', items: []});
      }
    } finally {
      if (latest === generation.current) {
        active.current = null;
      }
    }
  };

  return (
    <View style={styles.container}>
      <Text accessibilityRole="header" style={styles.heading}>Parts search</Text>
      <TextInput accessibilityLabel="Search parts" style={styles.input} value={query} onChangeText={changeQuery} />
      {state.status === 'loading' && <Text accessibilityLiveRegion="polite">Searching…</Text>}
      {state.status === 'failed' && <Text accessibilityRole="alert">Search failed. Edit the query to try again.</Text>}
      {state.status === 'ready' && !state.items.length && <Text>No matches</Text>}
      {state.items.map((item, i) => <Text key={`${i}:${item}`}>{item}</Text>)}
    </View>
  );
}
const styles = StyleSheet.create({
  container: {padding: 24, gap: 12}, heading: {fontSize: 24, fontWeight: '700'},
  input: {borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, minHeight: 44},
});
