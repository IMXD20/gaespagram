import { useEffect, useMemo, useRef, useState } from 'react';
import { formatDescription } from '../lib/format';
import type { ApiMethod, PageId } from '../types';
import { ArrowRightIcon, CloseIcon, CodeIcon, SearchIcon } from './Icons';

type SearchModalProps = {
  open: boolean;
  methods: ApiMethod[];
  onClose: () => void;
  onSelectMethod: (method: ApiMethod) => void;
  onNavigate: (page: PageId) => void;
};

type QuickPage = {
  id: PageId;
  title: string;
  description: string;
};

const QUICK_PAGES: QuickPage[] = [
  { id: 'getting-started', title: 'Getting started', description: 'Install, connect a bot, auth flows, and Options' },
  { id: 'reference', title: 'API reference', description: 'Browse and filter all 115 high-level Client methods' },
  { id: 'examples', title: 'Examples', description: 'Copyable Go recipes for messages, files, updates, and raw TL' },
  { id: 'benchmarks', title: 'Benchmarks', description: '500 MiB transfer timings, RSS, allocations, and microbenchmarks' },
];

export function SearchModal({
  open,
  methods,
  onClose,
  onSelectMethod,
  onNavigate,
}: SearchModalProps) {
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    setQuery('');
    setActiveIndex(0);
    const id = window.requestAnimationFrame(() => inputRef.current?.focus());
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      window.cancelAnimationFrame(id);
      document.body.style.overflow = prevOverflow;
    };
  }, [open]);

  const trimmed = query.trim().toLowerCase();

  const matchedPages = useMemo(() => {
    if (!trimmed) return QUICK_PAGES;
    return QUICK_PAGES.filter((p) =>
      `${p.title} ${p.description}`.toLowerCase().includes(trimmed),
    );
  }, [trimmed]);

  const matchedMethods = useMemo(() => {
    if (!trimmed) return methods.slice(0, 8);
    const scored = methods
      .map((m) => {
        const nameLower = m.name.toLowerCase();
        const hay = `${m.name} ${m.category} ${m.signature} ${m.description}`.toLowerCase();
        if (!hay.includes(trimmed)) return null;
        let score = 0;
        if (nameLower === trimmed) score = 100;
        else if (nameLower.startsWith(trimmed)) score = 70;
        else if (nameLower.includes(trimmed)) score = 45;
        else if (m.category.toLowerCase().includes(trimmed)) score = 20;
        else score = 10;
        return { m, score };
      })
      .filter((x): x is { m: ApiMethod; score: number } => x !== null)
      .sort((a, b) => b.score - a.score || a.m.name.localeCompare(b.m.name));
    return scored.slice(0, 20).map((s) => s.m);
  }, [methods, trimmed]);

  const totalItems = matchedPages.length + matchedMethods.length;

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  if (!open) return null;

  const activateItem = (index: number) => {
    if (index < matchedPages.length) {
      onNavigate(matchedPages[index].id);
      onClose();
      return;
    }
    const method = matchedMethods[index - matchedPages.length];
    if (method) {
      onSelectMethod(method);
      onClose();
    }
  };

  const handleKeyDown = (event: React.KeyboardEvent) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      onClose();
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      if (totalItems > 0) setActiveIndex((prev) => (prev + 1) % totalItems);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (totalItems > 0) setActiveIndex((prev) => (prev - 1 + totalItems) % totalItems);
    } else if (event.key === 'Enter' && totalItems > 0) {
      event.preventDefault();
      activateItem(activeIndex);
    }
  };

  return (
    <div
      className="modal-root"
      role="dialog"
      aria-modal="true"
      aria-label="Search gaespagram documentation"
      onKeyDown={handleKeyDown}
    >
      <div className="modal-backdrop" onClick={onClose} />
      <div className="search-modal">
        <div className="search-modal-head">
          <SearchIcon size={17} className="search-modal-icon" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search methods, signatures, or pages (e.g. SendPhoto, poll, story)…"
            aria-label="Search query"
            autoComplete="off"
            spellCheck={false}
          />
          <button
            type="button"
            className="icon-btn"
            onClick={onClose}
            aria-label="Close search"
          >
            <CloseIcon size={16} />
          </button>
        </div>

        <div className="search-modal-body">
          {totalItems === 0 ? (
            <div className="search-empty">
              No results found for <strong>“{query}”</strong>. Try a method name like{' '}
              <code>SendText</code>, <code>GetHistory</code>, or <code>Poll</code>.
            </div>
          ) : (
            <>
              {matchedPages.length > 0 && (
                <div className="search-group">
                  <div className="search-group-label">Pages</div>
                  {matchedPages.map((p, idx) => {
                    const selected = activeIndex === idx;
                    return (
                      <button
                        key={p.id}
                        type="button"
                        className={`search-result ${selected ? 'selected' : ''}`}
                        onMouseEnter={() => setActiveIndex(idx)}
                        onClick={() => activateItem(idx)}
                      >
                        <div className="search-result-main">
                          <span className="search-result-title">{p.title}</span>
                          <span className="search-result-desc">{p.description}</span>
                        </div>
                        <ArrowRightIcon size={14} className="search-result-arrow" />
                      </button>
                    );
                  })}
                </div>
              )}

              {matchedMethods.length > 0 && (
                <div className="search-group">
                  <div className="search-group-label">
                    {trimmed ? `API methods (${matchedMethods.length})` : 'Popular methods'}
                  </div>
                  {matchedMethods.map((m, idx) => {
                    const flatIdx = matchedPages.length + idx;
                    const selected = activeIndex === flatIdx;
                    return (
                      <button
                        key={m.name}
                        type="button"
                        className={`search-result ${selected ? 'selected' : ''}`}
                        onMouseEnter={() => setActiveIndex(flatIdx)}
                        onClick={() => activateItem(flatIdx)}
                      >
                        <CodeIcon size={14} className="search-result-icon" />
                        <div className="search-result-main">
                          <div className="search-result-row">
                            <span className="search-method-name">{m.name}</span>
                            <span className="search-cat-tag">{m.category}</span>
                          </div>
                          <span className="search-result-desc">
                            {formatDescription(m.description)}
                          </span>
                        </div>
                        <ArrowRightIcon size={14} className="search-result-arrow" />
                      </button>
                    );
                  })}
                </div>
              )}
            </>
          )}
        </div>

        <div className="search-modal-foot">
          <span>
            <kbd className="kbd">↑</kbd> <kbd className="kbd">↓</kbd> navigate
          </span>
          <span>
            <kbd className="kbd">↵</kbd> open
          </span>
          <span>
            <kbd className="kbd">Esc</kbd> close
          </span>
        </div>
      </div>
    </div>
  );
}
