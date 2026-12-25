import { useCallback, useEffect, useMemo, useState } from 'react';
import rawMethods from './apiMethods.json';
import { SearchModal } from './components/SearchModal';
import { Sidebar } from './components/Sidebar';
import { Topbar } from './components/Topbar';
import { REPO_URL } from './data/guides';
import { BenchmarksPage } from './pages/BenchmarksPage';
import { ExamplesPage } from './pages/ExamplesPage';
import { GettingStartedPage } from './pages/GettingStartedPage';
import { OverviewPage } from './pages/OverviewPage';
import { ReferencePage } from './pages/ReferencePage';
import type { ApiMethod, PageId, ThemeMode } from './types';

const methods = rawMethods as ApiMethod[];
const methodNames = new Set(methods.map((m) => m.name));

const categoryOrder = [...new Set(methods.map((m) => m.category))];
const categoryStats = categoryOrder.map((category) => ({
  category,
  count: methods.filter((m) => m.category === category).length,
}));

function parseHash(hash: string): { page: PageId; method: string | null } {
  const clean = hash.replace(/^#/, '');
  if (!clean || clean === '/') return { page: 'overview', method: null };
  if (clean === '/getting-started' || clean === 'getting-started') {
    return { page: 'getting-started', method: null };
  }
  if (clean === '/reference' || clean === 'reference') {
    return { page: 'reference', method: null };
  }
  if (clean === '/examples' || clean === 'examples') {
    return { page: 'examples', method: null };
  }
  if (clean === '/benchmarks' || clean === 'benchmarks') {
    return { page: 'benchmarks', method: null };
  }
  if (methodNames.has(clean)) {
    return { page: 'reference', method: clean };
  }
  return { page: 'overview', method: null };
}

function getInitialTheme(): ThemeMode {
  if (typeof document !== 'undefined') {
    const attr = document.documentElement.getAttribute('data-theme');
    if (attr === 'dark' || attr === 'light') return attr;
  }
  return 'light';
}

export default function App() {
  const [theme, setTheme] = useState<ThemeMode>(getInitialTheme);
  const [route, setRoute] = useState<{ page: PageId; method: string | null }>(() =>
    parseHash(typeof window !== 'undefined' ? window.location.hash : ''),
  );
  const [activeCategory, setActiveCategory] = useState<string>('All');
  const [query, setQuery] = useState<string>('');
  const [mobileOpen, setMobileOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    try {
      localStorage.setItem('gaespagram-theme', theme);
    } catch {
      // Ignore storage failures in restricted contexts.
    }
  }, [theme]);

  useEffect(() => {
    const onHashChange = () => {
      const next = parseHash(window.location.hash);
      setRoute(next);
      if (next.method) {
        setActiveCategory('All');
        setQuery('');
      } else {
        window.scrollTo({ top: 0, behavior: 'auto' });
      }
    };
    window.addEventListener('hashchange', onHashChange);
    return () => window.removeEventListener('hashchange', onHashChange);
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setSearchOpen((prev) => !prev);
        return;
      }
      if (event.key === '/' && !searchOpen) {
        const tag = (document.activeElement?.tagName ?? '').toLowerCase();
        if (tag !== 'input' && tag !== 'textarea' && tag !== 'select') {
          event.preventDefault();
          setSearchOpen(true);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [searchOpen]);

  const navigate = useCallback((page: PageId) => {
    const hash = page === 'overview' ? '#/' : `#/${page}`;
    if (window.location.hash !== hash) {
      window.location.hash = hash;
    } else {
      setRoute({ page, method: null });
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  }, []);

  const selectCategory = useCallback((category: string) => {
    setActiveCategory(category);
    setQuery('');
    setRoute({ page: 'reference', method: null });
    if (window.location.hash !== '#/reference') {
      window.location.hash = '#/reference';
    } else {
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  }, []);

  const jumpToMethod = useCallback((methodName: string) => {
    setActiveCategory('All');
    setQuery('');
    setRoute({ page: 'reference', method: methodName });
    if (window.location.hash !== `#${methodName}`) {
      window.location.hash = `#${methodName}`;
    } else {
      const el = document.getElementById(methodName);
      el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, []);

  const handleSelectMethodFromSearch = useCallback(
    (method: ApiMethod) => {
      jumpToMethod(method.name);
    },
    [jumpToMethod],
  );

  const toggleTheme = useCallback(() => {
    setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));
  }, []);

  const year = useMemo(() => new Date().getFullYear(), []);

  return (
    <div className="app-shell">
      <a href="#main-content" className="skip-link">
        Skip to content
      </a>

      <Sidebar
        page={route.page}
        activeCategory={activeCategory}
        totalMethods={methods.length}
        categories={categoryStats}
        mobileOpen={mobileOpen}
        onCloseMobile={() => setMobileOpen(false)}
        onNavigate={navigate}
        onSelectCategory={selectCategory}
      />

      <div className="main-column">
        <Topbar
          page={route.page}
          activeCategory={activeCategory}
          theme={theme}
          onToggleTheme={toggleTheme}
          onOpenMobile={() => setMobileOpen(true)}
          onOpenSearch={() => setSearchOpen(true)}
          onNavigate={navigate}
        />

        <main id="main-content" className="content-wrap">
          {route.page === 'overview' && (
            <OverviewPage
              totalMethods={methods.length}
              categories={categoryStats}
              onNavigate={navigate}
              onSelectCategory={selectCategory}
            />
          )}

          {route.page === 'getting-started' && (
            <GettingStartedPage onNavigate={navigate} />
          )}

          {route.page === 'reference' && (
            <ReferencePage
              methods={methods}
              categories={categoryOrder}
              activeCategory={activeCategory}
              query={query}
              highlightedMethod={route.method}
              onChangeCategory={setActiveCategory}
              onChangeQuery={setQuery}
            />
          )}

          {route.page === 'examples' && (
            <ExamplesPage onJumpToMethod={jumpToMethod} />
          )}

          {route.page === 'benchmarks' && <BenchmarksPage />}

          <footer className="site-footer">
            <div className="footer-left">
              <strong>gaespagram</strong> · {methods.length} documented{' '}
              <code>*telegram.Client</code> methods · MTProto layer 237
            </div>
            <div className="footer-right">
              <button
                type="button"
                className="footer-link"
                onClick={() => navigate('getting-started')}
              >
                Getting started
              </button>
              <button
                type="button"
                className="footer-link"
                onClick={() => navigate('reference')}
              >
                API reference
              </button>
              <a
                href={REPO_URL}
                target="_blank"
                rel="noreferrer"
                className="footer-link"
              >
                GitHub
              </a>
              <span className="footer-year">© {year}</span>
            </div>
          </footer>
        </main>
      </div>

      <SearchModal
        open={searchOpen}
        methods={methods}
        onClose={() => setSearchOpen(false)}
        onSelectMethod={handleSelectMethodFromSearch}
        onNavigate={navigate}
      />
    </div>
  );
}
