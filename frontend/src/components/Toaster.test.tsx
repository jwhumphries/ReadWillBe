import {act, fireEvent, render, screen} from '@testing-library/react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import {toast} from '../toast';
import {Toaster} from './Toaster';

describe('Toaster', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows toast() calls and dismisses them on click', () => {
    render(<Toaster />);
    act(() => {
      toast.success('Reading completed!');
    });

    const alert = screen.getByRole('button', {name: 'Reading completed!'});
    expect(alert).toHaveClass('alert-success');

    fireEvent.click(alert);
    expect(screen.queryByText('Reading completed!')).not.toBeInTheDocument();
  });

  it('announces toasts through a live region that is already on the page', () => {
    render(<Toaster />);
    const region = screen.getByRole('status');
    act(() => {
      toast.error('Failed to complete reading');
    });

    expect(region).toHaveTextContent('Failed to complete reading');
  });

  it('dismisses toasts after three seconds', () => {
    vi.useFakeTimers();
    render(<Toaster />);
    act(() => {
      toast.error('Failed to complete reading');
    });
    expect(screen.getByText('Failed to complete reading')).toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(3000);
    });
    expect(
      screen.queryByText('Failed to complete reading'),
    ).not.toBeInTheDocument();
  });

  it('ignores toast events without a valid detail', () => {
    render(<Toaster />);
    act(() => {
      window.dispatchEvent(new CustomEvent('toast', {detail: {type: 'info'}}));
    });
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });
});
