import type htmx from 'htmx.org';
import {toast} from './toast';

interface SwapDetail {
  xhr: XMLHttpRequest;
  shouldSwap: boolean;
}

// The Go error handler answers htmx with a "toast" HX-Trigger, which htmx
// fires on error responses too, and the Toaster shows. Any other error
// response (a proxy error page, say) gets a generic toast instead.
export function needsErrorToast(detail: SwapDetail): boolean {
  const {status} = detail.xhr;
  if (status < 400 || status === 422) return false;
  return !detail.xhr.getResponseHeader('HX-Trigger')?.includes('"toast"');
}

export function configureHtmx(h: typeof htmx, doc: Document) {
  h.config.includeIndicatorStyles = false;
  // 422 is a form re-rendered with its validation errors; other errors
  // never land in the page.
  h.config.responseHandling = [
    {code: '204', swap: false},
    {code: '[23]..', swap: true},
    {code: '422', swap: true},
    {code: '[45]..', swap: false, error: true},
    {code: '...', swap: false},
  ];

  doc.addEventListener('htmx:beforeSwap', event => {
    const detail = (event as CustomEvent<SwapDetail>).detail;
    if (needsErrorToast(detail)) {
      toast.error(`Request failed (${detail.xhr.status}).`);
    }
  });
  doc.addEventListener('htmx:sendError', () => {
    toast.error('Could not reach the server.');
  });
}
