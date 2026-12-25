import { CodeBlock } from '../components/CodeBlock';
import {
  MICRO_BENCHMARKS,
  REPO_PACKAGES,
  REPRODUCE_BENCH_CMD,
  TRANSFER_BENCHMARKS,
} from '../data/guides';

export function BenchmarksPage() {
  const maxSpeed = 20;
  const maxRSS = 28;
  const maxAlloc = 15;

  return (
    <div className="page prose-page">
      <header className="page-header">
        <div className="eyebrow">Performance &amp; Architecture</div>
        <h1>Benchmarks &amp; package layout</h1>
        <p className="page-lead">
          Live Telegram transfer measurements and local Go microbenchmarks recorded on{' '}
          <strong>25 December 2026</strong> on a 4 vCPU AMD EPYC 7763 Codespace (16 GiB RAM,
          Linux/amd64, Go 1.27.1).
        </p>
      </header>

      <section className="doc-section">
        <h2>500 MiB transfer benchmark (4 vs. 8 workers)</h2>
        <p>
          Each run uploaded 500 MiB (524,288,000 bytes) generated in memory and downloaded that
          same file with SHA-256 verification. Results reflect real network and Telegram
          rate-limit conditions from single runs and are not guaranteed ceilings.
        </p>

        <div className="bench-cards">
          <div className="bench-card">
            <h3>Throughput (MiB/s)</h3>
            <p className="bench-sub">Higher is faster</p>
            <div className="bar-group">
              {TRANSFER_BENCHMARKS.map((row) => (
                <div key={`up-${row.workers}`} className="bar-item">
                  <div className="bar-meta">
                    <span>{row.workers} workers · Upload</span>
                    <strong>{row.uploadSpeedMiBs.toFixed(2)} MiB/s</strong>
                  </div>
                  <div className="bar-track">
                    <div
                      className="bar-fill bar-fill-primary"
                      style={{ width: `${(row.uploadSpeedMiBs / maxSpeed) * 100}%` }}
                    />
                  </div>
                </div>
              ))}
              {TRANSFER_BENCHMARKS.map((row) => (
                <div key={`down-${row.workers}`} className="bar-item">
                  <div className="bar-meta">
                    <span>{row.workers} workers · Download</span>
                    <strong>{row.downloadSpeedMiBs.toFixed(2)} MiB/s</strong>
                  </div>
                  <div className="bar-track">
                    <div
                      className="bar-fill bar-fill-secondary"
                      style={{ width: `${(row.downloadSpeedMiBs / maxSpeed) * 100}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>

          <div className="bench-card">
            <h3>Peak RSS &amp; cumulative allocs</h3>
            <p className="bench-sub">Whole-process RSS (250 ms samples) &amp; total Go allocations</p>
            <div className="bar-group">
              {TRANSFER_BENCHMARKS.map((row) => (
                <div key={`rss-${row.workers}`} className="bar-item">
                  <div className="bar-meta">
                    <span>{row.workers} workers · Download peak RSS</span>
                    <strong>{row.downloadPeakRSSMiB.toFixed(2)} MiB</strong>
                  </div>
                  <div className="bar-track">
                    <div
                      className="bar-fill bar-fill-neutral"
                      style={{ width: `${(row.downloadPeakRSSMiB / maxRSS) * 100}%` }}
                    />
                  </div>
                </div>
              ))}
              {TRANSFER_BENCHMARKS.map((row) => (
                <div key={`alloc-${row.workers}`} className="bar-item">
                  <div className="bar-meta">
                    <span>{row.workers} workers · Download alloc</span>
                    <strong>{row.downloadAllocMiB.toFixed(2)} MiB</strong>
                  </div>
                  <div className="bar-track">
                    <div
                      className="bar-fill bar-fill-primary"
                      style={{ width: `${(row.downloadAllocMiB / maxAlloc) * 100}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className="callout spacer-top">
          <strong>98.6% lower download allocation</strong>
          <p>
            An earlier 4-worker run allocated <code>512.18 MiB</code> cumulatively during
            download; the current reusable-buffer implementation allocated{' '}
            <code>6.98 MiB</code>. Whole-process peak RSS remained roughly constant (
            <code>20.59 MiB</code> vs <code>20.62 MiB</code>).
          </p>
        </div>

        <div className="table-wrap spacer-top">
          <table className="data-table num-table">
            <thead>
              <tr>
                <th>Workers</th>
                <th>Upload time</th>
                <th>Upload speed</th>
                <th>Upload RSS</th>
                <th>Upload alloc</th>
                <th>Download time</th>
                <th>Download speed</th>
                <th>Download RSS</th>
                <th>Download alloc</th>
              </tr>
            </thead>
            <tbody>
              {TRANSFER_BENCHMARKS.map((row) => (
                <tr key={row.workers}>
                  <td>
                    <strong>{row.workers}</strong>
                  </td>
                  <td>{row.uploadTimeSec.toFixed(2)} s</td>
                  <td>{row.uploadSpeedMiBs.toFixed(2)} MiB/s</td>
                  <td>{row.uploadPeakRSSMiB.toFixed(2)} MiB</td>
                  <td>{row.uploadAllocMiB.toFixed(2)} MiB</td>
                  <td>{row.downloadTimeSec.toFixed(2)} s</td>
                  <td>{row.downloadSpeedMiBs.toFixed(2)} MiB/s</td>
                  <td>{row.downloadPeakRSSMiB.toFixed(2)} MiB</td>
                  <td>{row.downloadAllocMiB.toFixed(2)} MiB</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="doc-section">
        <h2>Local microbenchmarks</h2>
        <p>
          Single-run Go benchmarks measured separately from network transfers to isolate codec,
          encryption, and framed packet reuse overhead.
        </p>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Benchmark</th>
                <th>Work per operation</th>
                <th>Time</th>
                <th>Allocation</th>
              </tr>
            </thead>
            <tbody>
              {MICRO_BENCHMARKS.map((item) => (
                <tr key={item.name}>
                  <td>
                    <code>{item.name}</code>
                    {item.note && <div className="table-subnote">{item.note}</div>}
                  </td>
                  <td>{item.work}</td>
                  <td className="nowrap">
                    <strong>{item.timeNs}</strong>
                  </td>
                  <td className="nowrap">
                    <code>{item.alloc}</code>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="spacer-top">
          <CodeBlock
            code={REPRODUCE_BENCH_CMD}
            language="sh"
            label="Reproduce local microbenchmarks"
          />
        </div>
      </section>

      <section className="doc-section">
        <h2>Repository package layout</h2>
        <div className="pkg-grid">
          {REPO_PACKAGES.map((pkg) => (
            <div key={pkg.name} className="pkg-card">
              <code>{pkg.name}/</code>
              <p>{pkg.role}</p>
            </div>
          ))}
        </div>
        <p className="spacer-top muted-text">
          Generated schema definitions under <code>schema/definitions/</code> are derived from{' '}
          <a
            href="https://github.com/TelegramPlayground/PyroTGFork"
            target="_blank"
            rel="noreferrer"
          >
            PyroTGFork
          </a>
          ; upstream notices and licenses remain checked into the repository.
        </p>
      </section>
    </div>
  );
}
