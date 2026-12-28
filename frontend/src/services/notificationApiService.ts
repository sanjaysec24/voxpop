import type { PollPagination } from '../types/poll';
import { apiDelete, apiGet, apiPatch } from './apiClient';

export type BackendNotificationType =
  | 'account_welcome'
  | 'poll_published'
  | 'poll_deleted'
  | 'password_changed';

export interface BackendNotification {
  id: string;
  type: BackendNotificationType;
  title: string;
  message: string;
  pollId?: string;
  pollSlug?: string;
  isRead: boolean;
  createdAt: string;
}

export interface NotificationListApiResponse {
  notifications: BackendNotification[];
  unreadCount: number;
  pagination: PollPagination;
}

export function listNotifications(params: {
  page?: number;
  limit?: number;
  unread?: boolean;
} = {}): Promise<NotificationListApiResponse> {
  const search = new URLSearchParams();
  if (params.page && params.page > 0) {
    search.set('page', String(params.page));
  }
  if (params.limit && params.limit > 0) {
    search.set('limit', String(params.limit));
  }
  if (params.unread) {
    search.set('unread', 'true');
  }
  const qs = search.toString();
  return apiGet<NotificationListApiResponse>(
    qs ? `/api/notifications?${qs}` : '/api/notifications',
    { auth: true },
  );
}

export function getUnreadNotificationCount(): Promise<{ unreadCount: number }> {
  return apiGet<{ unreadCount: number }>('/api/notifications/unread-count', {
    auth: true,
  });
}

export function markNotificationRead(id: string): Promise<BackendNotification> {
  return apiPatch<BackendNotification>(
    `/api/notifications/${encodeURIComponent(id)}/read`,
    undefined,
    { auth: true },
  );
}

export function markAllNotificationsRead(): Promise<{
  message: string;
  updatedCount: number;
}> {
  return apiPatch<{ message: string; updatedCount: number }>(
    '/api/notifications/read-all',
    undefined,
    { auth: true },
  );
}

export function deleteNotification(id: string): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(
    `/api/notifications/${encodeURIComponent(id)}`,
    { auth: true },
  );
}

export function formatRelativeTime(iso: string): string {
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return 'Recently';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return 'Just now';
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHours = Math.floor(diffMin / 60);
  if (diffHours < 24) return `${diffHours}h ago`;
  const diffDays = Math.floor(diffHours / 24);
  if (diffDays < 7) return `${diffDays}d ago`;
  return new Date(ts).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
  });
}
