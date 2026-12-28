import { useCallback, useEffect, useState } from 'react';
import { AnimatePresence, MotionConfig } from 'framer-motion';
import { useAuth } from './contexts/AuthContext';
import { VoxPopLogo } from './components/brand/VoxPopLogo';
import { SplashScreen } from './pages/SplashScreen/SplashScreen';
import { LandingPage } from './pages/Landing/LandingPage';
import { DashboardPage } from './pages/Dashboard/DashboardPage';
import { ExplorePollsPage } from './pages/ExplorePolls/ExplorePollsPage';
import { PublicPollDetailPage } from './pages/PublicPoll/PublicPollDetailPage';
import {
  resolveDashboardInitialNav,
  resolveInitialAppRoute,
  resolvePublicPollSlugFromLocation,
  shouldAutostartFromSearch,
  type AppRoute,
  type AuthIntent,
} from './utils/landingNavigation';
import type { DashboardNavId } from './types/dashboard';

const INITIAL_SPLASH_DURATION_MS = 1650;

export default function App() {
  const { isAuthenticated, isLoading } = useAuth();

  const [appRoute, setAppRoute] = useState<AppRoute>(() =>
    typeof window !== 'undefined'
      ? resolveInitialAppRoute(window.location.pathname, window.location.search)
      : 'landing',
  );

  const [dashboardNav, setDashboardNav] = useState<DashboardNavId>(() =>
    typeof window !== 'undefined'
      ? resolveDashboardInitialNav(window.location.pathname, window.location.search)
      : 'dashboard',
  );

  const [initialPublicPollSlug, setInitialPublicPollSlug] = useState<string | null>(() =>
    typeof window !== 'undefined'
      ? resolvePublicPollSlugFromLocation(window.location.pathname, window.location.search)
      : null,
  );

  const [redirectAuthIntent, setRedirectAuthIntent] = useState<AuthIntent>(null);

  const [splashComplete, setSplashComplete] = useState<boolean>(() => {
    if (typeof window === 'undefined') return false;
    const route = resolveInitialAppRoute(window.location.pathname, window.location.search);
    return route === 'dashboard' || shouldAutostartFromSearch(window.location.search);
  });
  const [publicExploreSearch, setPublicExploreSearch] = useState('');

  const isPublicPollRoute = Boolean(initialPublicPollSlug);
  const isPublicExploreRoute =
    appRoute === 'dashboard' && dashboardNav === 'explore-polls';

  // Protect creator workspace routes while keeping public poll URLs (/p/:slug, /poll/:slug, ?poll=:slug) and /explore-polls accessible.
  useEffect(() => {
    if (isLoading) return;
    if (appRoute === 'dashboard' && !isPublicPollRoute && !isPublicExploreRoute && !isAuthenticated) {
      setAppRoute('landing');
      setRedirectAuthIntent('login');
      setSplashComplete(true);
      if (typeof window !== 'undefined' && window.location.pathname !== '/') {
        window.history.replaceState({ route: 'landing' }, '', '/');
      }
    }
  }, [appRoute, isAuthenticated, isLoading, isPublicPollRoute, isPublicExploreRoute]);

  useEffect(() => {
    const handlePopState = () => {
      const nextRoute = resolveInitialAppRoute(
        window.location.pathname,
        window.location.search,
      );
      setAppRoute(nextRoute);
      if (nextRoute === 'dashboard') {
        setDashboardNav(
          resolveDashboardInitialNav(window.location.pathname, window.location.search),
        );
        setInitialPublicPollSlug(
          resolvePublicPollSlugFromLocation(
            window.location.pathname,
            window.location.search,
          ),
        );
      }
      setSplashComplete(true);
    };
    window.addEventListener('popstate', handlePopState);
    return () => window.removeEventListener('popstate', handlePopState);
  }, []);

  const handleSplashComplete = useCallback(() => {
    setSplashComplete(true);
  }, []);

  const navigateToRoute = useCallback((nextRoute: AppRoute) => {
    setAppRoute(nextRoute);
    setSplashComplete(true);
    const targetPath = nextRoute === 'dashboard' ? '/dashboard' : '/';
    if (nextRoute === 'dashboard') {
      setDashboardNav('dashboard');
      setInitialPublicPollSlug(null);
    }
    if (window.location.pathname !== targetPath || window.location.search) {
      window.history.pushState({ route: nextRoute }, '', targetPath);
    }
    window.scrollTo({ top: 0, behavior: 'auto' });
  }, []);

  const handleDashboardNavChange = useCallback((nav: DashboardNavId) => {
    setDashboardNav(nav);
    const routeMap: Partial<Record<DashboardNavId, string>> = {
      dashboard: '/dashboard',
      'my-polls': '/my-polls',
      'create-poll': '/create-poll',
      analytics: '/analytics',
      'explore-polls': '/explore-polls',
      profile: '/profile',
      settings: '/settings',
    };
    const nextPath = routeMap[nav];
    if (nextPath && window.location.pathname !== nextPath) {
      window.history.pushState({ route: 'dashboard', nav }, '', nextPath);
    }
  }, []);

  const activeDataView = !splashComplete ? 'splash' : appRoute;
  const isStandalonePublicPoll =
    appRoute === 'dashboard' && isPublicPollRoute && !isAuthenticated;
  const isStandalonePublicExplore =
    appRoute === 'dashboard' && isPublicExploreRoute && !isPublicPollRoute && !isAuthenticated;
  const canRenderDashboard =
    appRoute === 'dashboard' && !isStandalonePublicPoll && !isStandalonePublicExplore && (isPublicPollRoute || isAuthenticated);

  return (
    <MotionConfig reducedMotion="user">
      <div className="min-h-dvh w-full bg-[#FAF0E7]" data-app-view={activeDataView}>
        <AnimatePresence mode="wait">
          {!splashComplete || (appRoute === 'dashboard' && !isPublicPollRoute && !isPublicExploreRoute && isLoading) ? (
            <SplashScreen
              key="voxpop-splash"
              durationMs={INITIAL_SPLASH_DURATION_MS}
              loadingMessage="Loading..."
              onComplete={handleSplashComplete}
            />
          ) : isStandalonePublicPoll ? (
            <div key="voxpop-public-poll" className="min-h-dvh w-full bg-[#FAF0E7]">
              <header className="sticky top-0 z-30 flex h-[72px] w-full items-center justify-between bg-[#FAF0E7]/90 backdrop-blur-md px-4 sm:px-8 border-b border-[#EDE3DC]/70">
                <button
                  type="button"
                  onClick={() => navigateToRoute('landing')}
                  className="inline-flex items-center cursor-pointer"
                  aria-label="VOXPOP Home"
                >
                  <VoxPopLogo variant="primary" size="md" showRays={false} />
                </button>
                <button
                  type="button"
                  onClick={() => navigateToRoute('landing')}
                  className="inline-flex min-h-[38px] items-center rounded-full border border-[#EDE3DC] bg-white px-4 text-xs sm:text-sm font-semibold text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F15A24] transition-colors cursor-pointer"
                >
                  Create Your Own Poll
                </button>
              </header>
              <main className="mx-auto w-full max-w-[1100px] px-4 py-6 sm:px-6 sm:py-8">
                <PublicPollDetailPage
                  slug={initialPublicPollSlug}
                  onBackToExplore={() => {
                    setInitialPublicPollSlug(null);
                    setDashboardNav('explore-polls');
                    if (typeof window !== 'undefined') {
                      window.history.pushState({ route: 'dashboard', nav: 'explore-polls' }, '', '/explore-polls');
                    }
                  }}
                />
              </main>
            </div>
          ) : isStandalonePublicExplore ? (
            <div key="voxpop-public-explore" className="min-h-dvh w-full bg-[#FAF0E7]">
              <header className="sticky top-0 z-30 flex h-[72px] w-full items-center justify-between bg-[#FAF0E7]/90 backdrop-blur-md px-4 sm:px-8 border-b border-[#EDE3DC]/70">
                <button
                  type="button"
                  onClick={() => navigateToRoute('landing')}
                  className="inline-flex items-center cursor-pointer"
                  aria-label="VOXPOP Home"
                >
                  <VoxPopLogo variant="primary" size="md" showRays={false} />
                </button>
                <button
                  type="button"
                  onClick={() => navigateToRoute('landing')}
                  className="inline-flex min-h-[38px] items-center rounded-full border border-[#EDE3DC] bg-white px-4 text-xs sm:text-sm font-semibold text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F15A24] transition-colors cursor-pointer"
                >
                  Create Your Own Poll
                </button>
              </header>
              <main className="mx-auto w-full max-w-[1280px] px-4 py-6 sm:px-6 sm:py-8">
                <ExplorePollsPage
                  bookmarkedIds={[]}
                  searchQuery={publicExploreSearch}
                  onSearchChange={setPublicExploreSearch}
                  onClearSearch={() => setPublicExploreSearch('')}
                  onToggleBookmark={() => {}}
                  onOpenPoll={(poll) => {
                    setInitialPublicPollSlug(poll.shareSlug);
                    if (typeof window !== 'undefined') {
                      window.history.pushState(
                        { route: 'dashboard', nav: 'explore-polls', pollSlug: poll.shareSlug },
                        '',
                        `/p/${encodeURIComponent(poll.shareSlug)}`,
                      );
                    }
                  }}
                />
              </main>
            </div>
          ) : canRenderDashboard ? (
            <DashboardPage
              key="voxpop-dashboard"
              initialNav={dashboardNav}
              initialPublicPollSlug={initialPublicPollSlug}
              onClearPublicPollSlug={() => setInitialPublicPollSlug(null)}
              onNavChange={handleDashboardNavChange}
              onNavigateLanding={() => navigateToRoute('landing')}
            />
          ) : (
            <LandingPage
              key="voxpop-landing"
              initialAuthIntent={redirectAuthIntent}
              onClearAuthIntent={() => setRedirectAuthIntent(null)}
              onOpenDashboard={() => navigateToRoute('dashboard')}
            />
          )}
        </AnimatePresence>
      </div>
    </MotionConfig>
  );
}
