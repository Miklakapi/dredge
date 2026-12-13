import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByPackage, noFilter, problem } from './findings.js'
import { text } from './styles.js'
import './filter-bar.js'
import './package-table.js'

class AppPage extends LitElement {
    static properties = {
        app: { attribute: false }, // As summarizeApps returns it.
        findings: { attribute: false }, // Of this app.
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
        // Every app starts with the same filters, a new scan of it keeps them.
        if (changed.has('app') && changed.get('app')?.name !== this.app.name) {
            this.filter = { ...noFilter }
        }
    }

    render() {
        return html`
            <div class="images">${this.app.images.map((image) => this.renderImage(image))}</div>
            <filter-bar
                .findings=${this.findings}
                .filter=${this.filter}
                @filter=${({ detail }) => (this.filter = detail)}
            ></filter-bar>
            <package-table
                .app=${this.app.name}
                .groups=${groupByPackage(applyFilter(this.findings, this.filter))}
            ></package-table>
        `
    }

    renderImage(image) {
        const found = problem(image)

        return html`<span class="image ${found ? 'problem' : ''}">${image.name}${found ? ` · ${found}` : ''}</span>`
    }
}

customElements.define('app-page', AppPage)
