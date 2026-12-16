import {QueryClient, QueryClientProvider} from '@tanstack/react-query';
import {act, fireEvent, render, screen} from '@testing-library/react';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {toastEvent, type ToastDetail} from '../toast';
import {DashboardReadings} from './DashboardReadings';

const planGroups = [
  {
    plan: {id: 1, title: 'Psalms'},
    readings: [
      {
        id: 10,
        date: '2025-01-15',
        content: 'Psalm 1',
        status: 'pending' as const,
        isOverdue: false,
      },
    ],
    hasOverdue: false,
  },
  {
    plan: {id: 2, title: 'Gospels'},
    readings: [
      {
        id: 20,
        date: '2025-01-15',
        content: 'John 1',
        status: 'pending' as const,
        isOverdue: false,
      },
    ],
    hasOverdue: false,
  },
];

function renderReadings() {
  const client = new QueryClient({defaultOptions: {mutations: {retry: false}}});
  render(
    <QueryClientProvider client={client}>
      <DashboardReadings planGroups={planGroups} />
    </QueryClientProvider>,
  );
}

describe('DashboardReadings', () => {
  let toasts: ToastDetail[];

  beforeEach(() => {
    toasts = [];
    window.addEventListener(toastEvent, e => {
      toasts.push((e as CustomEvent<ToastDetail>).detail);
    });
  });

  it('finishes every reading completed while an earlier one is in flight', async () => {
    const pending: Array<(r: Response) => void> = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(() => new Promise<Response>(resolve => pending.push(resolve))),
    );
    const statsUpdated = vi.fn();
    document.body.addEventListener('stats-updated', statsUpdated);
    renderReadings();

    fireEvent.click(
      screen.getByRole('button', {name: 'Mark Psalms reading as complete'}),
    );
    fireEvent.click(
      screen.getByRole('button', {name: 'Mark Gospels reading as complete'}),
    );
    await vi.waitFor(() => {
      expect(pending).toHaveLength(2);
    });
    await act(async () => {
      for (const resolve of pending) resolve(new Response(null, {status: 204}));
      await Promise.resolve();
    });

    await vi.waitFor(() => {
      expect(screen.queryByText('Psalm 1')).toBeNull();
      expect(screen.queryByText('John 1')).toBeNull();
    });
    expect(toasts.filter(t => t.type === 'success')).toHaveLength(2);
    expect(statsUpdated).toHaveBeenCalledTimes(2);
  });

  it('keeps the reading and shows an error toast when completing fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(new Response('boom', {status: 500}))),
    );
    renderReadings();

    fireEvent.click(
      screen.getByRole('button', {name: 'Mark Psalms reading as complete'}),
    );

    await vi.waitFor(() => {
      expect(toasts).toContainEqual({
        message: 'Failed to complete reading',
        type: 'error',
      });
    });
    expect(screen.getByText('Psalm 1')).toBeTruthy();
  });
});
