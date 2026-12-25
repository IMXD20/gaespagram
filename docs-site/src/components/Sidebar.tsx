import { useEffect } from 'react';
import { REPO_URL } from '../data/guides';
import type { PageId } from '../types';
import {
  BookIcon,
  CloseIcon,
  CodeIcon,
  ExternalIcon,
  GaugeIcon,
  HomeIcon,
  TerminalIcon,
} from './Icons';

type CategoryItem = {
  category: string;
  count: number;
};

type SidebarProps = {
  page: PageId;
  activeCategory: string;
  totalMethods: number;
  categories: CategoryItem[];
  mobileOpen: boolean;
  onCloseMobile: () => void;
  onNavigate: (page: PageId) => void;
  onSelectCategory: (category: string) => void;
};

const NAV_ITEMS: { id: PageId; label: string; Icon: typeof HomeIcon }[] = [
  { id: 'overview', label: 'Overview', Icon: HomeIcon },
  { id: 'getting-started', label: 'Getting started', Icon: BookIcon },
  { id: 'reference', label: 'API reference', Icon: CodeIcon },
  { id: 'examples', label: 'Examples', Icon: TerminalIcon },
  { id: 'benchmarks', label: 'Benchmarks', Icon: GaugeIcon },
];

export function Sidebar({
  page,
  activeCategory,
  totalMethods,
  categories,
  mobileOpen,
  onCloseMobile,
  onNavigate,
  onSelectCategory,
}: SidebarProps) {
  useEffect(() => {
    if (!mobileOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onCloseMobile();
    };
    window.addEventListener('keydown', onKeyDown);
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      document.body.style.overflow = prevOverflow;
    };
  }, [mobileOpen, onCloseMobile]);

  const handleNav = (id: PageId) => {
    onNavigate(id);
    onCloseMobile();
  };

  const handleCategory = (cat: string) => {
    onSelectCategory(cat);
    onCloseMobile();
  };

  const content = (
    <div className="sidebar-inner">
      <div className="sidebar-brand-row">
        <a
          href="#/"
          className="brand"
          onClick={(e) => {
            e.preventDefault();
            handleNav('overview');
          }}
        >
          <span className="brand-mark" aria-hidden="true">
            g
          </span>
          <span className="brand-text">
            <strong>gaespagram</strong>
            <small>Go MTProto docs</small>
          </span>
        </a>
        <button
          type="button"
          className="icon-btn mobile-only"
          onClick={onCloseMobile}
          aria-label="Close navigation menu"
        >
          <CloseIcon size={18} />
        </button>
      </div>

      <nav aria-label="Documentation sections" className="side-section">
        <div className="side-label">Documentation</div>
        <ul className="nav-list">
          {NAV_ITEMS.map(({ id, label, Icon }) => {
            const isCurrent = page === id;
            return (
              <li key={id}>
                <button
                  type="button"
                  className={`nav-item ${isCurrent ? 'active' : ''}`}
                  aria-current={isCurrent ? 'page' : undefined}
                  onClick={() => handleNav(id)}
                >
                  <span className="nav-item-left">
                    <Icon size={15} className="nav-icon" />
                    <span>{label}</span>
                  </span>
                  {id === 'reference' && <span className="nav-count">{totalMethods}</span>}
                </button>
              </li>
            );
          })}
        </ul>
      </nav>

      <nav aria-label="API method categories" className="side-section">
        <div className="side-label">Reference groups</div>
        <ul className="nav-list nav-list-compact">
          <li>
            <button
              type="button"
              className={`nav-item ${
                page === 'reference' && activeCategory === 'All' ? 'active' : ''
              }`}
              onClick={() => handleCategory('All')}
            >
              <span>All methods</span>
              <span className="nav-count">{totalMethods}</span>
            </button>
          </li>
          {categories.map(({ category, count }) => {
            const active = page === 'reference' && activeCategory === category;
            return (
              <li key={category}>
                <button
                  type="button"
                  className={`nav-item ${active ? 'active' : ''}`}
                  onClick={() => handleCategory(category)}
                >
                  <span className="nav-truncate">{category}</span>
                  <span className="nav-count">{count}</span>
                </button>
              </li>
            );
          })}
        </ul>
      </nav>

      <div className="sidebar-footer">
        <div className="sidebar-meta">
          <span className="meta-pill">Go 1.23+</span>
          <span className="meta-pill">Layer 237</span>
        </div>
        <a
          href={REPO_URL}
          target="_blank"
          rel="noreferrer"
          className="sidebar-repo-link"
        >
          <span>github.com/IMXD20/gaespagram</span>
          <ExternalIcon size={12} />
        </a>
      </div>
    </div>
  );

  return (
    <>
      <aside className="sidebar desktop-sidebar">{content}</aside>
      {mobileOpen && (
        <div className="drawer-root" role="dialog" aria-modal="true" aria-label="Navigation menu">
          <div className="drawer-backdrop" onClick={onCloseMobile} />
          <aside className="sidebar mobile-drawer">{content}</aside>
        </div>
      )}
    </>
  );
}
