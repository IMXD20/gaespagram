import { REPO_URL } from '../data/guides';
import type { PageId, ThemeMode } from '../types';
import { GitHubIcon, MenuIcon, MoonIcon, SearchIcon, SunIcon } from './Icons';

type TopbarProps = {
  page: PageId;
  activeCategory: string;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onOpenMobile: () => void;
  onOpenSearch: () => void;
  onNavigate: (page: PageId) => void;
};

const PAGE_LABELS: Record<PageId, string> = {
  overview: 'Overview',
  'getting-started': 'Getting started',
  reference: 'API reference',
  examples: 'Examples',
  benchmarks: 'Benchmarks',
};

export function Topbar({
  page,
  activeCategory,
  theme,
  onToggleTheme,
  onOpenMobile,
  onOpenSearch,
  onNavigate,
}: TopbarProps) {
  return (
    <header className="topbar">
      <div className="topbar-left">
        <button
          type="button"
          className="icon-btn mobile-only"
          onClick={onOpenMobile}
          aria-label="Open navigation menu"
        >
          <MenuIcon size={19} />
        </button>

        <button
          type="button"
          className="mobile-brand mobile-only"
          onClick={() => onNavigate('overview')}
        >
          <span className="brand-mark brand-mark-sm" aria-hidden="true">
            g
          </span>
          <span>gaespagram</span>
        </button>

        <div className="breadcrumbs desktop-only" aria-label="Breadcrumb">
          <button
            type="button"
            className="crumb-btn"
            onClick={() => onNavigate('overview')}
          >
            docs
          </button>
          <span className="crumb-sep" aria-hidden="true">
            /
          </span>
          <span className={page === 'reference' && activeCategory !== 'All' ? 'crumb-muted' : 'crumb-current'}>
            {PAGE_LABELS[page]}
          </span>
          {page === 'reference' && activeCategory !== 'All' && (
            <>
              <span className="crumb-sep" aria-hidden="true">
                /
              </span>
              <span className="crumb-current">{activeCategory}</span>
            </>
          )}
        </div>
      </div>

      <div className="topbar-right">
        <button
          type="button"
          className="search-trigger"
          onClick={onOpenSearch}
          aria-label="Search documentation and API methods"
        >
          <SearchIcon size={14} />
          <span className="search-trigger-text">Search API…</span>
          <kbd className="kbd desktop-only">Ctrl K</kbd>
        </button>

        <button
          type="button"
          className="icon-btn"
          onClick={onToggleTheme}
          aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
          title={theme === 'dark' ? 'Light theme' : 'Dark theme'}
        >
          {theme === 'dark' ? <SunIcon size={17} /> : <MoonIcon size={17} />}
        </button>

        <a
          href={REPO_URL}
          target="_blank"
          rel="noreferrer"
          className="icon-btn"
          aria-label="View gaespagram on GitHub"
          title="GitHub repository"
        >
          <GitHubIcon size={17} />
        </a>
      </div>
    </header>
  );
}
