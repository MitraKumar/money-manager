// Copyright (c) Meta Platforms, Inc. and affiliates.

import { Layout, LayoutContent, Text } from '@astryxdesign/core';
import { useEffect, useState } from 'react';

export default function App() {
  const [status, setStatus] = useState('Checking connection…');

  useEffect(() => {
    const controller = new AbortController();

    async function checkHealth() {
      try {
        const response = await fetch('/v1/health', { signal: controller.signal });
        if (!response.ok || (await response.json()).status !== 'ok') {
          throw new Error('Unexpected health response');
        }
        setStatus('Connected to the server.');
      } catch {
        if (!controller.signal.aborted) {
          setStatus('Could not connect to the server. Reload to retry.');
        }
      }
    }

    void checkHealth();
    return () => controller.abort();
  }, []);

  return (
    <Layout
      content={
        <LayoutContent>
          <h1>Money Manager!!!!!!!!!!!!</h1>
          <output>
            <Text type="large">{status}</Text>
          </output>
        </LayoutContent>
      }
    />
  );
}
