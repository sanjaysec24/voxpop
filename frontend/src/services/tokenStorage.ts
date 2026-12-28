export const ACCESS_TOKEN_STORAGE_KEY = 'voxpop_access_token';

/**
 * Retrieves the stored creator JWT access token, or null if unavailable.
 */
export function getAccessToken(): string | null {
  if (typeof window === 'undefined') {
    return null;
  }
  try {
    const token = window.localStorage.getItem(ACCESS_TOKEN_STORAGE_KEY);
    return token && token.trim().length > 0 ? token : null;
  } catch {
    return null;
  }
}

/**
 * Persists the creator JWT access token in browser storage.
 */
export function setAccessToken(token: string): void {
  if (typeof window === 'undefined') {
    return;
  }
  const trimmed = token.trim();
  if (!trimmed) {
    return;
  }
  try {
    window.localStorage.setItem(ACCESS_TOKEN_STORAGE_KEY, trimmed);
  } catch {
    // Ignore storage quota errors
  }
}

/**
 * Removes the stored creator JWT access token.
 */
export function clearAccessToken(): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.localStorage.removeItem(ACCESS_TOKEN_STORAGE_KEY);
  } catch {
    // Ignore storage access errors
  }
}
