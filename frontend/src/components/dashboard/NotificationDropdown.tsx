import { useEffect, useRef, useState } from 'react';
import {
  Bell,
  Loader2,
  RefreshCw,
  Rocket,
  ShieldCheck,
  Sparkles,
  Trash2,
} from 'lucide-react';
import {
  formatRelativeTime,
  type BackendNotification,
  type BackendNotificationType,
} from '../../services/notificationApiService';

function renderNotificationIcon(type: BackendNotificationType) {
  switch (type) {
    case 'poll_published':
      return <Rocket className="h-3.5 w-3.5 text-[#F15A24]" aria-hidden="true" />;
    case 'poll_deleted':
      return <Trash2 className="h-3.5 w-3.5 text-[#DC2626]" aria-hidden="true" />;
    case 'password_changed':
      return <ShieldCheck className="h-3.5 w-3.5 text-[#16A34A]" aria-hidden="true" />;
    case 'account_welcome':
    default:
      return <Sparkles className="h-3.5 w-3.5 text-[#F59E0B]" aria-hidden="true" />;
  }
}

export interface NotificationDropdownProps {
  notifications: BackendNotification[];
  unreadCount: number;
  isLoading: boolean;
  error: string | null;
  hasMore: boolean;
  onRetry: () => void;
  onLoadMore: () => void;
  onMarkAllRead: () => void;
  onSelectNotification: (notification: BackendNotification) => void;
  onDeleteNotification: (id: string) => void;
  compactButton?: boolean;
}

export function NotificationDropdown({
  notifications,
  unreadCount,
  isLoading,
  error,
  hasMore,
  onRetry,
  onLoadMore,
  onMarkAllRead,
  onSelectNotification,
  onDeleteNotification,
  compactButton = false,
}: NotificationDropdownProps) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', handleOutside);
    window.addEventListener('keydown', handleEsc);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      window.removeEventListener('keydown', handleEsc);
    };
  }, [open]);

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((prev) => !prev)}
        aria-label={
          unreadCount > 0 ? `Notifications (${unreadCount} unread)` : 'Notifications'
        }
        aria-expanded={open}
        className={
          compactButton
            ? 'relative flex h-10 w-10 items-center justify-center rounded-full border border-[#EDE3DC] bg-white text-[#171717] shadow-[0_2px_8px_-4px_rgba(23,23,23,0.08)] transition-colors hover:bg-[#FFF0E7] hover:text-[#F15A24] cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#F15A24]'
            : 'relative flex h-10 w-10 sm:h-11 sm:w-11 items-center justify-center rounded-full border border-[#EDE3DC] bg-white text-[#171717] shadow-[0_2px_8px_-4px_rgba(23,23,23,0.08)] transition-colors hover:bg-[#FFF0E7] hover:text-[#F15A24] cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#F15A24]'
        }
      >
        <Bell className="h-[18px] w-[18px]" aria-hidden="true" />
        {unreadCount > 0 ? (
          <span
            className="absolute -right-1 -top-1 flex min-w-[18px] h-[18px] items-center justify-center rounded-full bg-[#F15A24] px-1 text-[10px] font-extrabold leading-none text-white ring-2 ring-white tabular-nums"
            aria-hidden="true"
          >
            {unreadCount > 99 ? '99+' : unreadCount}
          </span>
        ) : null}
      </button>

      {open ? (
        <div
          className={
            compactButton
              ? 'absolute right-0 mt-2 w-[290px] max-w-[calc(100vw-28px)] rounded-2xl border border-[#EDE3DC] bg-white p-3 shadow-[0_20px_44px_-12px_rgba(23,23,23,0.18)] z-50'
              : 'absolute right-0 mt-2 w-72 sm:w-80 rounded-2xl border border-[#EDE3DC] bg-white p-3 shadow-[0_20px_44px_-12px_rgba(23,23,23,0.16)] z-50'
          }
        >
          <div className="flex items-center justify-between pb-2.5 border-b border-[#EDE3DC]">
            <p className="text-xs font-bold text-[#171717]">
              Notifications{unreadCount > 0 ? ` (${unreadCount})` : ''}
            </p>
            {unreadCount > 0 ? (
              <button
                type="button"
                onClick={onMarkAllRead}
                className="text-[11px] font-semibold text-[#F15A24] hover:underline cursor-pointer"
              >
                Mark all read
              </button>
            ) : null}
          </div>

          <div className="mt-2 max-h-[320px] overflow-y-auto space-y-1.5 pr-0.5">
            {isLoading && notifications.length === 0 ? (
              <div className="flex items-center justify-center gap-2 py-8 text-xs font-medium text-[#5F5A56]">
                <Loader2 className="h-4 w-4 animate-spin text-[#F15A24]" aria-hidden="true" />
                <span>Loading notifications...</span>
              </div>
            ) : error ? (
              <div className="rounded-xl bg-[#FEF2F2] p-3 text-center text-xs">
                <p className="font-semibold text-[#B91C1C]">{error}</p>
                <button
                  type="button"
                  onClick={onRetry}
                  className="mt-2 inline-flex items-center gap-1 font-bold text-[#F15A24] hover:underline cursor-pointer"
                >
                  <RefreshCw className="h-3 w-3" aria-hidden="true" />
                  <span>Retry</span>
                </button>
              </div>
            ) : notifications.length === 0 ? (
              <p className="py-8 text-center text-xs font-medium text-[#5F5A56]">
                No notifications yet.
              </p>
            ) : (
              notifications.map((item) => (
                <div
                  key={item.id}
                  className={`group flex items-start justify-between gap-2 rounded-xl px-3 py-2 text-xs transition-colors ${
                    !item.isRead
                      ? 'bg-[#FFF0E7]/75 hover:bg-[#FFF0E7]'
                      : 'bg-[#FAF7F2]/60 hover:bg-[#FAF7F2]'
                  }`}
                >
                  <div className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-white border border-[#EDE3DC]">
                    {renderNotificationIcon(item.type)}
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      onSelectNotification(item);
                      if (item.pollSlug) setOpen(false);
                    }}
                    className="flex-1 text-left min-w-0 cursor-pointer"
                  >
                    <p className="font-bold text-[#171717] truncate">{item.title}</p>
                    <p className="mt-0.5 text-[11.5px] text-[#5F5A56] line-clamp-2">
                      {item.message}
                    </p>
                    <p className="mt-1 text-[10.5px] font-medium text-[#9CA3AF]">
                      {formatRelativeTime(item.createdAt)}
                    </p>
                  </button>

                  <button
                    type="button"
                    aria-label={`Delete notification ${item.title}`}
                    onClick={() => onDeleteNotification(item.id)}
                    className="mt-0.5 shrink-0 rounded-lg p-1 text-[#9CA3AF] hover:bg-white hover:text-[#DC2626] cursor-pointer"
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>
              ))
            )}

            {hasMore && !error ? (
              <button
                type="button"
                disabled={isLoading}
                onClick={onLoadMore}
                className="w-full rounded-xl border border-[#EDE3DC] bg-white py-1.5 text-[11px] font-semibold text-[#171717] hover:bg-[#FAF7F2] disabled:opacity-50 cursor-pointer"
              >
                {isLoading ? 'Loading...' : 'Load more'}
              </button>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
