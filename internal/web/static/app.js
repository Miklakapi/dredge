import { LitElement, html, css } from './lit-core.min.js'
import { groupByCVE } from './findings.js'
import { request } from './api.js'
import { controls } from './styles.js'
import './finding-table.js'
import './ignore-dialog.js'
import './login-form.js'

const views = {
    urgent: { label: 'Urgent', shows: (finding) => finding.urgent && !finding.ignore },
    unread: { label: 'Unread', shows: (finding) => !finding.seen && !finding.ignore },
    all: { label: 'All', shows: (finding) => !finding.ignore },
    ignored: { label: 'Ignored', shows: (finding) => finding.ignore },
}

// How often the page asks whether the scan has ended.
const scanCheck = 3000

class DredgeApp extends LitElement {
    static properties = {
        lastScan: { state: true },
        scanning: { state: true },
        findings: { state: true },
        error: { state: true },
        loggedOut: { state: true },
        view: { state: true },
        app: { state: true },
        search: { state: true },
    }

    static styles = [
        controls,
        css`
            :host {
                display: block;
                max-width: 1100px;
                margin: 0 auto;
                padding: 24px 16px;
            }

            header {
                display: flex;
                flex-wrap: wrap;
                align-items: baseline;
                gap: 4px 16px;
            }

            h1 {
                margin: 0;
                font-size: 22px;
            }

            h1 img {
                vertical-align: middle;
            }

            .muted {
                color: var(--muted);
            }

            .failed {
                color: var(--critical);
            }

            nav {
                display: flex;
                flex-wrap: wrap;
                gap: 8px;
                margin: 16px 0;
            }

            button[aria-pressed='true'] {
                border-color: var(--accent);
                color: var(--accent);
            }

            input {
                flex: 1;
                min-width: 180px;
            }

            header .actions {
                display: flex;
                gap: 8px;
                margin-left: auto;
            }
        `,
    ]

    constructor() {
        super()
        this.lastScan = null
        this.scanning = false
        this.findings = null
        this.error = ''
        this.loggedOut = false
        this.view = 'urgent'
        this.app = ''
        this.search = ''
    }

    connectedCallback() {
        super.connectedCallback()
        this.load()
    }

    disconnectedCallback() {
        clearTimeout(this.timer)
        super.disconnectedCallback()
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

            const { lastScan, scanning, findings } = await response.json()
            this.lastScan = lastScan
            this.scanning = scanning
            if (scanning) {
                this.timer = setTimeout(() => this.load(), scanCheck)
            }
            this.findings = findings
            this.error = ''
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
        this.findings = null
        this.loggedOut = true
    }

    render() {
        if (this.loggedOut) {
            return html`<login-form @login=${this.load}></login-form>`
        }

        if (this.error) {
            return html`<p class="failed">${this.error}</p>`
        }

        if (!this.findings) {
            return html`<p class="muted">Loading…</p>`
        }

        const rows = this.rows()
        const unread = rows.filter((row) => !row.seen).map(({ app, cve }) => ({ app, cve }))

        return html`
            <header>
                <h1><img src="logo.svg" alt="" width="32" height="32" /> dredge</h1>
                ${this.renderLastScan()}
                <span class="actions">
                    <button ?disabled=${this.scanning} @click=${() => this.send('scan')}>
                        ${this.scanning ? 'Scanning…' : 'Scan now'}
                    </button>
                    <button @click=${this.logOut}>Log out</button>
                </span>
            </header>
            <nav>
                ${this.renderViews()} ${this.renderFilters()}
                <button ?disabled=${!unread.length} @click=${() => this.send('read', unread)}>Mark shown as read</button>
            </nav>
            <finding-table
                .rows=${rows}
                @read=${({ detail: { app, cve } }) => this.send('read', [{ app, cve }])}
                @ignore=${({ detail }) => this.renderRoot.querySelector('ignore-dialog').open(detail)}
                @restore=${({ detail: { app, cve } }) => this.send('restore', { app, cve })}
            ></finding-table>
            <ignore-dialog @ignore=${({ detail }) => this.send('ignore', detail)}></ignore-dialog>
        `
    }

    renderLastScan() {
        if (!this.lastScan) {
            return html`<span class="muted">Not scanned yet</span>`
        }

        const { finished, images, failed } = this.lastScan

        return html`
            <span class="muted">Last scan ${new Date(finished).toLocaleString()}, ${images} images</span>
            ${failed ? html`<span class="failed">${failed} not scanned</span>` : ''}
        `
    }

    renderViews() {
        return Object.entries(views).map(
            ([name, view]) => html`
                <button aria-pressed=${this.view === name} @click=${() => (this.view = name)}>
                    ${view.label} (${groupByCVE(this.findings.filter(view.shows)).length})
                </button>
            `,
        )
    }

    renderFilters() {
        const apps = [...new Set(this.findings.map((finding) => finding.app))]

        return html`
            <select aria-label="App" @change=${(event) => (this.app = event.target.value)}>
                <option value="">All apps</option>
                ${apps.map((app) => html`<option ?selected=${app === this.app}>${app}</option>`)}
            </select>
            <input
                type="search"
                placeholder="Search CVE or package"
                .value=${this.search}
                @input=${(event) => (this.search = event.target.value)}
            />
        `
    }

    rows() {
        const search = this.search.trim().toLowerCase()

        return groupByCVE(
            this.findings.filter(
                (finding) =>
                    views[this.view].shows(finding) &&
                    (!this.app || finding.app === this.app) &&
                    `${finding.cve} ${finding.package}`.toLowerCase().includes(search),
            ),
        )
    }
}

customElements.define('dredge-app', DredgeApp)
