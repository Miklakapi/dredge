import { LitElement, html, css } from './lit-core.min.js'
import { request } from './api.js'
import { summarizeApps } from './findings.js'
import { appIcon } from './html.js'
import { controls, text } from './styles.js'
import './all-page.js'
import './app-menu.js'
import './app-page.js'
import './ignore-dialog.js'
import './login-form.js'
import './overview-page.js'
import './search-dialog.js'

// How often the page asks whether the scan has ended.
const scanCheck = 3000

// The part of the address after "#": overview, all, all/<view>, app/<name>
// or app/<name>/<view>/<search>.
function currentRoute() {
    const [page, ...parts] = location.hash.slice(1).split('/').map(decodeURIComponent)

    if (page === 'app') {
        const [name, view, query] = parts
        return { page, name, view, query }
    }

    return { page: page || 'overview', view: parts[0] }
}

const address = (...parts) => `#${parts.map(encodeURIComponent).join('/')}`

class DredgeApp extends LitElement {
    static properties = {
        data: { state: true },
        error: { state: true },
        loggedOut: { state: true },
        route: { state: true },
        menuOpen: { state: true },
    }

    static styles = [
        controls,
        text,
        css`
            :host {
                display: grid;
                grid-template-columns: 240px minmax(0, 1fr);
                grid-template-rows: minmax(0, 1fr);
                height: 100vh;
                height: 100dvh;
            }

            :host(.plain) {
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
                min-height: 320px;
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

            .menu {
                display: none;
            }

            p {
                padding: 24px;
            }

            @media (max-width: 800px) {
                :host {
                    grid-template-columns: minmax(0, 1fr);
                }

                main {
                    padding: 14px;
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
                    bottom: 12px;
                    left: 12px;
                }
            }
        `,
    ]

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
        this.addEventListener('go', ({ detail }) => this.go(detail))
        this.addEventListener('read', ({ detail }) => this.send('read', detail))
        this.addEventListener('restore', ({ detail }) => this.send('restore', detail))
        this.addEventListener('ignore', ({ detail }) => this.send('ignore', detail))
        this.addEventListener('ask-ignore', ({ detail }) => this.renderRoot.querySelector('ignore-dialog').open(detail))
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
            this.data = { ...data, apps: summarizeApps(data.findings, data.images, data.lastScan) }
            this.error = ''
            if (data.scanning) {
                this.timer = setTimeout(() => this.load(), scanCheck)
            }
        } catch (error) {
            this.error = `Cannot load the findings: ${error.message}`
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

    async logOut() {
        clearTimeout(this.timer)
        await fetch('api/logout', { method: 'POST' })
        this.data = null
        this.loggedOut = true
    }

    willUpdate() {
        this.classList.toggle('plain', this.loggedOut || !this.data || !!this.error)
    }

    render() {
        if (this.loggedOut) {
            return html`<login-form @login=${this.load}></login-form>`
        }

        if (this.error) {
            return html`<p class="critical">${this.error}</p>`
        }

        if (!this.data) {
            return html`<p class="muted">Loading…</p>`
        }

        const current = this.route.page === 'app' ? `app/${this.route.name}` : this.route.page

        return html`
            <app-menu class=${this.menuOpen ? 'open' : ''} .apps=${this.data.apps} .current=${current}></app-menu>
            <main>${this.renderPage()}</main>
            <button class="menu" @click=${() => (this.menuOpen = !this.menuOpen)}>☰ Apps</button>
            <ignore-dialog></ignore-dialog>
            <search-dialog .apps=${this.data.apps} .findings=${this.data.findings}></search-dialog>
        `
    }

    renderPage() {
        const { page, name } = this.route
        const app = page === 'app' && this.data.apps.find((app) => app.name === name)

        if (app) {
            const findings = this.data.findings.filter((finding) => finding.app === name)

            return html`
                ${this.renderHeader(name, appIcon(name))}
                <app-page class="page" .app=${app} .findings=${findings} .route=${this.route}></app-page>
            `
        }

        if (page === 'all') {
            return html`
                ${this.renderHeader('All findings')}
                <all-page class="page" .findings=${this.data.findings} .route=${this.route}></all-page>
            `
        }

        return html`
            ${this.renderHeader('Overview')}
            <overview-page class="page" .apps=${this.data.apps} .findings=${this.data.findings}></overview-page>
        `
    }

    renderHeader(title, icon = '') {
        const { scanning } = this.data

        return html`
            <header>
                ${icon}
                <h1>${title}</h1>
                <span class="actions">
                    ${this.renderLastScan()}
                    <button ?disabled=${scanning} @click=${() => this.send('scan')}>${scanning ? 'Scanning…' : 'Scan now'}</button>
                    <button @click=${this.logOut}>Log out</button>
                </span>
            </header>
        `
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
