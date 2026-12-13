import { LitElement, html, css } from './lit-core.min.js'
import { groupByCVE } from './findings.js'
import { request } from './api.js'
import { controls } from './styles.js'
import './finding-table.js'
import './login-form.js'

const views = {
    urgent: { label: 'Urgent', shows: (finding) => finding.urgent && !finding.ignored },
    all: { label: 'All', shows: (finding) => !finding.ignored },
    ignored: { label: 'Ignored', shows: (finding) => finding.ignored },
}

class DredgeApp extends LitElement {
    static properties = {
        lastScan: { state: true },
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

            header button {
                margin-left: auto;
            }
        `,
    ]

    constructor() {
        super()
        this.lastScan = null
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

    async load() {
        try {
            const response = await request('api/findings')
            this.loggedOut = response.status === 401
            if (this.loggedOut) {
                return
            }
            if (!response.ok) {
                throw new Error(await response.text())
            }

            const { lastScan, findings } = await response.json()
            this.lastScan = lastScan
            this.findings = findings
            this.error = ''
        } catch (error) {
            this.error = `Cannot load the findings: ${error.message}`
        }
    }

    async logOut() {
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

        return html`
            <header>
                <h1><img src="logo.svg" alt="" width="32" height="32" /> dredge</h1>
                ${this.renderLastScan()}
                <button @click=${this.logOut}>Log out</button>
            </header>
            <nav>${this.renderViews()} ${this.renderFilters()}</nav>
            <finding-table .rows=${this.rows()}></finding-table>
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
