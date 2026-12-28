import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, AlertTriangle, Loader2, RefreshCw } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { ApiError } from '../../services/apiClient';
import { fetchCreatorAnalytics } from '../../services/analyticsService';
import type {
  AnalyticsChartMetric,
  AnalyticsDateRange,
  AnalyticsPollPerformanceItem,
  AnalyticsSnapshot,
} from '../../types/analytics';
import { filterPollPerformanceByQuery } from '../../utils/analyticsHelpers';
import { AnalyticsHeader } from '../../components/analytics/AnalyticsHeader';
import { AnalyticsStatsGrid } from '../../components/analytics/AnalyticsStatsGrid';
import { EngagementRateChart } from '../../components/analytics/EngagementRateChart';
import { KeyInsightsCard } from '../../components/analytics/KeyInsightsCard';
import { PollAnalyticsDetailDialog } from '../../components/analytics/PollAnalyticsDetailDialog';
import { PollPerformanceCard } from '../../components/analytics/PollPerformanceCard';
import { VotesByStatusChart } from '../../components/analytics/VotesByStatusChart';
import { VotesOverTimeChart } from '../../components/analytics/VotesOverTimeChart';

export interface AnalyticsPageProps {
  searchQuery: string;
  onClearSearch: () => void;
  onViewAllPolls: () => void;
  initialFocusedPollId?: string | null;
}

export function AnalyticsPage({
  searchQuery,
  onClearSearch,
  onViewAllPolls,
  initialFocusedPollId = null,
}: AnalyticsPageProps) {
  const { user, isAuthenticated } = useAuth();
  const [dateRange, setDateRange] = useState<AnalyticsDateRange>('all');
  const [metric, setMetric] = useState<AnalyticsChartMetric>('votes');
  const [snapshot, setSnapshot] = useState<AnalyticsSnapshot | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [selectedPoll, setSelectedPoll] =
    useState<AnalyticsPollPerformanceItem | null>(null);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadAnalytics = useCallback(async () => {
    if (!isAuthenticated || !user?.id) {
      setSnapshot(null);
      setIsLoading(false);
      return;
    }

    setIsLoading(true);
    setLoadError(null);
    try {
      const nextSnapshot = await fetchCreatorAnalytics(dateRange);
      if (!mountedRef.current) return;
      setSnapshot(nextSnapshot);
    } catch (err) {
      if (!mountedRef.current) return;
      setLoadError(
        err instanceof ApiError
          ? err.message
          : 'Unable to load analytics metrics right now.',
      );
    } finally {
      if (mountedRef.current) {
        setIsLoading(false);
      }
    }
  }, [dateRange, isAuthenticated, user?.id]);

  useEffect(() => {
    void loadAnalytics();
  }, [loadAnalytics]);

  useEffect(() => {
    if (!initialFocusedPollId || !snapshot) return;
    const match = snapshot.pollPerformance.find(
      (item) => item.id === initialFocusedPollId,
    );
    if (match) {
      setSelectedPoll(match);
    }
  }, [initialFocusedPollId, snapshot]);

  const filteredPollPerformance = useMemo(
    () =>
      snapshot
        ? filterPollPerformanceByQuery(snapshot.pollPerformance, searchQuery)
        : [],
    [snapshot, searchQuery],
  );

  return (
    <div aria-label="Poll Analytics workspace" className="space-y-4">
      <AnalyticsHeader
        dateRange={dateRange}
        onChangeDateRange={(nextRange) => {
          setDateRange(nextRange);
          setSelectedPoll(null);
        }}
      />

      {isLoading && !snapshot ? (
        <section
          aria-label="Loading analytics"
          className="flex items-center justify-center gap-2.5 rounded-[22px] border border-[#EDE3DC] bg-white px-6 py-16 text-sm font-semibold text-[#5F5A56] shadow-[0_10px_28px_-14px_rgba(23,23,23,0.06)]"
        >
          <Loader2 className="h-5 w-5 animate-spin text-[#F15A24]" aria-hidden="true" />
          <span>Loading creator analytics...</span>
        </section>
      ) : loadError ? (
        <section
          role="alert"
          className="flex flex-col items-center justify-center rounded-[22px] border border-[#FECACA] bg-white px-6 py-12 text-center shadow-[0_10px_28px_-14px_rgba(23,23,23,0.06)]"
        >
          <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-[#FEE2E2] text-[#DC2626]">
            <AlertCircle className="h-5 w-5" aria-hidden="true" />
          </div>
          <h2 className="mt-3 text-base font-bold text-[#171717]">
            Analytics Temporarily Unavailable
          </h2>
          <p className="mt-1 text-sm text-[#5F5A56]">{loadError}</p>
          <button
            type="button"
            onClick={() => void loadAnalytics()}
            className="mt-4 inline-flex items-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F15A24] px-5 py-2 text-xs font-semibold text-white cursor-pointer"
          >
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Retry</span>
          </button>
        </section>
      ) : snapshot ? (
        <div
          className={`space-y-4 transition-opacity duration-150 ${
            isLoading ? 'opacity-75' : 'opacity-100'
          }`}
        >
          {(snapshot.failedResultsCount ?? 0) > 0 || snapshot.pollsListIncomplete ? (
            <div
              role="status"
              className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-2.5 text-xs font-semibold text-[#B45309]"
            >
              <span className="inline-flex items-center gap-2">
                <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>
                  Partial data:{' '}
                  {snapshot.pollsListIncomplete
                    ? `only the first 1,000 polls (${snapshot.totalBackendPolls?.toLocaleString() ?? 'more'} total) were loaded. `
                    : ''}
                  {(snapshot.failedResultsCount ?? 0) > 0
                    ? `Results for ${snapshot.failedResultsCount} eligible ${
                        snapshot.failedResultsCount === 1 ? 'poll' : 'polls'
                      } could not be retrieved and are excluded from vote totals.`
                    : 'Vote and status totals reflect only the loaded polls.'}
                </span>
              </span>
              <button
                type="button"
                onClick={() => void loadAnalytics()}
                className="inline-flex items-center gap-1 font-bold underline cursor-pointer"
              >
                <RefreshCw className="h-3 w-3" aria-hidden="true" />
                <span>Refresh</span>
              </button>
            </div>
          ) : null}

          <AnalyticsStatsGrid stats={snapshot.kpis} />

          {/* Middle row: ~58% Votes Over Time + ~42% Poll Performance */}
          <div className="grid grid-cols-1 lg:grid-cols-[minmax(0,1.42fr)_minmax(0,1fr)] gap-4 items-stretch">
            <VotesOverTimeChart
              data={snapshot.votesOverTime}
              metric={metric}
              onChangeMetric={setMetric}
            />

            <PollPerformanceCard
              items={filteredPollPerformance}
              selectedPollId={selectedPoll?.id ?? null}
              onSelectPoll={setSelectedPoll}
              onViewAll={onViewAllPolls}
              onClearSearch={onClearSearch}
            />
          </div>

          {/* Bottom row: 3 equal-height summary cards */}
          <div className="grid grid-cols-1 lg:grid-cols-3 gap-4 items-stretch">
            <VotesByStatusChart
              totalPollsCount={snapshot.totalPollsCount}
              slices={snapshot.statusDistribution}
            />

            <EngagementRateChart data={snapshot.engagementRateSeries} />

            <KeyInsightsCard insights={snapshot.insights} />
          </div>
        </div>
      ) : null}

      <PollAnalyticsDetailDialog
        poll={selectedPoll}
        onClose={() => setSelectedPoll(null)}
        onOpenMyPolls={() => {
          setSelectedPoll(null);
          onViewAllPolls();
        }}
      />
    </div>
  );
}
