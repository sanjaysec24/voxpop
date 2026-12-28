import { Menu } from 'lucide-react';
import { DASHBOARD_USER } from '../../data/dashboardData';
import type { BackendNotification } from '../../services/notificationApiService';
import type { DashboardNavId } from '../../types/dashboard';
import { VoxPopLogo } from '../brand/VoxPopLogo';
import { NotificationDropdown } from './NotificationDropdown';
import { UserProfileMenu } from './UserProfileMenu';

export interface MobileDashboardHeaderProps {
  drawerOpen: boolean;
  onOpenDrawer: () => void;
  onNavigateHome: () => void;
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
  onExitToLanding: () => void;
}

export function MobileDashboardHeader({
  drawerOpen,
  onOpenDrawer,
  onNavigateHome,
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
  onExitToLanding,
}: MobileDashboardHeaderProps) {
  return (
    <header className="md:hidden sticky top-0 z-30 flex h-[60px] w-full items-center justify-between gap-2 bg-[#FAF0E7]/95 backdrop-blur-md px-3.5 min-[390px]:px-4 border-b border-[#EDE3DC]/70">
      {/* Left: Hamburger + Official VOXPOP Logo */}
      <div className="flex items-center gap-2.5 min-w-0">
        <button
          type="button"
          onClick={onOpenDrawer}
          aria-label="Open navigation menu"
          aria-expanded={drawerOpen}
          aria-controls="mobile-dashboard-drawer"
          className="flex h-10 w-10 items-center justify-center rounded-xl border border-[#EDE3DC] bg-white text-[#171717] shadow-[0_2px_8px_-4px_rgba(23,23,23,0.08)] hover:bg-[#FFF0E7] hover:text-[#F15A24] transition-colors shrink-0 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#F15A24]"
        >
          <Menu className="h-5 w-5" aria-hidden="true" />
        </button>

        <button
          type="button"
          onClick={onNavigateHome}
          aria-label="VOXPOP Home"
          className="inline-flex items-center rounded-lg cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-[#F15A24]"
        >
          <VoxPopLogo variant="compact" size="sm" showRays={false} />
        </button>
      </div>

      {/* Right: Notification Bell + Circular User Avatar */}
      <div className="flex items-center gap-2 shrink-0">
        <NotificationDropdown
          compactButton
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

        <UserProfileMenu
          onSelectNav={onSelectNav}
          onExitToLanding={onExitToLanding}
          compactAvatarOnly
          avatarAlt={DASHBOARD_USER.fullName}
        />
      </div>
    </header>
  );
}
