import {api} from './client';

export interface PushSubscriptionBody {
  endpoint: string;
  keys: {p256dh: string; auth: string};
}

export function saveSubscription(body: PushSubscriptionBody) {
  return api.post<undefined>('/api/push/subscribe', body);
}

export function removeSubscription(endpoint: string) {
  return api.post<undefined>('/api/push/unsubscribe', {endpoint});
}
