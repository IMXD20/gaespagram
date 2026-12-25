import { useEffect, useMemo, useRef, useState } from 'react';
import { CodeBlock } from '../components/CodeBlock';
import {
  CheckIcon,
  CloseIcon,
  GridIcon,
  LinkIcon,
  ListIcon,
  SearchIcon,
} from '../components/Icons';
import { copyText } from '../lib/clipboard';
import { extractReturnSummary, formatDescription } from '../lib/format';
import type { ApiMethod, ViewMode } from '../types';

type ReferencePageProps = {
  methods: ApiMethod[];
  categories: string[];
  activeCategory: string;
  query: string;
  highlightedMethod: string | null;
  onChangeCategory: (category: string) => void;
  onChangeQuery: (query: string) => void;
};

export function ReferencePage({
  methods,
  categories,
  activeCategory,
  query,
  highlightedMethod,
  onChangeCategory,
  onChangeQuery,
}: ReferencePageProps) {
  const [viewMode, setViewMode] = useState<ViewMode>('cards');
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!copiedId) return;
    const t = window.setTimeout(() => setCopiedId(null), 1600);
    return () => window.clearTimeout(t);
  }, [copiedId]);

  useEffect(() => {
    if (!highlightedMethod) return;
    const el = document.getElementById(highlightedMethod);
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, [highlightedMethod, viewMode, activeCategory]);

  const trimmed = query.trim().toLowerCase();

  const filtered = useMemo(() => {
    return methods.filter((m) => {
      if (activeCategory !== 'All' && m.category !== activeCategory) return false;
      if (!trimmed) return true;
      const haystack = `${m.name} ${m.category} ${m.signature} ${m.description} ${m.example}`.toLowerCase();
      return haystack.includes(trimmed);
    });
  }, [methods, activeCategory, trimmed]);

  const categoryCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const m of methods) {
      if (trimmed) {
        const haystack = `${m.name} ${m.category} ${m.signature} ${m.description} ${m.example}`.toLowerCase();
        if (!haystack.includes(trimmed)) continue;
      }
      counts.set(m.category, (counts.get(m.category) ?? 0) + 1);
    }
    return counts;
  }, [methods, trimmed]);

  const groups = useMemo(() => {
    return categories
      .map((category) => ({
        category,
        items: filtered.filter((m) => m.category === category),
      }))
      .filter((g) => g.items.length > 0);
  }, [categories, filtered]);

  const hasFilters = activeCategory !== 'All' || trimmed.length > 0;

  const handleCopyAnchor = async (methodName: string) => {
    const url = `${window.location.origin}${window.location.pathname}#${methodName}`;
    if (await copyText(url)) {
      setCopiedId(methodName);
      window.history.replaceState(null, '', `#${methodName}`);
    }
  };

  const resetFilters = () => {
    onChangeCategory('All');
    onChangeQuery('');
  };

  return (
    <div className="page">
      <header className="page-header ref-header">
        <div>
          <div className="eyebrow">Package telegram · *Client</div>
          <h1>High-level API reference</h1>
          <p className="page-lead">
            All <strong>{methods.length}</strong> documented direct methods on{' '}
            <code>*telegram.Client</code>, preserved from <code>apiMethods.json</code> with
            signatures and copyable Go examples.
          </p>
        </div>
      </header>

      <section className="filter-panel" aria-label="Filter API methods">
        <div className="filter-row-top">
          <div className="filter-search">
            <SearchIcon size={16} className="filter-search-icon" />
            <input
              ref={searchInputRef}
              type="search"
              value={query}
              onChange={(e) => onChangeQuery(e.target.value)}
              placeholder="Filter by method name, parameter, return type, or description…"
              aria-label="Filter API methods"
              spellCheck={false}
            />
            {query && (
              <button
                type="button"
                className="clear-input-btn"
                onClick={() => {
                  onChangeQuery('');
                  searchInputRef.current?.focus();
                }}
                aria-label="Clear search query"
              >
                <CloseIcon size={14} />
              </button>
            )}
          </div>

          <div className="view-switch" role="group" aria-label="View mode">
            <button
              type="button"
              className={`view-btn ${viewMode === 'cards' ? 'active' : ''}`}
              aria-pressed={viewMode === 'cards'}
              onClick={() => setViewMode('cards')}
            >
              <GridIcon size={14} />
              <span>Cards</span>
            </button>
            <button
              type="button"
              className={`view-btn ${viewMode === 'index' ? 'active' : ''}`}
              aria-pressed={viewMode === 'index'}
              onClick={() => setViewMode('index')}
            >
              <ListIcon size={14} />
              <span>Index</span>
            </button>
          </div>
        </div>

        {hasFilters && (
          <div className="filter-row-mid">
            <div className="filter-meta-actions">
              <button type="button" className="subtle-btn subtle-btn-reset" onClick={resetFilters}>
                Reset filters
              </button>
            </div>
          </div>
        )}

        <div className="chip-rail" role="tablist" aria-label="Filter by feature group">
          <button
            type="button"
            role="tab"
            aria-selected={activeCategory === 'All'}
            className={`chip ${activeCategory === 'All' ? 'active' : ''}`}
            onClick={() => onChangeCategory('All')}
          >
            <span>All groups</span>
            <span className="chip-count">
              {[...categoryCounts.values()].reduce((a, b) => a + b, 0)}
            </span>
          </button>
          {categories.map((cat) => {
            const count = categoryCounts.get(cat) ?? 0;
            const selected = activeCategory === cat;
            return (
              <button
                key={cat}
                type="button"
                role="tab"
                aria-selected={selected}
                className={`chip ${selected ? 'active' : ''} ${count === 0 ? 'dim' : ''}`}
                onClick={() => onChangeCategory(cat)}
              >
                <span>{cat}</span>
                <span className="chip-count">{count}</span>
              </button>
            );
          })}
        </div>
      </section>

      <div className="results-bar">
        <span>
          Showing <strong>{filtered.length}</strong> of {methods.length} methods
          {activeCategory !== 'All' && (
            <>
              {' '}
              in <strong>{activeCategory}</strong>
            </>
          )}
        </span>
        {filtered.length > 0 && (
          <span className="results-groups">
            {groups.length} {groups.length === 1 ? 'group' : 'groups'}
          </span>
        )}
      </div>

      {filtered.length === 0 ? (
        <div className="empty-state">
          <h3>No matching methods</h3>
          <p>
            No methods matched your current search and filter selection. Try clearing your query
            or switching back to all groups.
          </p>
          <button type="button" className="btn btn-secondary" onClick={resetFilters}>
            Clear all filters
          </button>
        </div>
      ) : viewMode === 'index' ? (
        <div className="index-groups">
          {groups.map((group) => (
            <section className="method-group" key={group.category}>
              <div className="group-heading">
                <h2>{group.category}</h2>
                <span className="group-count">{group.items.length}</span>
              </div>
              <div className="table-wrap">
                <table className="data-table index-table">
                  <thead>
                    <tr>
                      <th>Method</th>
                      <th>Summary</th>
                      <th>Returns</th>
                    </tr>
                  </thead>
                  <tbody>
                    {group.items.map((m) => {
                      const isHighlighted = highlightedMethod === m.name;
                      return (
                        <tr
                          key={m.name}
                          id={m.name}
                          className={isHighlighted ? 'row-highlighted' : ''}
                        >
                          <td>
                            <button
                              type="button"
                              className="index-method-btn"
                              onClick={() => setViewMode('cards')}
                              title={`Switch to card view for ${m.name}`}
                            >
                              <code>{m.name}</code>
                            </button>
                          </td>
                          <td>{formatDescription(m.description)}</td>
                          <td>
                            <code className="type-code">{extractReturnSummary(m.signature)}</code>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </section>
          ))}
        </div>
      ) : (
        <div className="card-groups">
          {groups.map((group) => (
            <section className="method-group" key={group.category}>
              <div className="group-heading">
                <h2>{group.category}</h2>
                <span className="group-count">{group.items.length}</span>
              </div>
              <div className="method-grid">
                {group.items.map((m) => {
                  const isHighlighted = highlightedMethod === m.name;
                  return (
                    <article
                      key={m.name}
                      id={m.name}
                      className={`method-card ${isHighlighted ? 'card-highlighted' : ''}`}
                    >
                      <div className="method-card-head">
                        <div className="method-title-wrap">
                          <h3 className="method-name">
                            <a href={`#${m.name}`} className="method-name-link">
                              {m.name}
                            </a>
                          </h3>
                          <div className="method-badges">
                            <span className="cat-badge">{m.category}</span>
                          </div>
                        </div>
                        <button
                          type="button"
                          className={`anchor-btn ${copiedId === m.name ? 'copied' : ''}`}
                          onClick={() => handleCopyAnchor(m.name)}
                          aria-label={`Copy link to ${m.name}`}
                          title="Copy direct link"
                        >
                          {copiedId === m.name ? <CheckIcon size={14} /> : <LinkIcon size={14} />}
                        </button>
                      </div>

                      <p className="method-desc">{formatDescription(m.description)}</p>

                      <CodeBlock
                        code={m.signature}
                        label="Signature"
                        variant="signature"
                      />

                      <CodeBlock
                        code={m.example}
                        label="Go example"
                        className="method-example"
                      />
                    </article>
                  );
                })}
              </div>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}
