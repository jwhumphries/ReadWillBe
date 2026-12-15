import {useCallback, useEffect, useRef, useState} from 'react';
import {isToastDetail, toastEvent} from '../toast';
import type {ToastDetail, ToastType} from '../toast';

interface Toast extends ToastDetail {
  id: number;
}

const alertClasses: Record<ToastType, string> = {
  success: 'alert-success',
  error: 'alert-error',
};

const dismissAfterMs = 3000;

export function Toaster() {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const nextIdRef = useRef(0);

  const dismiss = useCallback((id: number) => {
    setToasts(prev => prev.filter(t => t.id !== id));
  }, []);

  useEffect(() => {
    const handler = (e: Event) => {
      const detail: unknown = e instanceof CustomEvent ? e.detail : null;
      if (!isToastDetail(detail)) return;
      const id = ++nextIdRef.current;
      setToasts(prev => [...prev, {id, ...detail}]);
    };
    window.addEventListener(toastEvent, handler);
    return () => {
      window.removeEventListener(toastEvent, handler);
    };
  }, []);

  return (
    <div
      className="toast toast-top toast-end pointer-events-none z-50"
      role="status"
    >
      {toasts.map(t => (
        <ToastAlert key={t.id} toast={t} onDismiss={dismiss} />
      ))}
    </div>
  );
}

interface ToastAlertProps {
  toast: Toast;
  onDismiss: (id: number) => void;
}

function ToastAlert({toast, onDismiss}: ToastAlertProps) {
  useEffect(() => {
    const timer = setTimeout(() => {
      onDismiss(toast.id);
    }, dismissAfterMs);
    return () => {
      clearTimeout(timer);
    };
  }, [toast.id, onDismiss]);

  return (
    <button
      type="button"
      className={`alert ${alertClasses[toast.type]} pointer-events-auto cursor-pointer`}
      onClick={() => {
        onDismiss(toast.id);
      }}
    >
      <span>{toast.message}</span>
    </button>
  );
}
