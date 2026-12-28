import type { AuthResponseData, AuthUser, StoredAuthState } from '../types/auth';
import {
  apiPost,
  clearAccessToken,
  getAccessToken,
  setAccessToken,
} from './apiClient';

export const AUTH_USER_STORAGE_KEY = 'voxpop_auth_user';

function isValidAuthUser(value: unknown): value is AuthUser {
  if (!value || typeof value !== 'object') {
    return false;
  }
  const candidate = value as Record<string, unknown>;
  return (
    typeof candidate.id === 'string' &&
    candidate.id.trim().length > 0 &&
    typeof candidate.name === 'string' &&
    candidate.name.trim().length > 0 &&
    typeof candidate.email === 'string' &&
    candidate.email.trim().length > 0
  );
}

function isJwtExpired(token: string): boolean {
  try {
    const parts = token.split('.');
    if (parts.length !== 3) return true;
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=');
    const payload = JSON.parse(atob(padded)) as { exp?: unknown };
    if (typeof payload.exp !== 'number') return false;
    return Date.now() >= payload.exp * 1000;
  } catch {
    return true;
  }
}

function setStoredUser(user: AuthUser): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(AUTH_USER_STORAGE_KEY, JSON.stringify(user));
  } catch {
    // Ignore storage quota errors
  }
}

function clearStoredUser(): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.removeItem(AUTH_USER_STORAGE_KEY);
  } catch {
    // Ignore storage access errors
  }
}

export function getCurrentUser(): AuthUser | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = window.localStorage.getItem(AUTH_USER_STORAGE_KEY);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (!isValidAuthUser(parsed)) {
      clearStoredUser();
      return null;
    }
    return parsed;
  } catch {
    clearStoredUser();
    return null;
  }
}

export function restoreAuthState(): StoredAuthState {
  const token = getAccessToken();
  const user = getCurrentUser();

  if (!token || !user || isJwtExpired(token)) {
    clearAccessToken();
    clearStoredUser();
    return { user: null, accessToken: null };
  }

  return { user, accessToken: token };
}

export async function signup(
  name: string,
  email: string,
  password: string,
): Promise<AuthResponseData> {
  const data = await apiPost<AuthResponseData>(
    '/api/auth/signup',
    { name, email, password },
    { auth: false },
  );
  setAccessToken(data.accessToken);
  setStoredUser(data.user);
  return data;
}

export async function login(
  email: string,
  password: string,
): Promise<AuthResponseData> {
  const data = await apiPost<AuthResponseData>(
    '/api/auth/login',
    { email, password },
    { auth: false },
  );
  setAccessToken(data.accessToken);
  setStoredUser(data.user);
  return data;
}

export function logout(): void {
  clearAccessToken();
  clearStoredUser();
}
