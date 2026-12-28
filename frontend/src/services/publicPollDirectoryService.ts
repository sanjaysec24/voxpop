import type {
  ExploreBadgeVariant,
  ExploreCardTheme,
  ExploreIllustrationKind,
  PublicPollItem,
} from '../types/explore';
import type { BackendPollOption, BackendPollStatus, PollPagination } from '../types/poll';
import { apiGet } from './apiClient';

export interface PublicPollDirectoryItem {
  id: string;
  slug: string;
  question: string;
  description?: string;
  optionsCount: number;
  options: BackendPollOption[];
  status: BackendPollStatus;
  isExpired: boolean;
  allowMultipleSelections: boolean;
  totalVotes: number;
  creatorName: string;
  expiresAt: string | null;
  publishedAt?: string | null;
}

export interface PublicPollDirectoryResponse {
  polls: PublicPollDirectoryItem[];
  pagination: PollPagination;
}

export interface ListPublicPollsParams {
  page?: number;
  limit?: number;
  search?: string;
  status?: 'all' | 'live' | 'ending_soon' | 'closed';
  sort?: 'recent' | 'most_voted' | 'ending_soon';
}

const THEMES: ExploreCardTheme[] = [
  'lavender',
  'peach',
  'light-purple',
  'warm-cream',
  'pastel-blue',
  'lavender-pink',
];

const ILLUSTRATIONS: ExploreIllustrationKind[] = [
  'laptop',
  'calendar',
  'rocket',
  'books',
  'target',
  'grad-cap',
];

function hashString(input: string): number {
  let hash = 0;
  for (let i = 0; i < input.length; i += 1) {
    hash = (hash * 31 + input.charCodeAt(i)) | 0;
  }
  return Math.abs(hash);
}

function formatEndsInLabel(item: PublicPollDirectoryItem): {
  label: string;
  hoursRemaining: number;
  isUrgent: boolean;
} {
  if (item.isExpired || item.status === 'closed') {
    return { label: 'Closed', hoursRemaining: 0, isUrgent: false };
  }
  if (!item.expiresAt) {
    return { label: 'No expiry', hoursRemaining: 9999, isUrgent: false };
  }
  const expiresMs = Date.parse(item.expiresAt);
  if (Number.isNaN(expiresMs)) {
    return { label: 'Live', hoursRemaining: 9999, isUrgent: false };
  }
  const diffMs = expiresMs - Date.now();
  if (diffMs <= 0) {
    return { label: 'Expired', hoursRemaining: 0, isUrgent: true };
  }
  const hours = diffMs / (60 * 60 * 1000);
  if (hours < 1) {
    const mins = Math.max(1, Math.round(diffMs / 60000));
    return { label: `Ends in ${mins}m`, hoursRemaining: hours, isUrgent: true };
  }
  if (hours < 24) {
    return {
      label: `Ends in ${Math.round(hours)}h`,
      hoursRemaining: hours,
      isUrgent: hours <= 6,
    };
  }
  const days = Math.round(hours / 24);
  return {
    label: `Ends in ${days}d`,
    hoursRemaining: hours,
    isUrgent: false,
  };
}

export function listPublicPolls(
  params: ListPublicPollsParams = {},
): Promise<PublicPollDirectoryResponse> {
  const search = new URLSearchParams();
  if (params.page && params.page > 0) {
    search.set('page', String(params.page));
  }
  if (params.limit && params.limit > 0) {
    search.set('limit', String(params.limit));
  }
  if (params.search && params.search.trim()) {
    search.set('search', params.search.trim());
  }
  if (params.status) {
    search.set('status', params.status);
  }
  if (params.sort) {
    search.set('sort', params.sort);
  }
  const qs = search.toString();
  return apiGet<PublicPollDirectoryResponse>(
    qs ? `/api/public/polls?${qs}` : '/api/public/polls',
    { auth: false },
  );
}

export function mapDirectoryItemToPublicPollItem(
  item: PublicPollDirectoryItem,
): PublicPollItem {
  const h = hashString(item.id);
  const { label: endsInLabel, hoursRemaining, isUrgent } = formatEndsInLabel(item);
  const isExpired = item.isExpired || (item.expiresAt ? Date.parse(item.expiresAt) <= Date.now() : false);
  const isClosed = isExpired || item.status === 'closed';

  let badge: ExploreBadgeVariant = 'Live';
  if (isExpired) {
    badge = 'Expired';
  } else if (item.status === 'closed') {
    badge = 'Closed';
  }

  return {
    id: item.id,
    shareSlug: item.slug,
    badge,
    category: 'Community',
    question: item.question,
    description: item.description ?? '',
    creatorName: item.creatorName ? item.creatorName.trim() : '',
    creatorRole: 'Creator',
    votesCount: item.totalVotes,
    optionsCount: item.optionsCount,
    options: item.options.map((opt) => ({
      id: opt.id,
      text: opt.text,
      votes: 0,
    })),
    endsInLabel,
    hoursRemaining,
    isUrgentEnding: isUrgent,
    createdOrderHoursAgo: 0,
    popularityRank: 0,
    illustration: ILLUSTRATIONS[h % ILLUSTRATIONS.length],
    theme: THEMES[h % THEMES.length],
    status: isClosed ? 'Closed' : 'Live',
    filterTags: isClosed ? [] : ['live'],
  };
}
