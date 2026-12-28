import { ANALYTICS_SNAPSHOTS_BY_RANGE } from '../data/analyticsData';
import type {
  AnalyticsDateRange,
  AnalyticsInsightItem,
  AnalyticsPollPerformanceItem,
  AnalyticsSnapshot,
  AnalyticsStatusSlice,
} from '../types/analytics';
import type { BackendPoll, PollThumbnailKind, PublicPollResults } from '../types/poll';
import { listPolls } from './pollApiService';
import { mapBackendStatusToManagedStatus } from './pollService';
import { getPublicPollResults } from './publicPollApiService';

const MAX_POLL_PAGES = 20;
const RESULTS_FETCH_CONCURRENCY = 4;
const THUMBNAILS: PollThumbnailKind[] = ['laptop', 'calendar', 'rocket', 'coffee'];

export interface TotalVotesSummary {
  totalVotes: number | null;
  eligibleCount: number;
  succeededCount: number;
  failedCount: number;
}

function pickThumbnail(id: string): PollThumbnailKind {
  let hash = 0;
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) | 0;
  }
  return THUMBNAILS[Math.abs(hash) % THUMBNAILS.length];
}

function getCutoffMs(dateRange: AnalyticsDateRange): number | null {
  const now = Date.now();
  switch (dateRange) {
    case '24h':
      return now - 24 * 60 * 60 * 1000;
    case '7d':
      return now - 7 * 24 * 60 * 60 * 1000;
    case '30d':
      return now - 30 * 24 * 60 * 60 * 1000;
    case '90d':
      return now - 90 * 24 * 60 * 60 * 1000;
    case 'all':
    default:
      return null;
  }
}

export interface CreatorPollsFetchResult {
  polls: BackendPoll[];
  pollsListIncomplete: boolean;
  totalBackendPolls: number;
}

export async function fetchAllCreatorPolls(): Promise<CreatorPollsFetchResult> {
  const allPolls: BackendPoll[] = [];
  let page = 1;
  let totalPages = 1;
  let totalBackendPolls = 0;

  while (page <= totalPages && page <= MAX_POLL_PAGES) {
    const res = await listPolls({ page, limit: 50 });
    allPolls.push(...res.polls);
    totalPages = Math.max(1, res.pagination.totalPages);
    totalBackendPolls = res.pagination.total;
    page += 1;
  }

  return {
    polls: allPolls,
    pollsListIncomplete: totalPages > MAX_POLL_PAGES,
    totalBackendPolls,
  };
}

async function fetchResultsMap(
  polls: BackendPoll[],
): Promise<{
  resultsBySlug: Map<string, PublicPollResults>;
  failedSlugs: Set<string>;
}> {
  const uniqueSlugs = Array.from(
    new Set(
      polls
        .filter((p) => p.status === 'published' || p.status === 'closed')
        .map((p) => p.slug)
        .filter(Boolean),
    ),
  );

  const resultsBySlug = new Map<string, PublicPollResults>();
  const failedSlugs = new Set<string>();

  if (uniqueSlugs.length === 0) {
    return { resultsBySlug, failedSlugs };
  }

  let cursor = 0;
  const workerCount = Math.min(RESULTS_FETCH_CONCURRENCY, uniqueSlugs.length);

  const workers = Array.from({ length: workerCount }, async () => {
    while (cursor < uniqueSlugs.length) {
      const idx = cursor;
      cursor += 1;
      const slug = uniqueSlugs[idx];
      try {
        const res = await getPublicPollResults(slug);
        resultsBySlug.set(slug, res);
      } catch {
        failedSlugs.add(slug);
      }
    }
  });

  await Promise.all(workers);
  return { resultsBySlug, failedSlugs };
}

export async function fetchEligiblePollsTotalVotes(
  polls: BackendPoll[],
): Promise<TotalVotesSummary> {
  const eligible = polls.filter(
    (p) => p.status === 'published' || p.status === 'closed',
  );
  if (eligible.length === 0) {
    return {
      totalVotes: 0,
      eligibleCount: 0,
      succeededCount: 0,
      failedCount: 0,
    };
  }

  const { resultsBySlug, failedSlugs } = await fetchResultsMap(eligible);
  let totalVotes = 0;
  let succeededCount = 0;

  for (const poll of eligible) {
    const res = resultsBySlug.get(poll.slug);
    if (res) {
      totalVotes += res.totalVotes;
      succeededCount += 1;
    }
  }

  return {
    totalVotes: succeededCount > 0 ? totalVotes : null,
    eligibleCount: eligible.length,
    succeededCount,
    failedCount: failedSlugs.size,
  };
}

export async function fetchCreatorAnalytics(
  dateRange: AnalyticsDateRange,
): Promise<AnalyticsSnapshot> {
  const {
    polls: allPolls,
    pollsListIncomplete,
    totalBackendPolls,
  } = await fetchAllCreatorPolls();
  const cutoffMs = getCutoffMs(dateRange);

  const filteredPolls =
    cutoffMs === null
      ? allPolls
      : allPolls.filter((poll) => {
          const createdMs = Date.parse(poll.createdAt);
          return Number.isNaN(createdMs) || createdMs >= cutoffMs;
        });

  const eligiblePolls = filteredPolls.filter(
    (p) => p.status === 'published' || p.status === 'closed',
  );
  const { resultsBySlug, failedSlugs } = await fetchResultsMap(eligiblePolls);

  let totalVotes = 0;
  let succeededResultsCount = 0;

  const pollPerformance: AnalyticsPollPerformanceItem[] = filteredPolls.map((poll) => {
    const uiStatus = mapBackendStatusToManagedStatus(poll.status);
    const isEligible = poll.status === 'published' || poll.status === 'closed';
    const result = isEligible ? resultsBySlug.get(poll.slug) : undefined;
    const isUnavailable = isEligible && !result;

    let votesCount = 0;
    let votesLabel = 'Draft (no votes)';
    let optionBreakdown = poll.options.map((opt) => ({
      id: opt.id,
      label: opt.text,
      votes: 0,
      percentage: 0,
    }));

    if (isEligible) {
      if (result) {
        votesCount = result.totalVotes;
        votesLabel = `${result.totalVotes.toLocaleString()} ${
          result.totalVotes === 1 ? 'vote' : 'votes'
        }`;
        succeededResultsCount += 1;
        totalVotes += result.totalVotes;
        optionBreakdown = result.options.map((opt) => ({
          id: opt.id,
          label: opt.text,
          votes: opt.votes,
          percentage: opt.percentage,
        }));
      } else {
        votesLabel = 'Results unavailable';
      }
    }

    const item: AnalyticsPollPerformanceItem = {
      id: poll.id,
      question: poll.question,
      votesCount,
      votesLabel,
      engagementRate: null,
      resultsUnavailable: isUnavailable,
      thumbnail: pickThumbnail(poll.id),
      status: uiStatus,
      optionBreakdown,
    };

    return item;
  });

  pollPerformance.sort((a, b) => b.votesCount - a.votesCount);
  const highestPoll =
    pollPerformance.find((p) => !p.resultsUnavailable && p.status !== 'Draft') ?? null;

  const totalPollsCount = filteredPolls.length;
  const publishedCount = filteredPolls.filter((p) => p.status === 'published').length;
  const draftCount = filteredPolls.filter((p) => p.status === 'draft').length;
  const closedCount = filteredPolls.filter((p) => p.status === 'closed').length;

  const isPartial = failedSlugs.size > 0 || pollsListIncomplete;

  const totalVotesDisplay =
    eligiblePolls.length === 0
      ? pollsListIncomplete
        ? '0*'
        : '0'
      : succeededResultsCount === 0
        ? 'N/A'
        : isPartial
          ? `${totalVotes.toLocaleString()}*`
          : totalVotes.toLocaleString();

  const avgVotesDisplay =
    eligiblePolls.length === 0
      ? '0'
      : succeededResultsCount === 0
        ? 'N/A'
        : `${(Math.round((totalVotes / succeededResultsCount) * 10) / 10).toString()}${
            pollsListIncomplete ? '*' : ''
          }`;

  const totalPollsDisplay = pollsListIncomplete
    ? dateRange === 'all'
      ? totalBackendPolls.toLocaleString()
      : `${totalPollsCount.toLocaleString()}+`
    : totalPollsCount.toLocaleString();

  const statusDistribution: AnalyticsStatusSlice[] = [
    {
      id: 'live',
      label: 'Published',
      count: publishedCount,
      percentage:
        totalPollsCount > 0 ? Math.round((publishedCount / totalPollsCount) * 100) : 0,
      color: '#F15A24',
    },
    {
      id: 'closed',
      label: 'Closed',
      count: closedCount,
      percentage:
        totalPollsCount > 0 ? Math.round((closedCount / totalPollsCount) * 100) : 0,
      color: '#171717',
    },
    {
      id: 'drafts',
      label: 'Drafts',
      count: draftCount,
      percentage:
        totalPollsCount > 0 ? Math.round((draftCount / totalPollsCount) * 100) : 0,
      color: '#FFB685',
    },
  ];

  const insights: AnalyticsInsightItem[] = [];
  if (totalPollsCount === 0) {
    insights.push({
      id: 'no-polls',
      kind: 'highlight',
      text: 'No polls created in this range yet. Create a poll to start collecting votes.',
    });
  } else {
    if (highestPoll && highestPoll.votesCount > 0) {
      insights.push({
        id: 'top-poll',
        kind: 'highlight',
        text: `Top poll: "${highestPoll.question}" with ${highestPoll.votesCount.toLocaleString()} votes.`,
      });
      const topOption = [...highestPoll.optionBreakdown].sort(
        (a, b) => b.votes - a.votes,
      )[0];
      if (topOption && topOption.votes > 0) {
        insights.push({
          id: 'top-option',
          kind: 'highlight',
          text: `Leading option in top poll: "${topOption.label}" (${topOption.percentage}%).`,
        });
      }
    } else {
      insights.push({
        id: 'no-votes',
        kind: 'highlight',
        text: 'No votes recorded across your eligible polls yet.',
      });
    }

    insights.push({
      id: 'draft-summary',
      kind: 'highlight',
      text: `${publishedCount} published, ${draftCount} draft, ${closedCount} closed polls in this view.`,
    });
  }

  return {
    dateRange,
    kpis: [
      {
        id: 'total-votes',
        label: 'Total Votes',
        value: totalVotesDisplay,
        growth: pollsListIncomplete
          ? 'Partial (poll list truncated)'
          : failedSlugs.size > 0
            ? `Partial (${failedSlugs.size} unavailable)`
            : `${succeededResultsCount} eligible polls`,
        iconKey: 'users',
      },
      {
        id: 'total-polls',
        label: 'Total Polls',
        value: totalPollsDisplay,
        growth: pollsListIncomplete
          ? `Partial (first ${allPolls.length.toLocaleString()} loaded)`
          : `${publishedCount} published • ${draftCount} drafts`,
        iconKey: 'layers',
      },
      {
        id: 'live-polls',
        label: 'Published Polls',
        value: pollsListIncomplete
          ? `${publishedCount.toLocaleString()}*`
          : publishedCount.toLocaleString(),
        growth: pollsListIncomplete ? 'Partial count' : `${closedCount} closed`,
        iconKey: 'zap',
      },
      {
        id: 'avg-engagement',
        label: 'Avg Votes / Poll',
        value: avgVotesDisplay,
        growth: pollsListIncomplete ? 'Partial • Engagement: N/A' : 'Engagement: N/A',
        iconKey: 'chart',
      },
    ],
    votesOverTime: [],
    pollPerformance,
    totalPollsCount,
    statusDistribution,
    engagementRateSeries: [],
    insights,
    failedResultsCount: failedSlugs.size,
    eligiblePollsCount: eligiblePolls.length,
    pollsListIncomplete,
    totalBackendPolls,
  };
}

export function getAnalyticsSnapshot(
  dateRange: AnalyticsDateRange,
): AnalyticsSnapshot {
  return {
    ...ANALYTICS_SNAPSHOTS_BY_RANGE[dateRange],
    failedResultsCount: 0,
    eligiblePollsCount: 0,
  };
}
