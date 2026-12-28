import type {
  ApiErrorCode,
  ApiRequestOptions,
  HealthResponse,
} from '../types/api';
import {
  clearAccessToken,
  getAccessToken,
  setAccessToken,
} from './tokenStorage';

export { clearAccessToken, getAccessToken, setAccessToken };

const DEFAULT_API_BASE_URL = 'http://localhost:8080';
const DEFAULT_WS_BASE_URL = 'ws://localhost:8080';

function trimTrailingSlashes(value: string): string {
  return value.replace(/\/+$/, '');
}

/**
 * Returns the configured HTTP API base URL from VITE_API_BASE_URL.
 */
export function getApiBaseUrl(): string {
  const raw = import.meta.env.VITE_API_BASE_URL;
  if (typeof raw === 'string' && raw.trim().length > 0) {
    return trimTrailingSlashes(raw.trim());
  }
  if (import.meta.env.PROD && typeof window !== 'undefined') {
    return trimTrailingSlashes(window.location.origin);
  }
  return DEFAULT_API_BASE_URL;
}

/**
 * Returns the configured WebSocket base URL from VITE_WS_BASE_URL.
 */
export function getWsBaseUrl(): string {
  const raw = import.meta.env.VITE_WS_BASE_URL;
  if (typeof raw === 'string' && raw.trim().length > 0) {
    return trimTrailingSlashes(raw.trim());
  }
  if (import.meta.env.PROD && typeof window !== 'undefined') {
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    return `${proto}//${window.location.host}`;
  }
  return DEFAULT_WS_BASE_URL;
}

/**
 * Builds the public WebSocket URL for a poll slug without attaching any JWT.
 */
export function buildPollWebSocketUrl(slug: string): string {
  const encodedSlug = encodeURIComponent(slug.trim());
  return `${getWsBaseUrl()}/ws/polls/${encodedSlug}`;
}

export function mapStatusToErrorCode(status: number): ApiErrorCode {
  switch (status) {
    case 400:
      return 'BAD_REQUEST';
    case 401:
      return 'UNAUTHORIZED';
    case 403:
      return 'FORBIDDEN';
    case 404:
      return 'NOT_FOUND';
    case 409:
      return 'CONFLICT';
    case 429:
      return 'RATE_LIMITED';
    default:
      return status >= 500 ? 'SERVER_ERROR' : 'BAD_REQUEST';
  }
}

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: ApiErrorCode;

  constructor(status: number, code: ApiErrorCode, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }

  get isUnauthorized(): boolean {
    return this.status === 401;
  }

  get isForbidden(): boolean {
    return this.status === 403;
  }

  get isNotFound(): boolean {
    return this.status === 404;
  }

  get isConflict(): boolean {
    return this.status === 409;
  }

  get isRateLimited(): boolean {
    return this.status === 429;
  }
}

function defaultMessageForStatus(status: number): string {
  switch (status) {
    case 400:
      return 'The request was invalid.';
    case 401:
      return 'Authentication is required or has expired.';
    case 403:
      return 'You do not have permission to perform this action.';
    case 404:
      return 'The requested resource was not found.';
    case 409:
      return 'The request conflicts with the current state.';
    case 429:
      return 'Too many requests. Please try again shortly.';
    default:
      return status >= 500
        ? 'A server error occurred. Please try again later.'
        : 'Request failed.';
  }
}

function buildRequestUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) {
    return path;
  }
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;
  return `${getApiBaseUrl()}${normalizedPath}`;
}

/**
 * Centralized fetch wrapper for VOXPOP backend REST endpoints.
 * Always sends credentials: 'include' for anonymous voter cookie support.
 */
export async function apiRequest<T>(
  path: string,
  options: ApiRequestOptions = {},
): Promise<T> {
  const { method = 'GET', body, headers = {}, auth = false, signal } = options;

  const requestHeaders: Record<string, string> = {
    Accept: 'application/json',
    ...headers,
  };

  if (auth) {
    const token = getAccessToken();
    if (!token) {
      throw new ApiError(
        401,
        'UNAUTHORIZED',
        'Authentication is required to perform this action.',
      );
    }
    requestHeaders.Authorization = `Bearer ${token}`;
  }

  let serializedBody: string | undefined;
  if (body !== undefined) {
    requestHeaders['Content-Type'] = 'application/json';
    serializedBody = JSON.stringify(body);
  }

  let response: Response;
  try {
    response = await fetch(buildRequestUrl(path), {
      method,
      headers: requestHeaders,
      body: serializedBody,
      credentials: 'include',
      signal,
    });
  } catch {
    throw new ApiError(
      0,
      'NETWORK_ERROR',
      'Unable to reach the VOXPOP server. Please check your network connection.',
    );
  }

  let rawText = '';
  try {
    rawText = await response.text();
  } catch {
    throw new ApiError(
      response.status || 0,
      'INVALID_RESPONSE',
      'Failed to read server response.',
    );
  }

  let parsed: Record<string, unknown> | null = null;
  if (rawText.trim().length > 0) {
    try {
      const json: unknown = JSON.parse(rawText);
      if (json !== null && typeof json === 'object' && !Array.isArray(json)) {
        parsed = json as Record<string, unknown>;
      }
    } catch {
      if (!response.ok) {
        throw new ApiError(
          response.status,
          mapStatusToErrorCode(response.status),
          defaultMessageForStatus(response.status),
        );
      }
      throw new ApiError(
        response.status,
        'INVALID_RESPONSE',
        'Received an invalid JSON response from the server.',
      );
    }
  }

  if (!response.ok || (parsed && parsed.success === false)) {
    const status = response.ok ? 400 : response.status;
    if (auth && status === 401 && typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('voxpop:unauthorized'));
    }
    const message =
      parsed && typeof parsed.message === 'string' && parsed.message.trim()
        ? parsed.message
        : defaultMessageForStatus(status);
    throw new ApiError(status, mapStatusToErrorCode(status), message);
  }

  if (parsed && 'data' in parsed && parsed.data !== undefined) {
    return parsed.data as T;
  }

  return parsed as T;
}

export function apiGet<T>(
  path: string,
  options: Omit<ApiRequestOptions, 'method' | 'body'> = {},
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'GET' });
}

export function apiPost<T>(
  path: string,
  body?: unknown,
  options: Omit<ApiRequestOptions, 'method' | 'body'> = {},
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'POST', body });
}

export function apiPut<T>(
  path: string,
  body?: unknown,
  options: Omit<ApiRequestOptions, 'method' | 'body'> = {},
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PUT', body });
}

export function apiPatch<T>(
  path: string,
  body?: unknown,
  options: Omit<ApiRequestOptions, 'method' | 'body'> = {},
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PATCH', body });
}

export function apiDelete<T>(
  path: string,
  options: Omit<ApiRequestOptions, 'method' | 'body'> = {},
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'DELETE' });
}

export function checkApiHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return apiGet<HealthResponse>('/health', { auth: false, signal });
}
