import { Menu } from 'lucide-react';
import type { BackendNotification } from '../../services/notificationApiService';
import type { DashboardNavId } from '../../types/dashboard';
import { NotificationDropdown } from './NotificationDropdown';
import { SearchBar } from './SearchBar';
import { UserProfileMenu } from './UserProfileMenu';

export interface TopbarProps {
  searchQuery: string;
  onSearchChange: (value: string) => void;
  notifications: BackendNotification[];
  unreadCount: number;
  notificationsLoading: boolean;
  notificationsError: string | null;
  hasMoreNotifications: boolean;
  onRetryNotifications: () => void;
  onLoadMoreNotifications: () => void;
  onMarkAllRead: () => void;
  onSelectNotification: (item: BackendNotification) => void;
  onDeleteNotification: (id: string) => void;
  onSelectNav: (id: DashboardNavId) => void;
  onOpenMobileSidebar: () => void;
  onExitToLanding: () => void;
}

export function Topbar({
  searchQuery,
  onSearchChange,
  notifications,
  unreadCount,
  notificationsLoading,
  notificationsError,
  hasMoreNotifications,
  onRetryNotifications,
  onLoadMoreNotifications,
  onMarkAllRead,
  onSelectNotification,
  onDeleteNotification,
  onSelectNav,
  onOpenMobileSidebar,
  onExitToLanding,
}: TopbarProps) {
  return (
    <header className="sticky top-0 z-30 flex h-[74px] sm:h-[80px] w-full items-center justify-between gap-3 sm:gap-6 bg-[#FAF0E7]/90 backdrop-blur-md px-4 sm:px-6 lg:px-8 border-b border-[#EDE3DC]/70">
      <div className="flex flex-1 items-center gap-3 min-w-0">
        <button
          type="button"
          onClick={onOpenMobileSidebar}
          aria-label="Open dashboard menu"
          className="inline-flex lg:hidden h-10 w-10 items-center justify-center rounded-xl border border-[#EDE3DC] bg-white text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F15A24] shrink-0 cursor-pointer"
        >
          <Menu className="h-5 w-5" />
        </button>

        <SearchBar value={searchQuery} onChange={onSearchChange} />
      </div>

      <div className="flex items-center gap-3 sm:gap-4 shrink-0">
        <NotificationDropdown
          notifications={notifications}
          unreadCount={unreadCount}
          isLoading={notificationsLoading}
          error={notificationsError}
          hasMore={hasMoreNotifications}
          onRetry={onRetryNotifications}
          onLoadMore={onLoadMoreNotifications}
          onMarkAllRead={onMarkAllRead}
          onSelectNotification={onSelectNotification}
          onDeleteNotification={onDeleteNotification}
        />

        <UserProfileMenu onSelectNav={onSelectNav} onExitToLanding={onExitToLanding} />
      </div>
    </header>
  );
}
