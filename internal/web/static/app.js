import { LitElement, html, css } from './lit-core.min.js'
import { request } from './api.js'
import { download } from './download.js'
import { label, summarizeApps } from './findings.js'
import { appIcon } from './html.js'
import { controls, styleTag, text } from './styles.js'
import { countUpdates } from './versions.js'
import './all-page.js'
import './app-menu.js'
import './app-page.js'
import './ignore-dialog.js'
import './login-form.js'
import './overview-page.js'
import './search-dialog.js'
import './settings-page.js'
import './updates-page.js'

// How often the page asks whether the scan has ended.
const scanCheck = 3000

// The part of the address after "#": overview, all, all/<view>, updates, settings,
// app/<name> or app/<name>/<view>/<search>.
function currentRoute() {
    const [page, ...parts] = location.hash.slice(1).split('/').map(decodeURIComponent)

    if (page === 'app') {
        const [name, view, query] = parts
        return { page, name, view, query }
    }

    return { page: page || 'overview', view: parts[0] }
}

const address = (...parts) => `#${parts.map(encodeURIComponent).join('/')}`

styleTag(
    'dredge-app',
    controls,
    text,
    css`
    & {
        display: grid;
        grid-template-columns: 240px minmax(0, 1fr);
        grid-template-rows: minmax(0, 1fr);
        height: 100vh;
        height: 100dvh;
    }

    &.plain {
        display: block;
    }

    main {
        display: flex;
        flex-direction: column;
        gap: 14px;
        min-height: 0;
        padding: 20px 28px;
        overflow: auto;
    }

    main > * {
        flex: none;
    }

    /* The page takes what is left, so only its table scrolls. */
    main > .page {
        flex: 0 1 auto;
        min-height: 480px;
    }

    header {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 8px 12px;
    }

    h1 {
        margin: 0;
        font-size: 20px;
    }

    .actions {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 8px;
        margin-left: auto;
    }

    .stamps {
        display: flex;
        flex-direction: column;
        align-items: flex-end;
        font-size: 13px;
        line-height: 1.25;
    }

    .menu,
    .backdrop {
        display: none;
    }

    .error {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 12px;
        padding: 8px 12px;
        border: 1px solid var(--critical);
        border-radius: 8px;
    }

    &.plain .error {
        margin: 24px;
    }

    & > p {
        padding: 24px;
    }

    /* On a small screen the whole page scrolls, a table left with a few rows is no use. */
    @media (max-width: 800px), (max-height: 700px) {
        main > .page {
            flex: none;
            min-height: 0;
        }
    }

    @media (max-width: 800px) {
        & {
            grid-template-columns: minmax(0, 1fr);
        }

        main {
            padding: 14px;
            padding-top: max(14px, env(safe-area-inset-top));
            /* The button of the menu does not cover the end of the page. */
            padding-bottom: calc(70px + env(safe-area-inset-bottom));
        }

        .actions {
            width: 100%;
        }

        .stamps {
            flex-basis: 100%;
            align-items: flex-start;
        }

        .actions button {
            flex: 1;
            padding: 8px 6px;
            font-size: 13px;
            white-space: nowrap;
        }

        /* It is in the menu here. */
        .actions .logout {
            display: none;
        }

        app-menu {
            display: none;
            position: fixed;
            z-index: 2;
            inset: 0 auto 0 0;
            width: 240px;
        }

        app-menu.open {
            display: block;
        }

        .menu {
            display: block;
            position: fixed;
            z-index: 3;
            bottom: calc(12px + env(safe-area-inset-bottom));
            left: 12px;
        }

        .backdrop {
            display: block;
            position: fixed;
            z-index: 1;
            inset: 0;
            background: rgb(0 0 0 / 50%);
        }
    }
    `,
)

class DredgeApp extends LitElement {
    static properties = {
        data: { state: true },
        error: { state: true },
        loggedOut: { state: true },
        route: { state: true },
        menuOpen: { state: true },
    }

    constructor() {
        super()
        this.data = null
        this.error = ''
        this.loggedOut = false
        this.route = currentRoute()
        this.menuOpen = false
        this.navigate = () => {
            this.route = currentRoute()
            this.menuOpen = false
        }

        this.shortcut = (event) => {
            const ignoring = this.renderRoot.querySelector('ignore-dialog')?.busy
            if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k' && this.data && !ignoring) {
                event.preventDefault()
                this.search()
            }
        }

        this.addEventListener('search', () => this.search())
        this.addEventListener('changed', () => this.load())
        this.addEventListener('scan-server', ({ detail }) => this.send(`servers/${encodeURIComponent(detail)}/scan`))
        this.addEventListener('check-server', ({ detail }) => this.send(`servers/${encodeURIComponent(detail)}/check-updates`))
        this.addEventListener('scan-repository', ({ detail }) => this.send(`repositories/${encodeURIComponent(detail)}/scan`))
        this.addEventListener('check-repository', ({ detail }) => this.send(`repositories/${encodeURIComponent(detail)}/check-updates`))
        this.addEventListener('go', ({ detail }) => this.go(detail))
        this.addEventListener('read', ({ detail }) => this.send('read', detail))
        this.addEventListener('restore', ({ detail }) => this.send('restore', detail))
        this.addEventListener('ignore', ({ detail }) => this.send('ignore', detail))
        this.addEventListener('ask-ignore', ({ detail }) => this.renderRoot.querySelector('ignore-dialog').open(detail))
    }

    // The login form has to stay out of any shadow root, so this one has none either.
    createRenderRoot() {
        return this
    }

    connectedCallback() {
        super.connectedCallback()
        window.addEventListener('hashchange', this.navigate)
        window.addEventListener('keydown', this.shortcut)
        this.load()
    }

    disconnectedCallback() {
        window.removeEventListener('hashchange', this.navigate)
        window.removeEventListener('keydown', this.shortcut)
        clearTimeout(this.timer)
        super.disconnectedCallback()
    }

    search() {
        const dialog = this.renderRoot.querySelector('search-dialog')
        if (dialog && !dialog.busy) {
            dialog.open()
        }
    }

    go({ kind, app, view, query }) {
        const next = kind === 'app' ? address('app', app) : address('app', app, view, query)

        // The same result again should show it again, also after other filters were used.
        if (location.hash === next) {
            this.navigate()
        }
        location.hash = next
    }

    async load() {
        clearTimeout(this.timer)

        try {
            const response = await request('api/findings')
            this.loggedOut = response.status === 401
            if (this.loggedOut) {
                return
            }
            if (!response.ok) {
                throw new Error(await response.text())
            }

            const data = await response.json()
            const apps = summarizeApps(data)
            this.data = { ...data, apps }
            this.error = ''
            if (data.scanning || data.checking) {
                this.timer = setTimeout(() => this.load(), scanCheck)
            }
        } catch (error) {
            this.error = `Cannot load the findings: ${error.message}`
            // A running scan is still watched, the next try may succeed.
            if (this.data?.scanning || this.data?.checking) {
                this.timer = setTimeout(() => this.load(), scanCheck)
            }
        }
    }

    async send(action, body) {
        try {
            const response = await request(`api/${action}`, { method: 'POST', body: JSON.stringify(body) })
            if (!response.ok && response.status !== 401) {
                throw new Error(await response.text())
            }
        } catch (error) {
            this.error = `Not saved: ${error.message}`
            return
        }

        await this.load()
    }

    // exportCSV saves the findings of one app or server, or of all without a name.
    async exportCSV(app = '') {
        try {
            const response = await request(`api/export.csv?app=${encodeURIComponent(app)}`)
            this.loggedOut = response.status === 401
            if (this.loggedOut) {
                return
            }
            if (!response.ok) {
                throw new Error(await response.text())
            }

            const today = new Date().toLocaleDateString('sv') // YYYY-MM-DD.
            download(`dredge-${app ? `${label(app)}-` : ''}${today}.csv`, await response.blob())
        } catch (error) {
            this.error = `Not exported: ${error.message}`
        }
    }

    async logOut() {
        clearTimeout(this.timer)
        try {
            await fetch('api/logout', { method: 'POST' })
        } catch (error) {
            this.error = `Not logged out: ${error.message}`
            return
        }
        this.data = null
        this.loggedOut = true
    }

    willUpdate() {
        this.classList.toggle('plain', this.loggedOut || !this.data)
    }

    render() {
        if (this.loggedOut) {
            return html`<login-form @login=${this.load}></login-form>`
        }

        if (!this.data) {
            return this.error ? this.renderError() : html`<p class="muted">Loading…</p>`
        }

        const current = this.route.page === 'app' ? `app/${this.route.name}` : this.route.page

        return html`
            <app-menu
                class=${this.menuOpen ? 'open' : ''}
                .apps=${this.data.apps}
                .updates=${countUpdates(this.data.versions, this.data.serverUpdates, this.data.repositoryUpdates)}
                .current=${current}
                @logout=${this.logOut}
            ></app-menu>
            ${this.menuOpen ? html`<div class="backdrop" @click=${() => (this.menuOpen = false)}></div>` : ''}
            <main>${this.error ? this.renderError() : ''} ${this.renderPage()}</main>
            ${this.menuOpen ? '' : html`<button class="menu" @click=${() => (this.menuOpen = true)}>☰ Apps</button>`}
            <ignore-dialog></ignore-dialog>
            <search-dialog .apps=${this.data.apps} .findings=${this.data.findings}></search-dialog>
        `
    }

    renderError() {
        return html`
            <div class="error" role="alert">
                <span class="critical">${this.error}</span>
                <button @click=${this.load}>Retry</button>
            </div>
        `
    }

    renderPage() {
        const { page, name } = this.route
        const app = page === 'app' && this.data.apps.find((app) => app.name === name)

        if (app) {
            const findings = this.data.findings.filter((finding) => finding.app === name)

            return html`
                ${this.renderHeader(label(name), appIcon(name), this.renderExport(name))}
                <app-page
                    class="page"
                    .app=${app}
                    .findings=${findings}
                    .route=${this.route}
                    .versions=${this.data.versions.filter((row) => row.app === name)}
                    .repositoryUpdates=${this.data.repositoryUpdates.find((row) => row.app === name)}
                    ?scanning=${this.data.scanning || this.data.checking}
                ></app-page>
            `
        }

        if (page === 'settings') {
            return html`
                ${this.renderHeader('Settings')}
                <settings-page class="page" .apps=${this.data.apps}></settings-page>
            `
        }

        if (page === 'updates') {
            return html`
                ${this.renderHeader('Updates')}
                <updates-page
                    class="page"
                    .versions=${this.data.versions}
                    .serverUpdates=${this.data.serverUpdates}
                    .repositoryUpdates=${this.data.repositoryUpdates}
                    .checked=${this.data.updatesChecked}
                ></updates-page>
            `
        }

        if (page === 'all') {
            return html`
                ${this.renderHeader('All findings', '', this.renderExport())}
                <all-page class="page" .findings=${this.data.findings} .route=${this.route}></all-page>
            `
        }

        return html`
            ${this.renderHeader('Overview')}
            <overview-page
                class="page"
                .apps=${this.data.apps}
                .findings=${this.data.findings}
                .versions=${this.data.versions}
                .serverUpdates=${this.data.serverUpdates}
                .repositoryUpdates=${this.data.repositoryUpdates}
            ></overview-page>
        `
    }

    renderExport(app) {
        return html`<button @click=${() => this.exportCSV(app)}>Export CSV</button>`
    }

    renderHeader(title, icon = '', action = '') {
        const { scanning, checking } = this.data
        // One run at a time, so both wait while either goes.
        const busy = scanning || checking

        return html`
            <header>
                ${icon}
                <h1>${title}</h1>
                <span class="actions">
                    <span class="stamps">${this.renderLastScan()} ${this.renderLastCheck()}</span> ${action}
                    <button ?disabled=${busy} @click=${() => this.send('scan')}>
                        ${scanning ? 'Scanning…' : 'Scan for CVEs'}
                    </button>
                    <button ?disabled=${busy} @click=${() => this.send('check-updates')}>
                        ${checking ? 'Checking…' : 'Check for updates'}
                    </button>
                    <button class="logout" @click=${this.logOut}>Log out</button>
                </span>
            </header>
        `
    }

    renderLastCheck() {
        const { updatesChecked } = this.data

        return html`<span class="muted">
            ${updatesChecked ? `Updates checked ${new Date(updatesChecked).toLocaleString()}` : 'Updates not checked yet'}
        </span>`
    }

    renderLastScan() {
        if (!this.data.lastScan) {
            return html`<span class="muted">Not scanned yet</span>`
        }

        const { finished, images, failed } = this.data.lastScan

        return html`
            <span class="muted">Last scan ${new Date(finished).toLocaleString()}, ${images} images</span>
            ${failed ? html`<span class="critical">${failed} not scanned</span>` : ''}
        `
    }
}

customElements.define('dredge-app', DredgeApp)
