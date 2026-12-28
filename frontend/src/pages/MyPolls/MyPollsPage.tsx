import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, ChevronLeft, ChevronRight, Loader2, RefreshCw } from 'lucide-react';
import { ApiError } from '../../services/apiClient';
import {
  deletePoll,
  getPollById,
  listPolls,
  publishPoll,
} from '../../services/pollApiService';
import { mapBackendPollToPollItem } from '../../services/pollService';
import type {
  BackendPoll,
  PollFilterTabId,
  PollItem,
  PollPagination,
  PollSortOption,
  PollViewMode,
} from '../../types/poll';
import {
  buildPollShareUrl,
  computePollFilterCounts,
  filterAndSortPolls,
} from '../../utils/pollsHelpers';
import { MyPollsHeader } from '../../components/polls/MyPollsHeader';
import { PollFilterTabs } from '../../components/polls/PollFilterTabs';
import { PollToolbar } from '../../components/polls/PollToolbar';
import { PollList } from '../../components/polls/PollList';
import { PollGrid } from '../../components/polls/PollGrid';
import type { PollMoreAction } from '../../components/polls/PollActionMenu';
import {
  DeletePollDialog,
  SharePollDialog,
} from '../../components/polls/SharePollDialog';

export interface MyPollsPageProps {
  refreshToken: number;
  searchQuery: string;
  onClearSearch: () => void;
  onCreatePoll: () => void;
  onOpenAnalytics: (poll: PollItem) => void;
  onEditPoll: (poll: BackendPoll) => void;
  onPollsChanged: () => void;
  onNotifyFeedback: (message: string) => void;
}

function mapFilterToBackendStatus(
  filter: PollFilterTabId,
): 'draft' | 'published' | 'closed' | undefined {
  switch (filter) {
    case 'live':
    case 'active':
      return 'published';
    case 'closed':
      return 'closed';
    case 'drafts':
      return 'draft';
    default:
      return undefined;
  }
}

export function MyPollsPage({
  refreshToken,
  searchQuery,
  onClearSearch,
  onCreatePoll,
  onOpenAnalytics,
  onEditPoll,
  onPollsChanged,
  onNotifyFeedback,
}: MyPollsPageProps) {
  const [polls, setPolls] = useState<PollItem[]>([]);
  const [pagination, setPagination] = useState<PollPagination>({
    page: 1,
    limit: 10,
    total: 0,
    totalPages: 0,
  });
  const [page, setPage] = useState(1);
  const [activeFilter, setActiveFilter] = useState<PollFilterTabId>('all');
  const [sortBy, setSortBy] = useState<PollSortOption>('recent');
  const [viewMode, setViewMode] = useState<PollViewMode>('list');
  const [showAllInList, setShowAllInList] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionLoadingId, setActionLoadingId] = useState<string | null>(null);
  const [shareTarget, setShareTarget] = useState<PollItem | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<PollItem | null>(null);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const fetchCreatorPolls = useCallback(async () => {
    setIsLoading(true);
    setLoadError(null);
    try {
      const res = await listPolls({
        page,
        limit: 10,
        status: mapFilterToBackendStatus(activeFilter),
      });
      if (!mountedRef.current) return;
      setPolls(res.polls.map(mapBackendPollToPollItem));
      setPagination(res.pagination);
    } catch (err) {
      if (!mountedRef.current) return;
      setLoadError(
        err instanceof ApiError
          ? err.message
          : 'Unable to load your polls. Please try again.',
      );
    } finally {
      if (mountedRef.current) {
        setIsLoading(false);
      }
    }
  }, [page, activeFilter]);

  useEffect(() => {
    void fetchCreatorPolls();
  }, [fetchCreatorPolls, refreshToken]);

  const counts = useMemo(() => computePollFilterCounts(polls), [polls]);

  const filteredPolls = useMemo(
    () =>
      filterAndSortPolls(polls, {
        filter: activeFilter,
        sort: sortBy,
        searchQuery,
      }),
    [polls, activeFilter, sortBy, searchQuery],
  );

  const handleMoreAction = async (poll: PollItem, action: PollMoreAction) => {
    if (actionLoadingId) return;

    if (action === 'edit') {
      if (poll.status !== 'Draft') {
        onNotifyFeedback('Only draft polls can be edited.');
        return;
      }
      setActionLoadingId(poll.id);
      try {
        const fullPoll = await getPollById(poll.id);
        if (!mountedRef.current) return;
        onEditPoll(fullPoll);
      } catch (err) {
        if (!mountedRef.current) return;
        onNotifyFeedback(
          err instanceof ApiError ? err.message : 'Unable to load poll for editing.',
        );
      } finally {
        if (mountedRef.current) {
          setActionLoadingId(null);
        }
      }
      return;
    }

    if (action === 'copy') {
      const origin =
        typeof window !== 'undefined'
          ? window.location.origin
          : 'http://localhost:3000';
      const url = buildPollShareUrl(origin, poll);
      if (navigator.clipboard?.writeText) {
        navigator.clipboard.writeText(url).catch(() => {});
      }
      onNotifyFeedback(`Copied share link for "${poll.title}"`);
      return;
    }

    if (action === 'results') {
      onOpenAnalytics(poll);
      return;
    }

    if (action === 'toggle-status') {
      if (poll.status !== 'Draft') {
        onNotifyFeedback('Closing or reopening polls is not supported yet.');
        return;
      }
      setActionLoadingId(poll.id);
      try {
        await publishPoll(poll.id);
        if (!mountedRef.current) return;
        onNotifyFeedback(`Published "${poll.title}"`);
        onPollsChanged();
        await fetchCreatorPolls();
      } catch (err) {
        if (!mountedRef.current) return;
        onNotifyFeedback(
          err instanceof ApiError ? err.message : 'Unable to publish poll.',
        );
      } finally {
        if (mountedRef.current) {
          setActionLoadingId(null);
        }
      }
      return;
    }

    setDeleteTarget(poll);
  };

  const handleConfirmDelete = async (pollId: string) => {
    const title = deleteTarget?.title;
    setActionLoadingId(pollId);
    try {
      await deletePoll(pollId);
      if (!mountedRef.current) return;
      setDeleteTarget(null);
      if (title) {
        onNotifyFeedback(`Deleted "${title}"`);
      }
      onPollsChanged();
      await fetchCreatorPolls();
    } catch (err) {
      if (!mountedRef.current) return;
      setDeleteTarget(null);
      onNotifyFeedback(
        err instanceof ApiError ? err.message : 'Unable to delete poll.',
      );
    } finally {
      if (mountedRef.current) {
        setActionLoadingId(null);
      }
    }
  };

  const handleResetFilters = () => {
    setActiveFilter('all');
    setPage(1);
    setSortBy('recent');
    setShowAllInList(false);
    onClearSearch();
  };

  return (
    <section
      aria-label="My Polls workspace"
      className="rounded-[24px] border border-[#EDE3DC] bg-white px-5 py-5 sm:px-8 sm:py-7 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)]"
    >
      <MyPollsHeader onCreatePoll={onCreatePoll} />

      <div className="mt-5">
        <PollFilterTabs
          activeFilter={activeFilter}
          counts={counts}
          onSelectFilter={(nextFilter) => {
            setActiveFilter(nextFilter);
            setPage(1);
            setShowAllInList(false);
          }}
        />
      </div>

      <div className="my-5 border-t border-[#EDE3DC]" role="separator" />

      <PollToolbar
        sortBy={sortBy}
        onChangeSort={setSortBy}
        viewMode={viewMode}
        onChangeViewMode={setViewMode}
      />

      <div className="mt-5">
        {isLoading ? (
          <div className="flex items-center justify-center gap-2.5 py-16 text-sm font-semibold text-[#5F5A56]">
            <Loader2 className="h-5 w-5 animate-spin text-[#F15A24]" aria-hidden="true" />
            <span>Loading your polls...</span>
          </div>
        ) : loadError ? (
          <div
            role="alert"
            className="flex flex-col items-center justify-center rounded-2xl border border-[#FECACA] bg-[#FEF2F2]/60 px-6 py-12 text-center"
          >
            <AlertCircle className="h-6 w-6 text-[#DC2626]" aria-hidden="true" />
            <p className="mt-2 text-sm font-bold text-[#171717]">{loadError}</p>
            <button
              type="button"
              onClick={() => void fetchCreatorPolls()}
              className="mt-4 inline-flex items-center gap-1.5 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F15A24] px-5 py-2 text-xs font-semibold text-white cursor-pointer"
            >
              <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Retry</span>
            </button>
          </div>
        ) : viewMode === 'list' ? (
          <PollList
            polls={filteredPolls}
            totalMatchingCount={filteredPolls.length}
            showingAll={showAllInList || true}
            onToggleShowAll={() => setShowAllInList((prev) => !prev)}
            onResetFilters={handleResetFilters}
            onShare={setShareTarget}
            onAnalytics={onOpenAnalytics}
            onMoreAction={(poll, action) => void handleMoreAction(poll, action)}
          />
        ) : (
          <PollGrid
            polls={filteredPolls}
            onResetFilters={handleResetFilters}
            onShare={setShareTarget}
            onAnalytics={onOpenAnalytics}
            onMoreAction={(poll, action) => void handleMoreAction(poll, action)}
          />
        )}
      </div>

      {pagination.totalPages > 1 && !isLoading && !loadError ? (
        <div className="mt-6 flex items-center justify-between border-t border-[#EDE3DC] pt-4 text-xs font-semibold text-[#5F5A56]">
          <span>
            Page {pagination.page} of {pagination.totalPages} ({pagination.total} total)
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="inline-flex items-center gap-1 rounded-full border border-[#EDE3DC] bg-white px-3.5 py-1.5 text-xs font-semibold text-[#171717] hover:bg-[#FAF7F2] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
            >
              <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Previous</span>
            </button>
            <button
              type="button"
              disabled={page >= pagination.totalPages}
              onClick={() => setPage((p) => Math.min(pagination.totalPages, p + 1))}
              className="inline-flex items-center gap-1 rounded-full border border-[#EDE3DC] bg-white px-3.5 py-1.5 text-xs font-semibold text-[#171717] hover:bg-[#FAF7F2] disabled:opacity-45 disabled:cursor-not-allowed cursor-pointer"
            >
              <span>Next</span>
              <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>
      ) : null}

      <SharePollDialog poll={shareTarget} onClose={() => setShareTarget(null)} />

      <DeletePollDialog
        poll={deleteTarget}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={(pollId) => void handleConfirmDelete(pollId)}
      />
    </section>
  );
}
