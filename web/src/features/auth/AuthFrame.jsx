// Copyright (c) Meta Platforms, Inc. and affiliates.

import { Center } from '@astryxdesign/core/Center';
import { VStack } from '@astryxdesign/core/Layout';
import { Heading } from '@astryxdesign/core/Text';

export default function AuthFrame({ children }) {
  return (
    <main>
      <Center axis="both" padding={6} style={{ minHeight: '100dvh', backgroundColor: 'var(--color-background-body)' }}>
        <VStack gap={4} hAlign="center" style={{ width: '100%', maxWidth: '28rem' }}>
          <Heading level={1}>Money Manager</Heading>
          {children}
        </VStack>
      </Center>
    </main>
  );
}
