export type ToastType = 'success' | 'error';

export interface ToastDetail {
  message: string;
  type: ToastType;
}

export const toastEvent = 'toast';

function show(message: string, type: ToastType) {
  window.dispatchEvent(
    new CustomEvent<ToastDetail>(toastEvent, {detail: {message, type}}),
  );
}

export const toast = {
  success: (message: string) => {
    show(message, 'success');
  },
  error: (message: string) => {
    show(message, 'error');
  },
};

export function isToastDetail(value: unknown): value is ToastDetail {
  return (
    typeof value === 'object' &&
    value !== null &&
    'message' in value &&
    typeof value.message === 'string' &&
    'type' in value &&
    (value.type === 'success' || value.type === 'error')
  );
}
