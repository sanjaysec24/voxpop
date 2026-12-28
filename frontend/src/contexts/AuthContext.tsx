import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import {
  login as authLogin,
  logout as authLogout,
  restoreAuthState,
  signup as authSignup,
} from '../services/authService';
import type { AuthResponseData, AuthUser } from '../types/auth';

export interface AuthContextValue {
  user: AuthUser | null;
  accessToken: string | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  signup: (
    name: string,
    email: string,
    password: string,
  ) => Promise<AuthResponseData>;
  login: (email: string, password: string) => Promise<AuthResponseData>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [accessToken, setAccessToken] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);

  useEffect(() => {
    const restored = restoreAuthState();
    setUser(restored.user);
    setAccessToken(restored.accessToken);
    setIsLoading(false);
  }, []);

  const logout = useCallback(() => {
    authLogout();
    setUser(null);
    setAccessToken(null);
  }, []);

  useEffect(() => {
    const handleUnauthorized = () => {
      logout();
    };
    window.addEventListener('voxpop:unauthorized', handleUnauthorized);
    return () => {
      window.removeEventListener('voxpop:unauthorized', handleUnauthorized);
    };
  }, [logout]);

  const signup = useCallback(
    async (name: string, email: string, password: string) => {
      const data = await authSignup(name, email, password);
      setUser(data.user);
      setAccessToken(data.accessToken);
      return data;
    },
    [],
  );

  const login = useCallback(async (email: string, password: string) => {
    const data = await authLogin(email, password);
    setUser(data.user);
    setAccessToken(data.accessToken);
    return data;
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      accessToken,
      isAuthenticated: Boolean(user && accessToken),
      isLoading,
      signup,
      login,
      logout,
    }),
    [user, accessToken, isLoading, signup, login, logout],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return ctx;
}
