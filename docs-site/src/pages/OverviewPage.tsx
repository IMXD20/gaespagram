import { useEffect, useState } from 'react';
import { CodeBlock } from '../components/CodeBlock';
import {
  ArrowRightIcon,
  CheckIcon,
  CopyIcon,
  LayersIcon,
  ShieldIcon,
  ZapIcon,
} from '../components/Icons';
import {
  CATEGORY_SUMMARIES,
  INSTALL_CMD,
  MODULE_PATH,
  QUICKSTART_SNIPPET,
} from '../data/guides';
import { copyText } from '../lib/clipboard';
import type { PageId } from '../types';

type CategorySummary = {
  category: string;
  count: number;
};

type OverviewPageProps = {
  totalMethods: number;
  categories: CategorySummary[];
  onNavigate: (page: PageId) => void;
  onSelectCategory: (category: string) => void;
};

export function OverviewPage({
  totalMethods,
  categories,
  onNavigate,
  onSelectCategory,
}: OverviewPageProps) {
  const [installCopied, setInstallCopied] = useState(false);

  useEffect(() => {
    if (!installCopied) return;
    const t = window.setTimeout(() => setInstallCopied(false), 1800);
    return () => window.clearTimeout(t);
  }, [installCopied]);

  const handleCopyInstall = async () => {
    if (await copyText(INSTALL_CMD)) setInstallCopied(true);
  };

  return (
    <div className="page">
      <section className="hero-grid">
        <div className="hero-copy">
          <div className="eyebrow-row">
            <span className="status-badge">MTProto Layer 237</span>
            <span className="eyebrow-meta">Go 1.23+ · User &amp; Bot Accounts</span>
          </div>
          <h1 className="hero-title">
            A lightweight Go client for Telegram’s MTProto API
          </h1>
          <p className="hero-lead">
            Call direct methods on <code>*telegram.Client</code> using package-owned Go types,
            stream large transfers with bounded reusable buffers, and drop down to generated TL
            requests via <code>Invoke</code> whenever you need raw protocol access.
          </p>

          <div className="install-bar">
            <span className="install-prompt" aria-hidden="true">
              $
            </span>
            <code className="install-code">{INSTALL_CMD}</code>
            <button
              type="button"
              className={`install-copy ${installCopied ? 'copied' : ''}`}
              onClick={handleCopyInstall}
              aria-label="Copy go get install command"
            >
              {installCopied ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
              <span>{installCopied ? 'Copied' : 'Copy'}</span>
            </button>
          </div>

          <div className="hero-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => onNavigate('reference')}
            >
              <span>Browse API reference</span>
              <ArrowRightIcon size={15} />
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => onNavigate('getting-started')}
            >
              Getting started
            </button>
          </div>
        </div>

        <div className="hero-code-wrap">
          <CodeBlock code={QUICKSTART_SNIPPET} label="Quickstart · main.go" />
        </div>
      </section>

      <section className="metrics-strip" aria-label="Library overview metrics">
        <div className="metric-card">
          <span className="metric-value">{totalMethods}</span>
          <span className="metric-label">High-level Client methods</span>
        </div>
        <div className="metric-card">
          <span className="metric-value">{categories.length}</span>
          <span className="metric-label">API feature groups</span>
        </div>
        <div className="metric-card">
          <span className="metric-value">1–32</span>
          <span className="metric-label">Configurable transfer workers</span>
        </div>
      </section>

      <section className="section">
        <div className="section-head">
          <div>
            <div className="eyebrow">Design principles</div>
            <h2>Built for predictable Go services</h2>
          </div>
        </div>
        <div className="pillar-grid">
          <article className="pillar-card">
            <div className="pillar-icon">
              <LayersIcon size={18} />
            </div>
            <h3>Package-owned Go types</h3>
            <p>
              High-level methods return readable structs like <code>User</code>,{' '}
              <code>Chat</code>, <code>Message</code>, <code>MessagePage</code>, and{' '}
              <code>MessageResult</code> without requiring TL constructor decoding.
            </p>
          </article>
          <article className="pillar-card">
            <div className="pillar-icon">
              <ZapIcon size={18} />
            </div>
            <h3>Streaming file transfers</h3>
            <p>
              Uploads and downloads run across 4 workers by default (configurable 1–32) with
              reusable part buffers and automatic flood-wait retries until completion or
              cancellation.
            </p>
          </article>
          <article className="pillar-card">
            <div className="pillar-icon">
              <ShieldIcon size={18} />
            </div>
            <h3>Checkpointed updates &amp; raw TL</h3>
            <p>
              Choose <code>Updates()</code>, <code>RunHandlers</code>, or durable{' '}
              <code>StartUpdateSync</code> checkpoints. Escape to full layer 237 requests with{' '}
              <code>Client.Invoke</code> anytime.
            </p>
          </article>
        </div>
      </section>

      <section className="section">
        <div className="section-head">
          <div>
            <div className="eyebrow">API coverage</div>
            <h2>Explore by feature group</h2>
          </div>
          <button
            type="button"
            className="text-link-btn"
            onClick={() => onSelectCategory('All')}
          >
            <span>View all {totalMethods} methods</span>
            <ArrowRightIcon size={14} />
          </button>
        </div>

        <div className="category-grid">
          {categories.map(({ category, count }) => (
            <button
              key={category}
              type="button"
              className="category-card"
              onClick={() => onSelectCategory(category)}
            >
              <div className="category-card-top">
                <span className="category-card-title">{category}</span>
                <span className="category-card-count">{count}</span>
              </div>
              <p className="category-card-desc">
                {CATEGORY_SUMMARIES[category] ?? 'High-level methods on *telegram.Client.'}
              </p>
              <span className="category-card-cta">
                Browse methods <ArrowRightIcon size={12} />
              </span>
            </button>
          ))}
        </div>
      </section>

      <section className="notice-banner">
        <div>
          <strong>Early-stage software · {MODULE_PATH}</strong>
          <p>
            APIs and performance characteristics may evolve. Telegram controls account
            permissions, rate limits, and which MTProto methods bots may invoke.
          </p>
        </div>
        <button
          type="button"
          className="btn btn-secondary"
          onClick={() => onNavigate('benchmarks')}
        >
          View benchmarks
        </button>
      </section>
    </div>
  );
}
