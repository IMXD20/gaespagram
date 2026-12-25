import { CodeBlock } from '../components/CodeBlock';
import { ArrowRightIcon } from '../components/Icons';
import {
  BOT_FULL_EXAMPLE,
  CLIENT_OPTIONS,
  LOCAL_INSTALL_CMD,
  PRIVATE_INSTALL_CMD,
  USER_AUTH_EXAMPLE,
} from '../data/guides';
import type { PageId } from '../types';

type GettingStartedPageProps = {
  onNavigate: (page: PageId) => void;
};

export function GettingStartedPage({ onNavigate }: GettingStartedPageProps) {
  return (
    <div className="page prose-page">
      <header className="page-header">
        <div className="eyebrow">Guide</div>
        <h1>Getting started</h1>
        <p className="page-lead">
          Install <code>github.com/IMXD20/gaespagram</code>, configure Telegram credentials, and
          connect your first bot or user account over MTProto.
        </p>
      </header>

      <section className="doc-section" id="requirements">
        <h2>Requirements</h2>
        <ul className="doc-list">
          <li>
            <strong>Go 1.23 or newer</strong> (module target <code>go 1.23.0</code>).
          </li>
          <li>
            <strong>Telegram application API ID and hash</strong> from{' '}
            <a href="https://my.telegram.org/" target="_blank" rel="noreferrer">
              my.telegram.org
            </a>
            .
          </li>
          <li>
            A <strong>bot token</strong> from BotFather, or a <strong>user phone number</strong>{' '}
            for account login. Store all credentials outside source control.
          </li>
        </ul>
      </section>

      <section className="doc-section" id="installation">
        <h2>Installation</h2>
        <p>From a local checkout, replace <code>../gaespagram</code> with its path on disk:</p>
        <CodeBlock code={LOCAL_INSTALL_CMD} language="sh" label="Local replace setup" />
        <p className="spacer-top">
          Add your imports before running <code>go mod tidy</code>. To fetch from a private
          GitHub repository with Git authentication configured:
        </p>
        <CodeBlock code={PRIVATE_INSTALL_CMD} language="sh" label="Private module fetch" />
      </section>

      <section className="doc-section" id="bot-quickstart">
        <h2>Connect a bot and send a message</h2>
        <p>
          Export <code>TELEGRAM_API_ID</code>, <code>TELEGRAM_API_HASH</code>,{' '}
          <code>TELEGRAM_BOT_TOKEN</code>, and <code>TELEGRAM_TARGET</code> (for example, an
          accessible username like <code>@example</code>). A bot can only message accounts or
          chats where Telegram permits it.
        </p>
        <CodeBlock code={BOT_FULL_EXAMPLE} label="main.go" />
        <div className="callout">
          <strong>MTProto, not HTTP Bot API</strong>
          <p>
            <code>gaespagram</code> speaks Telegram’s binary MTProto API directly. Methods are
            called on <code>*telegram.Client</code> rather than sending JSON to{' '}
            <code>api.telegram.org</code>.
          </p>
        </div>
      </section>

      <section className="doc-section" id="auth">
        <h2>User authentication &amp; sessions</h2>
        <p>
          For user accounts, request a login code with <code>SendCode</code>, submit it via{' '}
          <code>SignIn</code>, and complete two-step verification with <code>CheckPassword</code>{' '}
          when required.
        </p>
        <CodeBlock code={USER_AUTH_EXAMPLE} label="User login flow" />
        <div className="callout callout-warn">
          <strong>AuthFile stores sensitive key material in plaintext</strong>
          <p>
            When <code>Options.AuthFile</code> is set, <code>Open</code> loads and validates the
            saved authorization key and salt, automatically selecting its saved test or production
            DC. Restrict file permissions and keep it out of version control. Calling{' '}
            <code>LogOut(ctx)</code> removes the configured auth file.
          </p>
        </div>
      </section>

      <section className="doc-section" id="targets">
        <h2>Peer targeting &amp; resolution rules</h2>
        <p>
          Most high-level methods accept targets as a username string, a numeric ID, a resolved
          TL peer, or an explicit helper from <code>telegram</code>:
        </p>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Helper / form</th>
                <th>Example</th>
                <th>Resolution behavior</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>
                  <code>telegram.Username(s)</code>
                </td>
                <td>
                  <code>"@example"</code>, <code>"me"</code>, <code>"self"</code>
                </td>
                <td>
                  Resolves public usernames via Telegram and caches the access hash in memory.{' '}
                  <code>me</code> and <code>self</code> resolve locally.
                </td>
              </tr>
              <tr>
                <td>
                  <code>telegram.PeerID(id)</code>
                </td>
                <td>
                  <code>123456</code>, <code>-98765</code>, <code>-1001234567890</code>
                </td>
                <td>
                  Uses Bot API convention: positive for users, negative for basic groups, and{' '}
                  <code>-1000000000000 - channelID</code> for channels/supergroups. Unknown user
                  or channel hashes return <code>telegram.ErrPeerNotCached</code>.
                </td>
              </tr>
              <tr>
                <td>
                  <code>telegram.InputPeer(p)</code>
                </td>
                <td>
                  <code>schema.TInputPeer</code>
                </td>
                <td>Passed directly without extra lookup or caching requirements.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section className="doc-section" id="context-conventions">
        <h2>Context usage</h2>
        <p>
          Standard high-level methods use <code>Options.RequestTimeout</code> (default{' '}
          <strong>30 seconds</strong>) and return package-owned Go types without taking a{' '}
          <code>context.Context</code>. Pass a <code>context.Context</code> only for file
          uploads/downloads (<code>UploadFile</code>, <code>DownloadFile</code>) and
          long-running update handlers (<code>RunHandlers</code>, <code>StartUpdateSync</code>).
        </p>
        <p>
          Cancellation stops waiting on the client side; it cannot undo an operation already
          received by Telegram.
        </p>
      </section>

      <section className="doc-section" id="options">
        <h2>
          <code>telegram.Options</code> reference
        </h2>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Field</th>
                <th>Type</th>
                <th>Default</th>
                <th>Description</th>
              </tr>
            </thead>
            <tbody>
              {CLIENT_OPTIONS.map((opt) => (
                <tr key={opt.field}>
                  <td>
                    <code>{opt.field}</code>
                  </td>
                  <td>
                    <code className="type-code">{opt.type}</code>
                  </td>
                  <td>
                    <span className="default-pill">{opt.defaultVal}</span>
                  </td>
                  <td>{opt.description}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <div className="page-next-row">
        <button
          type="button"
          className="btn btn-primary"
          onClick={() => onNavigate('reference')}
        >
          <span>Explore all API methods</span>
          <ArrowRightIcon size={15} />
        </button>
        <button
          type="button"
          className="btn btn-secondary"
          onClick={() => onNavigate('examples')}
        >
          Browse code examples
        </button>
      </div>
    </div>
  );
}
