import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByPackage, isServer, label, noFilter, problem } from './findings.js'
import { emit } from './html.js'
import { controls, text } from './styles.js'
import { hasUpdate, newest, shortName, tagOf } from './versions.js'
import './filter-bar.js'
import './package-table.js'

class AppPage extends LitElement {
    static properties = {
        app: { attribute: false }, // As summarizeApps returns it.
        findings: { attribute: false }, // Of this app.
        route: { attribute: false },
        versions: { attribute: false }, // Of the images of this app.
        scanning: { type: Boolean },
        filter: { state: true },
    }

    static styles = [
        controls,
        text,
        css`
            :host {
                display: flex;
                flex-direction: column;
                gap: 12px;
                min-height: 0;
            }

            .images {
                display: flex;
                flex-wrap: wrap;
                align-items: center;
                gap: 8px;
            }

            .image {
                padding: 3px 10px;
                border: 1px solid var(--border);
                border-radius: 8px;
                font-size: 13px;
            }

            .image.problem {
                border-color: var(--high);
                color: var(--high);
            }

            .notice {
                display: flex;
                flex-wrap: wrap;
                align-items: center;
                gap: 6px 12px;
                padding: 10px 14px;
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
            }
        `,
    ]

    willUpdate(changed) {
        // Every visit starts with the same filters, unless the search asked for something.
        // A new scan of the app keeps them.
        if (changed.has('route')) {
            const { view, query } = this.route
            this.filter = query ? { ...noFilter, view, search: query } : { ...noFilter }
        }
    }

    render() {
        return html`
            ${this.versions.filter(hasUpdate).map((row) => this.renderUpdate(row))}
            <div class="images">
                ${isServer(this.app.name) ? this.renderServer() : this.app.images.map((image) => this.renderImage(image))}
            </div>
            <filter-bar
                .findings=${this.findings}
                .filter=${this.filter}
                @filter=${({ detail }) => (this.filter = detail)}
            ></filter-bar>
            <package-table
                .route=${this.route}
                .app=${this.app.name}
                .groups=${groupByPackage(applyFilter(this.findings, this.filter))}
            ></package-table>
        `
    }

    // The link to the page of the updates, which shows the ones of every app.
    renderUpdate(row) {
        const { version, kind } = newest(row)

        return html`
            <div class="notice">
                <span class="pill ${kind === 'major' ? 'major' : ''}">${kind}</span>
                <span><b>${shortName(row.image)}</b> ${tagOf(row.image) || row.version} → <b>${version}</b></span>
                <a href="#updates">All updates</a>
            </div>
        `
    }

    // A server that is off keeps its last result, so the date of it matters.
    renderServer() {
        const [scan] = this.app.images
        const found = scan && problem(scan)

        return html`
            <span class="image ${found ? 'problem' : ''}">${this.lastScanOf(scan)}</span>
            ${this.app.unreachable ? html`<span class="image">Did not answer the last time</span>` : ''}
            <button ?disabled=${this.scanning} @click=${() => emit(this, 'scan-server', label(this.app.name))}>
                Scan for CVEs
            </button>
            <button ?disabled=${this.scanning} @click=${() => emit(this, 'check-server', label(this.app.name))}>
                Check for updates
            </button>
        `
    }

    lastScanOf(scan) {
        if (!scan) {
            return 'Not scanned yet'
        }

        const when = new Date(scan.lastSeen).toLocaleString()
        if (scan.failed) {
            return `Scan failed ${when}`
        }

        return `Last scanned ${when}${scan.packages ? '' : ' · nothing recognized inside'}`
    }

    renderImage(image) {
        const found = problem(image)

        return html`<span class="image ${found ? 'problem' : ''}">${image.name}${found ? ` · ${found}` : ''}</span>`
    }
}

customElements.define('app-page', AppPage)
