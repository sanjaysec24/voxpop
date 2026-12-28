import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2 } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { DashboardLayout } from '../../components/dashboard/DashboardLayout';
import { WelcomeBanner } from '../../components/dashboard/WelcomeBanner';
import { StatsGrid } from '../../components/dashboard/StatsGrid';
import { RecentPolls } from '../../components/dashboard/RecentPolls';
import { VoteActivity } from '../../components/dashboard/VoteActivity';
import { MobileWelcomeBanner } from '../../components/dashboard/MobileWelcomeBanner';
import { MobileStatsGrid } from '../../components/dashboard/MobileStatsGrid';
import { MobileRecentPolls } from '../../components/dashboard/MobileRecentPolls';
import { MobileVoteActivity } from '../../components/dashboard/MobileVoteActivity';
import { AnalyticsPage } from '../Analytics/AnalyticsPage';
import { CreatePollPage } from '../CreatePoll/CreatePollPage';
import { ExplorePollsPage } from '../ExplorePolls/ExplorePollsPage';
import { MyPollsPage } from '../MyPolls/MyPollsPage';
import { ProfilePage } from '../Profile/ProfilePage';
import { PublicPollDetailPage } from '../PublicPoll/PublicPollDetailPage';
import { SettingsPage } from '../Settings/SettingsPage';
import { INITIAL_PUBLIC_POLLS } from '../../data/explorePollsData';
import {
  fetchAllCreatorPolls,
  fetchEligiblePollsTotalVotes,
  type TotalVotesSummary,
} from '../../services/analyticsService';
import {
  deleteNotification,
  getUnreadNotificationCount,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type BackendNotification,
} from '../../services/notificationApiService';
import { publishPoll } from '../../services/pollApiService';
import { mapBackendPollToRecentPoll } from '../../services/pollService';
import type {
  DashboardNavId,
  DashboardStat,
  RecentPollItem,
} from '../../types/dashboard';
import type { PublicPollItem } from '../../types/explore';
import type { BackendPoll } from '../../types/poll';
import { filterPollsByQuery } from '../../utils/dashboardHelpers';
import {
  applyVoteToPublicPoll,
  toggleBookmarkId,
} from '../../utils/explorePollsHelpers';

const BOOKMARKS_STORAGE_KEY = 'voxpop_bookmarked_polls_v1';
const VOTES_STORAGE_KEY = 'voxpop_public_votes_v1';

export interface DashboardPageProps {
  onNavigateLanding: () => void;
  initialNav?: DashboardNavId;
  initialPublicPollSlug?: string | null;
  onClearPublicPollSlug?: () => void;
  onNavChange?: (nav: DashboardNavId) => void;
}

export function DashboardPage({
  onNavigateLanding,
  initialNav = 'dashboard',
  initialPublicPollSlug = null,
  onClearPublicPollSlug,
  onNavChange,
}: DashboardPageProps) {
  const { user, isAuthenticated, logout } = useAuth();
  const [activeNav, setActiveNavState] = useState<DashboardNavId>(initialNav);
  const [searchQuery, setSearchQuery] = useState('');
  const [creatorPolls, setCreatorPolls] = useState<BackendPoll[]>([]);
  const [totalPollsCount, setTotalPollsCount] = useState(0);
  const [pollsListIncomplete, setPollsListIncomplete] = useState(false);
  const [votesSummary, setVotesSummary] = useState<TotalVotesSummary | null>(null);
  const [isLoadingVotes, setIsLoadingVotes] = useState(false);
  const [pollsRefreshToken, setPollsRefreshToken] = useState(0);
  const [publicPolls, setPublicPolls] =
    useState<PublicPollItem[]>(INITIAL_PUBLIC_POLLS);
  const [bookmarkedIds, setBookmarkedIds] = useState<string[]>(() => {
    if (typeof window === 'undefined') return [];
    try {
      const raw = window.localStorage.getItem(BOOKMARKS_STORAGE_KEY);
      return raw ? (JSON.parse(raw) as string[]) : [];
    } catch {
      return [];
    }
  });
  const [votedPollChoices, setVotedPollChoices] = useState<
    Record<string, string>
  >(() => {
    if (typeof window === 'undefined') return {};
    try {
      const raw = window.localStorage.getItem(VOTES_STORAGE_KEY);
      return raw ? (JSON.parse(raw) as Record<string, string>) : {};
    } catch {
      return {};
    }
  });
  const [activePublicPollId, setActivePublicPollId] = useState<string | null>(
    () => {
      if (!initialPublicPollSlug) return null;
      const found = INITIAL_PUBLIC_POLLS.find(
        (p) => p.shareSlug === initialPublicPollSlug || p.id === initialPublicPollSlug,
      );
      return found ? found.id : null;
    },
  );
  const [focusedAnalyticsPollId, setFocusedAnalyticsPollId] = useState<
    string | null
  >(null);
  const [editingPoll, setEditingPoll] = useState<BackendPoll | null>(null);
  const [notifications, setNotifications] = useState<BackendNotification[]>([]);
  const [unreadCount, setUnreadCount] = useState(0);
  const [notificationsLoading, setNotificationsLoading] = useState(false);
  const [notificationsError, setNotificationsError] = useState<string | null>(null);
  const [notifPage, setNotifPage] = useState(1);
  const [notifTotalPages, setNotifTotalPages] = useState(0);
  const [feedbackMessage, setFeedbackMessage] = useState<string | null>(null);

  const previousNavRef = useRef<DashboardNavId>('dashboard');

  useEffect(() => {
    if (!isAuthenticated || !user?.id) {
      setCreatorPolls([]);
      setTotalPollsCount(0);
      setPollsListIncomplete(false);
      setVotesSummary(null);
      setIsLoadingVotes(false);
      setEditingPoll(null);
      return;
    }

    let active = true;
    setIsLoadingVotes(true);

    fetchAllCreatorPolls()
      .then(async (res) => {
        if (!active) return;
        setCreatorPolls(res.polls);
        setTotalPollsCount(res.totalBackendPolls);
        setPollsListIncomplete(res.pollsListIncomplete);
        const summary = await fetchEligiblePollsTotalVotes(res.polls);
        if (!active) return;
        setVotesSummary(summary);
      })
      .catch(() => {
        if (!active) return;
        setVotesSummary(null);
      })
      .finally(() => {
        if (active) {
          setIsLoadingVotes(false);
        }
      });

    return () => {
      active = false;
    };
  }, [isAuthenticated, user?.id, pollsRefreshToken]);

  const triggerPollsRefresh = useCallback(() => {
    setPollsRefreshToken((prev) => prev + 1);
  }, []);

  const fetchNotificationsPage = useCallback(
    async (targetPage: number, append: boolean) => {
      if (!isAuthenticated || !user?.id) {
        setNotifications([]);
        setUnreadCount(0);
        setNotifTotalPages(0);
        return;
      }
      setNotificationsLoading(true);
      setNotificationsError(null);
      try {
        const res = await listNotifications({ page: targetPage, limit: 10 });
        setUnreadCount(res.unreadCount);
        setNotifPage(res.pagination.page);
        setNotifTotalPages(res.pagination.totalPages);
        setNotifications((prev) =>
          append ? [...prev, ...res.notifications] : res.notifications,
        );
      } catch (err) {
        setNotificationsError(
          err instanceof Error ? err.message : 'Unable to load notifications.',
        );
      } finally {
        setNotificationsLoading(false);
      }
    },
    [isAuthenticated, user?.id],
  );

  useEffect(() => {
    if (!isAuthenticated || !user?.id) {
      setNotifications([]);
      setUnreadCount(0);
      setNotifPage(1);
      setNotifTotalPages(0);
      setNotificationsError(null);
      return;
    }
    void fetchNotificationsPage(1, false);
  }, [isAuthenticated, user?.id, pollsRefreshToken, fetchNotificationsPage]);

  useEffect(() => {
    if (!isAuthenticated || !user?.id) return;
    const timer = window.setInterval(() => {
      getUnreadNotificationCount()
        .then((res) => setUnreadCount(res.unreadCount))
        .catch(() => {});
    }, 30000);
    return () => window.clearInterval(timer);
  }, [isAuthenticated, user?.id]);

  useEffect(() => {
    setActiveNavState(initialNav);
  }, [initialNav]);

  useEffect(() => {
    if (!initialPublicPollSlug) return;
    const found = publicPolls.find(
      (p) => p.shareSlug === initialPublicPollSlug || p.id === initialPublicPollSlug,
    );
    if (found) {
      setActivePublicPollId(found.id);
    }
  }, [initialPublicPollSlug, publicPolls]);

  const setActiveNav = useCallback(
    (nextNav: DashboardNavId) => {
      if (nextNav !== activeNav && activeNav !== 'profile') {
        previousNavRef.current = activeNav;
      }
      if (nextNav !== 'create-poll') {
        setEditingPoll(null);
      }
      if (nextNav !== 'analytics') {
        setFocusedAnalyticsPollId(null);
      }
      if (nextNav !== 'explore-polls') {
        setActivePublicPollId(null);
      }
      setActiveNavState(nextNav);
      onNavChange?.(nextNav);
    },
    [activeNav, onNavChange],
  );

  useEffect(() => {
    if (!feedbackMessage) return;
    const timer = window.setTimeout(() => {
      setFeedbackMessage(null);
    }, 3000);
    return () => window.clearTimeout(timer);
  }, [feedbackMessage]);

  const recentPolls: RecentPollItem[] = useMemo(
    () => creatorPolls.slice(0, 5).map(mapBackendPollToRecentPoll),
    [creatorPolls],
  );

  const dashboardStats: DashboardStat[] = useMemo(() => {
    const publishedCount = creatorPolls.filter((p) => p.status === 'published').length;
    const draftCount = creatorPolls.filter((p) => p.status === 'draft').length;

    let totalVotesValue = 'N/A';
    let totalVotesGrowth = 'Results unavailable';
    if (isLoadingVotes) {
      totalVotesValue = '...';
      totalVotesGrowth = 'Loading vote totals';
    } else if (votesSummary) {
      if (votesSummary.eligibleCount > 0 && votesSummary.totalVotes === null) {
        totalVotesValue = 'N/A';
        totalVotesGrowth = 'Results unavailable';
      } else if (pollsListIncomplete || votesSummary.failedCount > 0) {
        totalVotesValue = `${(votesSummary.totalVotes ?? 0).toLocaleString()}*`;
        totalVotesGrowth = pollsListIncomplete
          ? 'Partial (first 1,000 polls)'
          : `Partial (${votesSummary.failedCount} unavailable)`;
      } else {
        totalVotesValue = (votesSummary.totalVotes ?? 0).toLocaleString();
        totalVotesGrowth =
          votesSummary.eligibleCount === 0
            ? 'No published polls'
            : `Across ${votesSummary.succeededCount} eligible polls`;
      }
    }

    return [
      {
        id: 'total-polls',
        label: 'Total Polls',
        value: String(totalPollsCount),
        growth: pollsListIncomplete
          ? `Partial (first ${creatorPolls.length.toLocaleString()} loaded)`
          : 'Creator workspace',
        iconKey: 'layers',
      },
      {
        id: 'published-polls',
        label: 'Published Polls',
        value: pollsListIncomplete ? `${publishedCount}*` : String(publishedCount),
        growth: pollsListIncomplete ? 'Partial count' : 'Live links',
        iconKey: 'zap',
      },
      {
        id: 'draft-polls',
        label: 'Draft Polls',
        value: pollsListIncomplete ? `${draftCount}*` : String(draftCount),
        growth: pollsListIncomplete ? 'Partial count' : 'Ready to publish',
        iconKey: 'chart',
      },
      {
        id: 'total-votes',
        label: 'Total Votes',
        value: totalVotesValue,
        growth: totalVotesGrowth,
        iconKey: 'users',
      },
    ];
  }, [creatorPolls, totalPollsCount, pollsListIncomplete, isLoadingVotes, votesSummary]);

  const filteredPolls = useMemo(
    () => filterPollsByQuery(recentPolls, searchQuery),
    [recentPolls, searchQuery],
  );

  const markingAllRef = useRef(false);
  const busyNotifIdsRef = useRef<Set<string>>(new Set());

  const handleMarkAllRead = useCallback(async () => {
    if (markingAllRef.current) return;
    markingAllRef.current = true;
    try {
      await markAllNotificationsRead();
      setNotifications((prev) => prev.map((item) => ({ ...item, isRead: true })));
      setUnreadCount(0);
    } catch {
      setFeedbackMessage('Unable to mark all notifications as read.');
    } finally {
      markingAllRef.current = false;
    }
  }, []);

  const handleSelectNotification = useCallback(
    async (item: BackendNotification) => {
      if (!item.isRead && !busyNotifIdsRef.current.has(item.id)) {
        busyNotifIdsRef.current.add(item.id);
        try {
          await markNotificationRead(item.id);
          setNotifications((prev) =>
            prev.map((n) => (n.id === item.id ? { ...n, isRead: true } : n)),
          );
          setUnreadCount((c) => Math.max(0, c - 1));
        } catch {
          // Ignore mark-read error on navigation
        } finally {
          busyNotifIdsRef.current.delete(item.id);
        }
      }
      if (item.pollSlug) {
        setSelectedExploreSlug(item.pollSlug);
        setActiveNav('explore-polls');
        if (typeof window !== 'undefined') {
          window.history.pushState(
            { route: 'dashboard', nav: 'explore-polls', pollSlug: item.pollSlug },
            '',
            `/p/${encodeURIComponent(item.pollSlug)}`,
          );
        }
      }
    },
    [setActiveNav],
  );

  const handleDeleteNotification = useCallback(async (id: string) => {
    if (busyNotifIdsRef.current.has(id)) return;
    busyNotifIdsRef.current.add(id);
    try {
      await deleteNotification(id);
      setNotifications((prev) => {
        const target = prev.find((n) => n.id === id);
        if (target && !target.isRead) {
          setUnreadCount((c) => Math.max(0, c - 1));
        }
        return prev.filter((n) => n.id !== id);
      });
    } catch {
      setFeedbackMessage('Unable to delete notification.');
    } finally {
      busyNotifIdsRef.current.delete(id);
    }
  }, []);

  const handlePollAction = useCallback(
    async (pollId: string, action: 'results' | 'copy' | 'toggle-status') => {
      const target = creatorPolls.find((p) => p.id === pollId);
      if (!target) return;

      if (action === 'results') {
        setFeedbackMessage(`Open "${target.question}" in My Polls or public link to view live results.`);
        return;
      }

      if (action === 'copy') {
        const shareUrl = `${window.location.origin}/p/${encodeURIComponent(target.slug)}`;
        if (navigator.clipboard?.writeText) {
          navigator.clipboard.writeText(shareUrl).catch(() => {});
        }
        setFeedbackMessage(`Copied share link for "${target.question}"`);
        return;
      }

      if (target.status !== 'draft') {
        setFeedbackMessage('Closing or reopening polls is not supported yet.');
        return;
      }

      try {
        await publishPoll(target.id);
        setFeedbackMessage(`Published "${target.question}"`);
        triggerPollsRefresh();
      } catch (err) {
        setFeedbackMessage(
          err instanceof Error ? err.message : 'Unable to publish poll.',
        );
      }
    },
    [creatorPolls, triggerPollsRefresh],
  );

  const handleToggleBookmark = useCallback((pollId: string) => {
    setBookmarkedIds((prev) => {
      const next = toggleBookmarkId(prev, pollId);
      try {
        window.localStorage.setItem(BOOKMARKS_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // Ignore storage quota issues
      }
      return next;
    });
  }, []);

  const handleOpenPublicPoll = useCallback((poll: PublicPollItem) => {
    setActivePublicPollId(poll.id);
    if (typeof window !== 'undefined') {
      window.history.pushState(
        { route: 'dashboard', nav: 'explore-polls', pollSlug: poll.shareSlug },
        '',
        `/p/${encodeURIComponent(poll.shareSlug)}`,
      );
    }
    window.scrollTo({ top: 0, behavior: 'auto' });
  }, []);

  const handleBackToExplore = useCallback(() => {
    setActivePublicPollId(null);
    onClearPublicPollSlug?.();
    if (typeof window !== 'undefined' && window.location.pathname !== '/explore-polls') {
      window.history.pushState(
        { route: 'dashboard', nav: 'explore-polls' },
        '',
        '/explore-polls',
      );
    }
  }, [onClearPublicPollSlug]);

  const handleSubmitPublicVote = useCallback(
    (pollId: string, optionId: string) => {
      setVotedPollChoices((prev) => {
        if (prev[pollId]) return prev;
        const next = { ...prev, [pollId]: optionId };
        try {
          window.localStorage.setItem(VOTES_STORAGE_KEY, JSON.stringify(next));
        } catch {
          // Ignore storage quota issues
        }
        return next;
      });
      setPublicPolls((prev) =>
        prev.map((item) =>
          item.id === pollId ? applyVoteToPublicPoll(item, optionId) : item,
        ),
      );
      setFeedbackMessage('Your vote has been recorded in real time!');
    },
    [],
  );

  const activePublicPoll = useMemo(
    () => publicPolls.find((p) => p.id === activePublicPollId) ?? null,
    [publicPolls, activePublicPollId],
  );
  const [selectedExploreSlug, setSelectedExploreSlug] = useState<string | null>(null);

  return (
    <DashboardLayout
      activeNav={activeNav}
      onSelectNav={(id) => {
        setActiveNav(id);
      }}
      onCreatePoll={() => {
        setEditingPoll(null);
        setActiveNav('create-poll');
      }}
      onNavigateHome={onNavigateLanding}
      searchQuery={searchQuery}
      onSearchChange={setSearchQuery}
      notifications={notifications}
      unreadCount={unreadCount}
      notificationsLoading={notificationsLoading}
      notificationsError={notificationsError}
      hasMoreNotifications={notifPage < notifTotalPages}
      onRetryNotifications={() => void fetchNotificationsPage(1, false)}
      onLoadMoreNotifications={() => void fetchNotificationsPage(notifPage + 1, true)}
      onMarkAllRead={() => void handleMarkAllRead()}
      onSelectNotification={(item) => void handleSelectNotification(item)}
      onDeleteNotification={(id) => void handleDeleteNotification(id)}
    >
      {feedbackMessage ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 flex items-center justify-between gap-3 rounded-2xl border border-[#FFE1D2] bg-white px-4 py-2.5 text-xs sm:text-sm font-semibold text-[#171717] shadow-[0_8px_20px_-10px_rgba(241,90,36,0.25)]"
        >
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 text-[#F15A24] shrink-0" aria-hidden="true" />
            <span>{feedbackMessage}</span>
          </span>
          <button
            type="button"
            onClick={() => setFeedbackMessage(null)}
            className="text-xs font-semibold text-[#5F5A56] hover:text-[#171717] cursor-pointer"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {activeNav === 'dashboard' ? (
        <>
          {/* Dedicated Mobile Dashboard (<768px) matching mobile reference */}
          <div className="md:hidden space-y-3.5">
            <MobileWelcomeBanner
              onCreatePoll={() => {
                setEditingPoll(null);
                setActiveNav('create-poll');
              }}
              onExplorePolls={() => setActiveNav('explore-polls')}
            />

            <MobileStatsGrid stats={dashboardStats} />

            <MobileRecentPolls
              polls={filteredPolls}
              onViewAll={() => setActiveNav('my-polls')}
              onPollAction={(id, action) => void handlePollAction(id, action)}
            />

            <MobileVoteActivity />
          </div>

          {/* Preserved Tablet & Desktop Dashboard (>=768px) */}
          <div className="hidden md:block space-y-5">
            <WelcomeBanner
              onCreatePoll={() => {
                setEditingPoll(null);
                setActiveNav('create-poll');
              }}
              onExplorePolls={() => setActiveNav('explore-polls')}
            />

            <StatsGrid stats={dashboardStats} />

            <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
              <div className="lg:col-span-7">
                <RecentPolls
                  polls={filteredPolls}
                  searchQuery={searchQuery}
                  onClearSearch={() => setSearchQuery('')}
                  onViewAll={() => setActiveNav('my-polls')}
                  onPollAction={(id, action) => void handlePollAction(id, action)}
                />
              </div>

              <div className="lg:col-span-5">
                <VoteActivity />
              </div>
            </div>
          </div>
        </>
      ) : activeNav === 'my-polls' ? (
        <MyPollsPage
          refreshToken={pollsRefreshToken}
          searchQuery={searchQuery}
          onClearSearch={() => setSearchQuery('')}
          onCreatePoll={() => {
            setEditingPoll(null);
            setActiveNav('create-poll');
          }}
          onOpenAnalytics={(poll) => {
            setFocusedAnalyticsPollId(poll.id);
            setFeedbackMessage(`Opened analytics for "${poll.title}"`);
            setActiveNav('analytics');
          }}
          onEditPoll={(poll) => {
            setEditingPoll(poll);
            setFeedbackMessage(`Editing "${poll.question}" in Create Poll workspace`);
            setActiveNav('create-poll');
          }}
          onPollsChanged={triggerPollsRefresh}
          onNotifyFeedback={setFeedbackMessage}
        />
      ) : activeNav === 'create-poll' ? (
        <CreatePollPage
          editingPoll={editingPoll}
          onPollSaved={() => {
            setEditingPoll(null);
            triggerPollsRefresh();
          }}
          onViewMyPolls={() => setActiveNav('my-polls')}
          onNotifyFeedback={setFeedbackMessage}
        />
      ) : activeNav === 'analytics' ? (
        <AnalyticsPage
          searchQuery={searchQuery}
          onClearSearch={() => setSearchQuery('')}
          onViewAllPolls={() => setActiveNav('my-polls')}
          initialFocusedPollId={focusedAnalyticsPollId}
        />
      ) : activeNav === 'explore-polls' ? (
        initialPublicPollSlug || selectedExploreSlug ? (
          <PublicPollDetailPage
            slug={initialPublicPollSlug ?? selectedExploreSlug}
            onBackToExplore={() => {
              setSelectedExploreSlug(null);
              handleBackToExplore();
            }}
          />
        ) : (
          <ExplorePollsPage
            bookmarkedIds={bookmarkedIds}
            searchQuery={searchQuery}
            onClearSearch={() => setSearchQuery('')}
            onToggleBookmark={handleToggleBookmark}
            onOpenPoll={(poll) => {
              setSelectedExploreSlug(poll.shareSlug);
              handleOpenPublicPoll(poll);
            }}
          />
        )
      ) : activeNav === 'profile' ? (
        <ProfilePage
          onBack={() =>
            setActiveNav(
              previousNavRef.current !== 'profile'
                ? previousNavRef.current
                : 'dashboard',
            )
          }
          onNotifyFeedback={setFeedbackMessage}
        />
      ) : activeNav === 'settings' ? (
        <SettingsPage
          onSignOut={() => {
            logout();
            onNavigateLanding();
          }}
          onNotifyFeedback={setFeedbackMessage}
        />
      ) : null}
    </DashboardLayout>
  );
}
