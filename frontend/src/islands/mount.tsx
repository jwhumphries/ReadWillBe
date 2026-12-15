import {QueryClientProvider} from '@tanstack/react-query';
import {createElement, StrictMode} from 'react';
import type {FunctionComponent} from 'react';
import {createRoot} from 'react-dom/client';
import {ErrorBoundary} from '../components/ErrorBoundary';
import {queryClient} from '../lib/queryClient';
import type {Island} from './element';

// Replaces the server-rendered fallback with the island. Islands share one
// query client, so their caches agree.
export function mountIsland(
  el: HTMLElement,
  Component: Island,
  props: unknown,
): () => void {
  el.replaceChildren();
  const root = createRoot(el);
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <ErrorBoundary>
          {createElement(
            Component as FunctionComponent<object>,
            props as object,
          )}
        </ErrorBoundary>
      </QueryClientProvider>
    </StrictMode>,
  );
  return () => {
    root.unmount();
  };
}
