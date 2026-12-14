import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByPackage, isServer, noFilter, problem } from './findings.js'
import { text } from './styles.js'
import './filter-bar.js'
import './package-table.js'

class AppPage extends LitElement {
    static properties = {
        app: { attribute: false }, // As summarizeApps returns it.
        findings: { attribute: false }, // Of this app.
        route: { attribute: false },
        filter: { state: true },
    }

    static styles = [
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

    // A server that is off keeps its last result, so the date of it matters.
    renderServer() {
        const [scan] = this.app.images
        if (!scan) {
            return html`<span class="image">Not scanned yet</span>`
        }

        const found = problem(scan)
        const when = new Date(scan.lastSeen).toLocaleString()

        return html`
            <span class="image ${found ? 'problem' : ''}">Last scanned ${when}${found ? ` · ${found}` : ''}</span>
        `
    }

    renderImage(image) {
        const found = problem(image)

        return html`<span class="image ${found ? 'problem' : ''}">${image.name}${found ? ` · ${found}` : ''}</span>`
    }
}

customElements.define('app-page', AppPage)
