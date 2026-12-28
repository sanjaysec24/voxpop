import type {
  BackendPoll,
  CreatePollApiRequest,
  PollListApiResponse,
  PublishPollApiResponse,
  UpdatePollApiRequest,
} from '../types/poll';
import { apiDelete, apiGet, apiPost, apiPut } from './apiClient';

export interface ListPollsParams {
  page?: number;
  limit?: number;
  status?: 'draft' | 'published' | 'closed';
}

interface CreateOrUpdatePollResponse {
  message: string;
  poll: BackendPoll;
}

export async function createPoll(
  payload: CreatePollApiRequest,
): Promise<BackendPoll> {
  const res = await apiPost<CreateOrUpdatePollResponse>('/api/polls', payload, {
    auth: true,
  });
  return res.poll;
}

export function listPolls(
  params: ListPollsParams = {},
): Promise<PollListApiResponse> {
  const search = new URLSearchParams();
  if (params.page && params.page > 0) {
    search.set('page', String(params.page));
  }
  if (params.limit && params.limit > 0) {
    search.set('limit', String(params.limit));
  }
  if (params.status) {
    search.set('status', params.status);
  }
  const query = search.toString();
  return apiGet<PollListApiResponse>(
    query ? `/api/polls?${query}` : '/api/polls',
    { auth: true },
  );
}

export function getPollById(id: string): Promise<BackendPoll> {
  return apiGet<BackendPoll>(`/api/polls/${encodeURIComponent(id)}`, {
    auth: true,
  });
}

export async function updatePoll(
  id: string,
  payload: UpdatePollApiRequest,
): Promise<BackendPoll> {
  const res = await apiPut<CreateOrUpdatePollResponse>(
    `/api/polls/${encodeURIComponent(id)}`,
    payload,
    { auth: true },
  );
  return res.poll;
}

export function deletePoll(id: string): Promise<{ message: string }> {
  return apiDelete<{ message: string }>(`/api/polls/${encodeURIComponent(id)}`, {
    auth: true,
  });
}

export function publishPoll(id: string): Promise<PublishPollApiResponse> {
  return apiPost<PublishPollApiResponse>(
    `/api/polls/${encodeURIComponent(id)}/publish`,
    undefined,
    { auth: true },
  );
}
