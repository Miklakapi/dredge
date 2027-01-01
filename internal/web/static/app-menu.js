import { LitElement, html, css } from './lit-core.min.js'
import { isRepository, isServer, label } from './findings.js'
import { appIcon, emit } from './html.js'
import { text } from './styles.js'

// The key that opens the search, as this computer calls it.
const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘K' : 'Ctrl K'

class AppMenu extends LitElement {
    static properties = {
        apps: { attribute: false },
        updates: { type: Number }, // How many images have a newer version.
        current: {},
    }

    static styles = [
        text,
        css`
            :host {
                display: block;
                padding: 12px 8px;
                overflow: auto;
                border-right: 1px solid var(--border);
                background: var(--background);
            }

            .brand {
                display: flex;
                align-items: center;
                gap: 8px;
                padding: 4px 8px 14px;
                font-size: 20px;
                font-weight: 700;
            }

            h2 {
                margin: 0;
                padding: 14px 8px 4px;
                color: var(--muted);
                font-size: 11px;
                font-weight: normal;
                letter-spacing: 0.08em;
                text-transform: uppercase;
            }

            a,
            button {
                display: flex;
                align-items: center;
                gap: 10px;
                padding: 6px 8px;
                border-radius: 8px;
                color: inherit;
                text-align: left;
                text-decoration: none;
                transition: background-color 120ms;
            }

            button {
                width: 100%;
                border: none;
                background: none;
                font: inherit;
                cursor: pointer;
            }

            a:hover,
            button:hover {
                background: var(--surface);
            }

            a[aria-current='page'] {
                background: color-mix(in srgb, var(--accent) 16%, transparent);
            }

            a.gone {
                opacity: 0.45;
            }

            .name {
                flex: 1;
                overflow: hidden;
                text-overflow: ellipsis;
            }

            /* On a wide screen it is at the top of the page. */
            .logout {
                display: none;
            }

            @media (max-width: 800px) {
                :host {
                    padding-top: max(12px, env(safe-area-inset-top));
                    /* The button of the menu does not cover the last entry. */
                    padding-bottom: calc(70px + env(safe-area-inset-bottom));
                }

                .logout {
                    display: flex;
                    margin-top: 14px;
                }
            }

            .dot {
                width: 7px;
                height: 7px;
                border-radius: 50%;
                background: var(--accent);
            }
        `,
    ]

    render() {
        return html`
            <div class="brand"><img src="logo.svg" alt="" width="28" height="28" /> dredge</div>
            ${this.renderPage('overview', '⌂', 'Overview')} ${this.renderPage('all', '≡', 'All findings')}
            ${this.renderPage('updates', '↑', 'Updates', this.updates)}
            <button @click=${() => emit(this, 'search')}>
                <span class="icon">⌕</span><span class="name">Search</span><span class="muted">${shortcut}</span>
            </button>
            ${this.renderPage('settings', '⚙', 'Settings')}
            ${this.renderGroup('Apps', this.apps.filter((app) => !isServer(app.name) && !isRepository(app.name)))}
            ${this.renderGroup('Servers', this.apps.filter((app) => isServer(app.name)))}
            ${this.renderGroup('Repositories', this.apps.filter((app) => isRepository(app.name)))}
            <button class="logout" @click=${() => emit(this, 'logout')}>
                <span class="icon">⎋</span><span class="name">Log out</span>
            </button>
        `
    }

    renderPage(page, glyph, label, count = 0) {
        return html`
            <a href="#${page}" aria-current=${this.current === page ? 'page' : 'false'}>
                <span class="icon">${glyph}</span><span class="name">${label}</span>
                ${count ? html`<span class="pill">${count}</span>` : ''}
            </a>
        `
    }

    renderGroup(title, apps) {
        return apps.length ? html`<h2>${title}</h2>${apps.map((app) => this.renderApp(app))}` : ''
    }

    renderApp({ name, gone, unchecked, updates, urgent, unreadUrgent }) {
        return html`
            <a
                class=${gone ? 'gone' : ''}
                title=${gone ? 'Not running anymore' : label(name)}
                href="#app/${encodeURIComponent(name)}"
                aria-current=${this.current === `app/${name}` ? 'page' : 'false'}
            >
                ${appIcon(name)}<span class="name">${label(name)}</span>
                ${updates ? html`<span class="muted" title="Update available">↑</span>` : ''}
                ${unchecked.length ? html`<span class="warning" title=${unchecked.join(', ')}>!</span>` : ''}
                ${unreadUrgent ? html`<span class="dot" title="Unread urgent findings"></span>` : ''}
                ${urgent ? html`<span class="badge">${urgent}</span>` : unchecked.length ? '' : html`<span class="ok">✓</span>`}
            </a>
        `
    }
}

customElements.define('app-menu', AppMenu)
