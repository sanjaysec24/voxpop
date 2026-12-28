import type {
  PublicPollDetails,
  PublicPollResults,
  SubmitVoteResponse,
} from '../types/poll';
import { apiGet, apiPost } from './apiClient';

export function getPublicPoll(slug: string): Promise<PublicPollDetails> {
  return apiGet<PublicPollDetails>(
    `/api/public/polls/${encodeURIComponent(slug.trim())}`,
    { auth: false },
  );
}

export function submitPublicVote(
  slug: string,
  optionIds: string[],
): Promise<SubmitVoteResponse> {
  return apiPost<SubmitVoteResponse>(
    `/api/public/polls/${encodeURIComponent(slug.trim())}/vote`,
    { optionIds },
    { auth: false },
  );
}

export function getPublicPollResults(
  slug: string,
): Promise<PublicPollResults> {
  return apiGet<PublicPollResults>(
    `/api/public/polls/${encodeURIComponent(slug.trim())}/results`,
    { auth: false },
  );
}
