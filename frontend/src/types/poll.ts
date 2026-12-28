export type ManagedPollStatus = 'Live' | 'Active' | 'Closed' | 'Draft';

export type BackendPollStatus = 'draft' | 'published' | 'closed' | 'deleted';

export interface BackendPollOption {
  id: string;
  text: string;
}

export interface BackendPoll {
  id: string;
  ownerId: string;
  question: string;
  description?: string;
  options: BackendPollOption[];
  slug: string;
  status: BackendPollStatus;
  allowMultipleSelections: boolean;
  expiresAt: string | null;
  createdAt: string;
  updatedAt: string;
  publishedAt: string | null;
}

export interface CreatePollOptionInput {
  text: string;
}

export interface CreatePollApiRequest {
  question: string;
  description?: string;
  options: CreatePollOptionInput[];
  allowMultipleSelections: boolean;
  expiresAt: string | null;
}

export type UpdatePollApiRequest = CreatePollApiRequest;

export interface PollPagination {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

export interface PollListApiResponse {
  polls: BackendPoll[];
  pagination: PollPagination;
}

export interface PublishPollApiResponse {
  message: string;
  slug: string;
  publicUrl: string;
}

export interface PublicPollDetails {
  slug: string;
  question: string;
  description?: string;
  options: BackendPollOption[];
  allowMultipleSelections: boolean;
  status: 'published' | 'closed';
  isExpired: boolean;
  expiresAt: string | null;
  publishedAt?: string | null;
}

export interface SubmitVoteRequest {
  optionIds: string[];
}

export interface SubmitVoteResponse {
  message: string;
}

export interface PublicPollOptionResult {
  id: string;
  text: string;
  votes: number;
  percentage: number;
}

export interface PublicPollResults {
  pollId: string;
  question: string;
  status: BackendPollStatus;
  totalVotes: number;
  options: PublicPollOptionResult[];
}

export interface WSVoteUpdateData {
  pollId: string;
  optionCounts: Record<string, number>;
  totalVotes: number;
  timestamp: string;
}

export type WSConnectionStatus =
  | 'connecting'
  | 'connected'
  | 'reconnecting'
  | 'disconnected';

export type PollFilterTabId = 'all' | 'live' | 'active' | 'closed' | 'drafts';

export type PollSortOption = 'recent' | 'oldest' | 'votes' | 'engagement';

export type PollViewMode = 'list' | 'grid';

export type PollThumbnailKind = 'laptop' | 'calendar' | 'rocket' | 'coffee';

export interface PollItem {
  id: string;
  title: string;
  description?: string;
  optionsCount?: number;
  allowMultipleSelections?: boolean;
  backendStatus?: BackendPollStatus;
  createdAtLabel: string;
  createdOrderHoursAgo: number;
  status: ManagedPollStatus;
  votesCount: number;
  votesLabel: string;
  engagementRate: number | null;
  thumbnail: PollThumbnailKind;
  topic: string;
  shareSlug: string;
}

export interface PollFilterCountMap {
  all: number;
  live: number;
  active: number;
  closed: number;
  drafts: number;
}

export type PollDurationOption =
  | '1 Hour'
  | '6 Hours'
  | '12 Hours'
  | '24 Hours'
  | '3 Days'
  | '7 Days';

export type PollResultVisibility =
  | 'Real-time (Live)'
  | 'After Voting'
  | 'After Poll Ends';

export type PollShareAudience =
  | 'Anyone with the link'
  | 'Logged-in users only';

export interface CreatePollOption {
  id: string;
  text: string;
}

export interface CreatePollSettings {
  duration: PollDurationOption | 'No Expiry';
  resultVisibility: PollResultVisibility;
  shareAudience: PollShareAudience;
  allowMultipleSelections?: boolean;
}

export interface CreatePollFormState {
  question: string;
  description?: string;
  options: CreatePollOption[];
  settings: CreatePollSettings;
}

export interface CreatePollValidationErrors {
  question?: string;
  options?: string;
  optionIdsWithError?: string[];
}

export interface CreatePollPayload {
  id: string;
  question: string;
  options: string[];
  settings: CreatePollSettings;
  status: 'Live' | 'Draft';
  shareUrl: string;
  createdAtIso: string;
}
