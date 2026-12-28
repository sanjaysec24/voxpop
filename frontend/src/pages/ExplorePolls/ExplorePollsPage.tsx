import { useCallback, useEffect, useRef, useState } from 'react';
import { AlertCircle, ChevronLeft, ChevronRight, RefreshCw, Search, X } from 'lucide-react';
import { ApiError } from '../../services/apiClient';
import {
  listPublicPolls,
  mapDirectoryItemToPublicPollItem,
  type ListPublicPollsParams,
} from '../../services/publicPollDirectoryService';
import type {
  ExploreCategory,
  ExploreFilterChipId,
  ExploreSortOption,
  PublicPollItem,
} from '../../types/explore';
import type { PollPagination } from '../../types/poll';
import { ExploreHero } from '../../components/explore/ExploreHero';
import { PollFilterBar } from '../../components/explore/PollFilterBar';
import { PollGrid } from '../../components/explore/PollGrid';

const EXPLORE_REFRESH_INTERVAL_MS = 15000;

export interface ExplorePollsPageProps {
  bookmarkedIds: string[];
  searchQuery: string;
  onSearchChange?: (value: string) => void;
  onClearSearch: () => void;
  onToggleBookmark: (pollId: string) => void;
  onOpenPoll: (poll: PublicPollItem) => void;
}

function mapChipAndSortToQuery(
  chip: ExploreFilterChipId,
  sortBy: ExploreSortOption,
): { status: ListPublicPollsParams['status']; sort: ListPublicPollsParams['sort'] } {
  let status: ListPublicPollsParams['status'] = 'all';
  if (chip === 'live') {
    status = 'live';
  } else if (chip === 'ending-soon') {
    status = 'ending_soon';
  }

  let sort: ListPublicPollsParams['sort'] = 'recent';
  if (chip === 'most-voted' || sortBy === 'most-votes' || sortBy === 'popular') {
    sort = 'most_voted';
  } else if (chip === 'ending-soon' || sortBy === 'ending-soon') {
    sort = 'ending_soon';
  }

  return { status, sort };
}

export function ExplorePollsPage({
  bookmarkedIds,
  searchQuery,
  onSearchChange,
  onClearSearch,
  onToggleBookmark,
  onOpenPoll,
}: ExplorePollsPageProps) {
  const [activeChip, setActiveChip] = useState<ExploreFilterChipId>('live');
  const [category, setCategory] = useState<ExploreCategory>('All Categories');
  const [sortBy, setSortBy] = useState<ExploreSortOption>('recent');
  const [page, setPage] = useState(1);
  const [debouncedSearch, setDebouncedSearch] = useState(searchQuery);

  const [polls, setPolls] = useState<PublicPollItem[]>([]);
  const [pagination, setPagination] = useState<PollPagination>({
    page: 1,
    limit: 12,
    total: 0,
    totalPages: 0,
  });
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const mountedRef = useRef(true);
  const requestIdRef = useRef(0);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedSearch((prev) => {
        if (prev !== searchQuery) {
          setPage(1);
        }
        return searchQuery;
      });
    }, 350);
    return () => window.clearTimeout(timer);
  }, [searchQuery]);

  const fetchPolls = useCallback(
    async (silent = false) => {
      const requestId = ++requestIdRef.current;
      if (!silent) {
        setIsLoading(true);
        setLoadError(null);
      }

      const { status, sort } = mapChipAndSortToQuery(activeChip, sortBy);
      try {
        const res = await listPublicPolls({
          page,
          limit: 12,
          search: debouncedSearch,
          status,
          sort,
        });
        if (!mountedRef.current || requestId !== requestIdRef.current) return;
        setPolls(res.polls.map(mapDirectoryItemToPublicPollItem));
        setPagination(res.pagination);
        if (silent) {
          setLoadError(null);
        }
      } catch (err) {
        if (!mountedRef.current || requestId !== requestIdRef.current || silent) return;
        setLoadError(
          err instanceof ApiError
            ? err.message
            : 'Unable to load public polls right now.',
        );
      } finally {
        if (mountedRef.current && requestId === requestIdRef.current && !silent) {
          setIsLoading(false);
        }
      }
    },
    [activeChip, sortBy, page, debouncedSearch],
  );

  useEffect(() => {
    void fetchPolls(false);
  }, [fetchPolls]);

  useEffect(() => {
    const timer = window.setInterval(() => {
      void fetchPolls(true);
    }, EXPLORE_REFRESH_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [fetchPolls]);

  const handleResetFilters = () => {
    setActiveChip('live');
    setCategory('All Categories');
    setSortBy('recent');
    setPage(1);
    setDebouncedSearch('');
    onClearSearch();
  };

  const handleSubmitPublicSearch = (e: React.FormEvent) => {
    e.preventDefault();
    setPage(1);
    setDebouncedSearch(searchQuery);
  };

  return (
    <div aria-label="Explore Public Polls workspace" className="space-y-4">
      <ExploreHero />

      {onSearchChange ? (
        <form onSubmit={handleSubmitPublicSearch} className="relative w-full max-w-xl">
          <label htmlFor="public-explore-search" className="sr-only">
            Search by poll question, creator name, slug, or public link
          </label>
          <Search
            className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 h-4 w-4 text-[#5F5A56]"
            aria-hidden="true"
          />
          <input
            id="public-explore-search"
            type="search"
            value={searchQuery}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder="Search by poll question, creator name, slug, or /p/ link..."
            className="h-11 w-full rounded-xl border border-[#EDE3DC] bg-white pl-10 pr-10 text-xs sm:text-sm font-medium text-[#171717] placeholder:text-[#9CA3AF] shadow-[0_2px_8px_-4px_rgba(23,23,23,0.06)] transition-colors focus:border-[#F15A24]/60 focus:outline-none focus:ring-2 focus:ring-[#FFE1D2]"
          />
          {searchQuery ? (
            <button
              type="button"
              onClick={() => {
                onClearSearch();
                setDebouncedSearch('');
                setPage(1);
              }}
              aria-label="Clear search"
              className="absolute right-2.5 top-1/2 -translate-y-1/2 flex h-7 w-7 items-center justify-center rounded-md text-[#9CA3AF] hover:bg-[#FAF7F2] hover:text-[#171717] cursor-pointer"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : null}
        </form>
      ) : null}

      <PollFilterBar
        activeChip={activeChip}
        onSelectChip={(nextChip) => {
          setActiveChip(nextChip);
          setPage(1);
        }}
        category={category}
        onChangeCategory={setCategory}
        sortBy={sortBy}
        onChangeSort={(nextSort) => {
          setSortBy(nextSort);
          setPage(1);
        }}
      />

      {isLoading ? (
        <div
          aria-label="Loading public polls"
          className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4 sm:gap-5"
        >
          {Array.from({ length: 6 }).map((_, idx) => (
            <div
              key={idx}
              className="h-[268px] animate-pulse rounded-[22px] border border-[#EDE3DC] bg-white/80"
            />
          ))}
        </div>
      ) : loadError ? (
        <section
          role="alert"
          className="flex flex-col items-center justify-center rounded-[22px] border border-[#FECACA] bg-white px-6 py-14 text-center shadow-[0_10px_28px_-14px_rgba(23,23,23,0.06)]"
        >
          <AlertCircle className="h-7 w-7 text-[#DC2626]" aria-hidden="true" />
          <h2 className="mt-3 text-base font-bold text-[#171717]">
            Unable to Load Public Polls
          </h2>
          <p className="mt-1 text-sm text-[#5F5A56]">{loadError}</p>
          <button
            type="button"
            onClick={() => void fetchPolls(false)}
            className="mt-4 inline-flex items-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F04400] px-5 py-2 text-xs font-bold text-white cursor-pointer"
          >
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Retry</span>
          </button>
        </section>
      ) : (
        <>
          <PollGrid
            polls={polls}
            bookmarkedIds={bookmarkedIds}
            onToggleBookmark={onToggleBookmark}
            onOpenPoll={onOpenPoll}
            onResetFilters={handleResetFilters}
          />

          {pagination.totalPages > 1 ? (
            <div className="flex items-center justify-between rounded-2xl border border-[#EDE3DC] bg-white px-4 py-3 text-xs font-semibold text-[#5F5A56]">
              <span>
                Page {pagination.page} of {pagination.totalPages} ({pagination.total} polls)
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
        </>
      )}
    </div>
  );
}
