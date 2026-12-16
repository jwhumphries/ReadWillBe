import {describe, expect, it} from 'vitest';
import {needsErrorToast} from './htmx';

function detail(status: number, trigger: string | null = null) {
  const xhr = {
    status,
    getResponseHeader: (name: string) =>
      name === 'HX-Trigger' ? trigger : null,
  } as XMLHttpRequest;
  return {xhr, shouldSwap: false};
}

describe('needsErrorToast', () => {
  it.each([200, 204, 422])('leaves a %i response alone', status => {
    expect(needsErrorToast(detail(status))).toBe(false);
  });

  it('leaves errors that carry the server toast to the Toaster', () => {
    const trigger = '{"toast":{"message":"Not Found","type":"error"}}';
    expect(needsErrorToast(detail(404, trigger))).toBe(false);
  });

  it('toasts other error responses', () => {
    expect(needsErrorToast(detail(502))).toBe(true);
    expect(needsErrorToast(detail(500, '{"stats-updated":true}'))).toBe(true);
  });
});
