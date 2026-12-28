import { useEffect, useState, type FormEvent } from 'react';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import { AlertCircle, ArrowRight, Eye, EyeOff, Loader2, X } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { ApiError } from '../../services/apiClient';
import { VoxPopLogo } from '../brand/VoxPopLogo';
import type { AuthIntent } from '../../utils/landingNavigation';

export interface AuthRouteModalProps {
  intent: AuthIntent;
  onClose: () => void;
  onOpenDashboard?: () => void;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

export function AuthRouteModal({
  intent,
  onClose,
  onOpenDashboard,
}: AuthRouteModalProps) {
  const prefersReducedMotion = useReducedMotion();
  const { login, signup } = useAuth();

  const [mode, setMode] = useState<'login' | 'signup'>('login');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (!intent) return;
    setMode(intent);
    setErrorMessage(null);
    setPassword('');
    setConfirmPassword('');
    setShowPassword(false);
  }, [intent]);

  useEffect(() => {
    if (!intent) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !isSubmitting) onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [intent, isSubmitting, onClose]);

  const handleSwitchMode = (nextMode: 'login' | 'signup') => {
    if (isSubmitting) return;
    setMode(nextMode);
    setErrorMessage(null);
    setPassword('');
    setConfirmPassword('');
  };

  const validateForm = (): string | null => {
    const trimmedEmail = email.trim().toLowerCase();
    if (mode === 'signup') {
      const trimmedName = name.trim();
      if (trimmedName.length < 2 || trimmedName.length > 60) {
        return 'Name must be between 2 and 60 characters.';
      }
    }
    if (!trimmedEmail || !EMAIL_PATTERN.test(trimmedEmail)) {
      return 'Please enter a valid email address.';
    }
    if (mode === 'signup') {
      if (password.length < 8) {
        return 'Password must be at least 8 characters long.';
      }
      if (utf8ByteLength(password) > 72) {
        return 'Password must not exceed 72 bytes.';
      }
      if (password !== confirmPassword) {
        return 'Passwords do not match.';
      }
    } else if (!password) {
      return 'Please enter your password.';
    }
    return null;
  };

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (isSubmitting) return;

    const validationError = validateForm();
    if (validationError) {
      setErrorMessage(validationError);
      return;
    }

    setErrorMessage(null);
    setIsSubmitting(true);

    try {
      const normalizedEmail = email.trim().toLowerCase();
      if (mode === 'signup') {
        await signup(name.trim(), normalizedEmail, password);
      } else {
        await login(normalizedEmail, password);
      }
      setPassword('');
      setConfirmPassword('');
      onClose();
      onOpenDashboard?.();
    } catch (error) {
      if (error instanceof ApiError) {
        setErrorMessage(error.message);
      } else if (error instanceof Error) {
        setErrorMessage(error.message);
      } else {
        setErrorMessage('Unable to complete authentication. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  const isSignup = mode === 'signup';

  return (
    <AnimatePresence>
      {intent ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="auth-route-modal-title"
        >
          <motion.div
            initial={prefersReducedMotion ? false : { opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={prefersReducedMotion ? undefined : { opacity: 0 }}
            onClick={() => {
              if (!isSubmitting) onClose();
            }}
            className="fixed inset-0 bg-[#171717]/25 backdrop-blur-xs"
            aria-hidden="true"
          />

          <motion.div
            initial={prefersReducedMotion ? false : { opacity: 0, scale: 0.96, y: 8 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={prefersReducedMotion ? undefined : { opacity: 0, scale: 0.96, y: 8 }}
            transition={{ duration: 0.22, ease: [0.16, 1, 0.3, 1] }}
            className="relative z-10 w-full max-w-md rounded-3xl border border-[#EDE3DC] bg-white p-6 shadow-[0_24px_48px_-12px_rgba(23,23,23,0.18)]"
          >
            <div className="flex items-center justify-between">
              <VoxPopLogo variant="compact" size="sm" showRays={false} />
              <button
                type="button"
                onClick={onClose}
                disabled={isSubmitting}
                aria-label="Close dialog"
                className="flex h-10 w-10 items-center justify-center rounded-xl border border-[#EDE3DC] bg-[#FAF7F2] text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F15A24] transition-colors cursor-pointer disabled:opacity-50"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-5">
              <p className="text-xs font-semibold text-[#F15A24]">
                {isSignup ? 'Creator Registration' : 'Creator Sign In'}
              </p>
              <h2
                id="auth-route-modal-title"
                className="mt-1 text-xl font-extrabold text-[#171717] tracking-[-0.02em]"
              >
                {isSignup ? 'Create your VOXPOP account' : 'Welcome back to VOXPOP'}
              </h2>
              <p className="mt-1.5 text-sm leading-relaxed text-[#5F5A56]">
                {isSignup
                  ? 'Sign up to create polls, share live links, and track audience votes.'
                  : 'Log in to manage your polls and view live results.'}
              </p>
            </div>

            {errorMessage ? (
              <div
                role="alert"
                className="mt-4 flex items-start gap-2.5 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-3.5 py-2.5 text-xs font-semibold text-[#B91C1C]"
              >
                <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
                <span>{errorMessage}</span>
              </div>
            ) : null}

            <form onSubmit={handleSubmit} noValidate className="mt-5 space-y-3.5">
              {isSignup ? (
                <div>
                  <label
                    htmlFor="auth-name"
                    className="block text-xs font-bold text-[#171717] mb-1.5"
                  >
                    Full Name
                  </label>
                  <input
                    id="auth-name"
                    type="text"
                    autoComplete="name"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    disabled={isSubmitting}
                    placeholder="Test Creator"
                    className="w-full rounded-2xl border border-[#EDE3DC] bg-[#FAF7F2] px-3.5 py-2.5 text-sm text-[#171717] placeholder:text-[#9CA3AF] focus:border-[#F15A24] focus:bg-white focus:outline-none disabled:opacity-60"
                  />
                </div>
              ) : null}

              <div>
                <label
                  htmlFor="auth-email"
                  className="block text-xs font-bold text-[#171717] mb-1.5"
                >
                  Email Address
                </label>
                <input
                  id="auth-email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  disabled={isSubmitting}
                  placeholder="creator@example.com"
                  className="w-full rounded-2xl border border-[#EDE3DC] bg-[#FAF7F2] px-3.5 py-2.5 text-sm text-[#171717] placeholder:text-[#9CA3AF] focus:border-[#F15A24] focus:bg-white focus:outline-none disabled:opacity-60"
                />
              </div>

              <div>
                <label
                  htmlFor="auth-password"
                  className="block text-xs font-bold text-[#171717] mb-1.5"
                >
                  Password
                </label>
                <div className="relative">
                  <input
                    id="auth-password"
                    type={showPassword ? 'text' : 'password'}
                    autoComplete={isSignup ? 'new-password' : 'current-password'}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    disabled={isSubmitting}
                    placeholder={isSignup ? 'At least 8 characters' : 'Enter your password'}
                    className="w-full rounded-2xl border border-[#EDE3DC] bg-[#FAF7F2] px-3.5 py-2.5 pr-10 text-sm text-[#171717] placeholder:text-[#9CA3AF] focus:border-[#F15A24] focus:bg-white focus:outline-none disabled:opacity-60"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((prev) => !prev)}
                    aria-label={showPassword ? 'Hide password' : 'Show password'}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-[#5F5A56] hover:text-[#171717] cursor-pointer"
                  >
                    {showPassword ? (
                      <EyeOff className="h-4 w-4" aria-hidden="true" />
                    ) : (
                      <Eye className="h-4 w-4" aria-hidden="true" />
                    )}
                  </button>
                </div>
              </div>

              {isSignup ? (
                <div>
                  <label
                    htmlFor="auth-confirm-password"
                    className="block text-xs font-bold text-[#171717] mb-1.5"
                  >
                    Confirm Password
                  </label>
                  <input
                    id="auth-confirm-password"
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="new-password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    disabled={isSubmitting}
                    placeholder="Re-enter your password"
                    className="w-full rounded-2xl border border-[#EDE3DC] bg-[#FAF7F2] px-3.5 py-2.5 text-sm text-[#171717] placeholder:text-[#9CA3AF] focus:border-[#F15A24] focus:bg-white focus:outline-none disabled:opacity-60"
                  />
                </div>
              ) : null}

              <div className="pt-2 flex flex-wrap items-center justify-end gap-2.5">
                <button
                  type="button"
                  onClick={onClose}
                  disabled={isSubmitting}
                  className="inline-flex min-h-[44px] items-center justify-center rounded-full border border-[#EDE3DC] bg-white px-4 text-sm font-semibold text-[#171717] hover:bg-[#FAF7F2] transition-colors cursor-pointer disabled:opacity-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={isSubmitting}
                  className="inline-flex min-h-[44px] items-center justify-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F15A24] px-6 text-sm font-semibold text-white cursor-pointer shadow-[0_8px_18px_-6px_rgba(241,90,36,0.45)] transition-all hover:brightness-105 disabled:opacity-70"
                >
                  {isSubmitting ? (
                    <>
                      <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                      <span>{isSignup ? 'Creating Account...' : 'Signing In...'}</span>
                    </>
                  ) : (
                    <>
                      <span>{isSignup ? 'Create Account' : 'Log In'}</span>
                      <ArrowRight className="h-4 w-4" aria-hidden="true" />
                    </>
                  )}
                </button>
              </div>
            </form>

            <div className="mt-5 border-t border-[#EDE3DC] pt-4 text-center text-xs text-[#5F5A56]">
              {isSignup ? (
                <>
                  Already have an account?{' '}
                  <button
                    type="button"
                    onClick={() => handleSwitchMode('login')}
                    disabled={isSubmitting}
                    className="font-bold text-[#F15A24] hover:underline cursor-pointer"
                  >
                    Log in
                  </button>
                </>
              ) : (
                <>
                  Don&apos;t have an account?{' '}
                  <button
                    type="button"
                    onClick={() => handleSwitchMode('signup')}
                    disabled={isSubmitting}
                    className="font-bold text-[#F15A24] hover:underline cursor-pointer"
                  >
                    Sign up free
                  </button>
                </>
              )}
            </div>
          </motion.div>
        </div>
      ) : null}
    </AnimatePresence>
  );
}
