import {removeSubscription, saveSubscription} from './api/push';
import {toast} from './toast';

// Browser push on the account page: registers /serviceWorker.js on every
// page, and wires the [data-push-action] buttons where they exist.

function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = window.atob(base64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; ++i) out[i] = raw.charCodeAt(i);
  return out;
}

function keyToBase64(key: ArrayBuffer | null): string {
  if (!key) return '';
  return btoa(String.fromCharCode(...new Uint8Array(key)));
}

async function showStatus(doc: Document, reg: ServiceWorkerRegistration) {
  const enableBtn = doc.getElementById('enable-push-btn');
  const disableBtn = doc.getElementById('disable-push-btn');
  const badge = doc.getElementById('subscription-badge');
  if (!enableBtn || !disableBtn || !badge) return;

  const subscription = await reg.pushManager.getSubscription();
  if (subscription) {
    badge.textContent = 'Subscribed';
    badge.classList.remove('badge-neutral');
    badge.classList.add('badge-success');
    enableBtn.classList.add('hidden');
    disableBtn.classList.remove('hidden');
  } else {
    badge.textContent = 'Not subscribed';
    badge.classList.remove('badge-neutral', 'badge-success');
    badge.classList.add('badge-ghost');
    enableBtn.classList.remove('hidden');
    disableBtn.classList.add('hidden');
  }
}

async function enable(doc: Document, reg: ServiceWorkerRegistration) {
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') {
    toast.error('Notification permission denied');
    return;
  }
  const vapidPublicKey = doc
    .querySelector('[data-vapid-key]')
    ?.getAttribute('data-vapid-key');
  if (!vapidPublicKey) {
    toast.error('VAPID key not configured');
    return;
  }
  const subscription = await reg.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToUint8Array(vapidPublicKey),
  });
  await saveSubscription({
    endpoint: subscription.endpoint,
    keys: {
      p256dh: keyToBase64(subscription.getKey('p256dh')),
      auth: keyToBase64(subscription.getKey('auth')),
    },
  });
}

async function disable(reg: ServiceWorkerRegistration) {
  const subscription = await reg.pushManager.getSubscription();
  if (!subscription) return;
  await subscription.unsubscribe();
  await removeSubscription(subscription.endpoint);
}

export async function initPush(doc: Document) {
  if (!('serviceWorker' in navigator)) return;
  let reg: ServiceWorkerRegistration;
  try {
    reg = await navigator.serviceWorker.register('/serviceWorker.js', {
      scope: '/',
    });
  } catch (err) {
    console.error('service worker registration failed', err);
    return;
  }
  await showStatus(doc, reg);

  doc.addEventListener('click', event => {
    if (!(event.target instanceof Element)) return;
    const action = event.target
      .closest('[data-push-action]')
      ?.getAttribute('data-push-action');
    if (action !== 'enable' && action !== 'disable') return;
    const run = action === 'enable' ? enable(doc, reg) : disable(reg);
    run
      .then(() => showStatus(doc, reg))
      .catch((err: unknown) => {
        console.error(`push ${action} failed`, err);
        toast.error(`Failed to ${action} push notifications`);
      });
  });
}
