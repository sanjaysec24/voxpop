import type { RecentPollItem } from '../types/dashboard';
import type {
  BackendPoll,
  BackendPollStatus,
  CreatePollApiRequest,
  CreatePollFormState,
  CreatePollPayload,
  CreatePollSettings,
  ManagedPollStatus,
  PollItem,
  PollThumbnailKind,
} from '../types/poll';
import { slugifyPollQuestion } from '../utils/createPollHelpers';

const DURATION_MS_MAP: Record<Exclude<CreatePollSettings['duration'], 'No Expiry'>, number> = {
  '1 Hour': 1 * 60 * 60 * 1000,
  '6 Hours': 6 * 60 * 60 * 1000,
  '12 Hours': 12 * 60 * 60 * 1000,
  '24 Hours': 24 * 60 * 60 * 1000,
  '3 Days': 3 * 24 * 60 * 60 * 1000,
  '7 Days': 7 * 24 * 60 * 60 * 1000,
};

const THUMBNAILS: PollThumbnailKind[] = ['laptop', 'calendar', 'rocket', 'coffee'];

export function durationToExpiresAtIso(
  duration: CreatePollSettings['duration'],
): string | null {
  if (duration === 'No Expiry') {
    return null;
  }
  const offsetMs = DURATION_MS_MAP[duration] ?? DURATION_MS_MAP['24 Hours'];
  return new Date(Date.now() + offsetMs).toISOString();
}

export function mapBackendStatusToManagedStatus(
  status: BackendPollStatus,
): ManagedPollStatus {
  switch (status) {
    case 'published':
      return 'Live';
    case 'closed':
    case 'deleted':
      return 'Closed';
    case 'draft':
    default:
      return 'Draft';
  }
}

function formatCreatedLabel(isoDate: string, status: BackendPollStatus): string {
  const ts = Date.parse(isoDate);
  if (Number.isNaN(ts)) {
    return status === 'draft' ? 'Draft' : 'Created recently';
  }
  const formatted = new Date(ts).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
  return status === 'draft' ? `Draft • ${formatted}` : `Created ${formatted}`;
}

function pickThumbnail(id: string): PollThumbnailKind {
  let hash = 0;
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) | 0;
  }
  return THUMBNAILS[Math.abs(hash) % THUMBNAILS.length];
}

export function buildCreatePollApiRequest(
  form: CreatePollFormState,
): CreatePollApiRequest {
  const description = (form.description ?? '').trim();
  const options = form.options
    .map((o) => o.text.trim())
    .filter(Boolean)
    .map((text) => ({ text }));

  return {
    question: form.question.trim(),
    ...(description ? { description } : {}),
    options,
    allowMultipleSelections: Boolean(form.settings.allowMultipleSelections),
    expiresAt: durationToExpiresAtIso(form.settings.duration),
  };
}

export function mapBackendPollToPollItem(poll: BackendPoll): PollItem {
  const createdMs = Date.parse(poll.createdAt);
  const hoursAgo = Number.isNaN(createdMs)
    ? 0
    : Math.max(0, Math.round((Date.now() - createdMs) / (60 * 60 * 1000)));
  const optionsCount = Array.isArray(poll.options) ? poll.options.length : 0;

  return {
    id: poll.id,
    title: poll.question,
    description: poll.description,
    optionsCount,
    allowMultipleSelections: poll.allowMultipleSelections,
    backendStatus: poll.status,
    createdAtLabel: formatCreatedLabel(poll.createdAt, poll.status),
    createdOrderHoursAgo: hoursAgo,
    status: mapBackendStatusToManagedStatus(poll.status),
    votesCount: 0,
    votesLabel: `${optionsCount} options`,
    engagementRate: null,
    thumbnail: pickThumbnail(poll.id),
    topic: poll.question.toLowerCase(),
    shareSlug: poll.slug,
  };
}

export function mapBackendPollToRecentPoll(poll: BackendPoll): RecentPollItem {
  const optionsCount = Array.isArray(poll.options) ? poll.options.length : 0;
  return {
    id: poll.id,
    title: poll.question,
    createdAtLabel: formatCreatedLabel(poll.createdAt, poll.status),
    status: mapBackendStatusToManagedStatus(poll.status),
    votesCount: 0,
    votesLabel: `${optionsCount} options`,
    thumbnail: pickThumbnail(poll.id),
    topic: poll.question.toLowerCase(),
  };
}

export function buildCreatePollSubmission(
  form: CreatePollFormState,
  status: 'Live' | 'Draft',
  origin: string,
): { payload: CreatePollPayload; pollItem: PollItem } {
  const slug = slugifyPollQuestion(form.question);
  const suffix = Math.random().toString(36).slice(2, 6);
  const id = `poll-${slug.slice(0, 18)}-${suffix}`;
  const shareSlug = `${slug}-${suffix}`;
  const cleanOrigin = origin.replace(/\/+$/, '');
  const shareUrl = `${cleanOrigin}/p/${shareSlug}`;
  const cleanOptions = form.options
    .map((o) => o.text.trim())
    .filter(Boolean);

  const payload: CreatePollPayload = {
    id,
    question: form.question.trim(),
    options: cleanOptions,
    settings: { ...form.settings },
    status,
    shareUrl,
    createdAtIso: new Date().toISOString(),
  };

  const pollItem: PollItem = {
    id,
    title: payload.question,
    createdAtLabel: status === 'Draft' ? 'Drafted just now' : 'Created just now',
    createdOrderHoursAgo: 0,
    status,
    votesCount: 0,
    votesLabel: `${cleanOptions.length} options`,
    engagementRate: null,
    thumbnail: 'laptop',
    topic: payload.question.toLowerCase(),
    shareSlug,
  };

  return { payload, pollItem };
}
