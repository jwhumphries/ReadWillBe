import {createRoot} from 'react-dom/client';
import {Toaster} from './components/Toaster';

// Mounts the one Toaster, which shows toast() calls from islands and the
// "toast" events the server sends through HX-Trigger.
export function mountToaster(doc: Document) {
  const el = doc.createElement('div');
  el.id = 'react-global-root';
  doc.body.append(el);
  createRoot(el).render(<Toaster />);
}
