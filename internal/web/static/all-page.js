import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByCVE, noFilter } from './findings.js'
import './filter-bar.js'
import './finding-table.js'

class AllPage extends LitElement {
    static properties = {
        findings: { attribute: false },
        view: {}, // The view to start with.
        filter: { state: true },
    }

    static styles = css`
        :host {
            display: flex;
            flex-direction: column;
            gap: 12px;
            min-height: 0;
        }
    `

    willUpdate(changed) {
        if (changed.has('view')) {
            this.filter = { ...noFilter, view: this.view }
        }
    }

    render() {
        return html`
            <filter-bar
                .findings=${this.findings}
                .filter=${this.filter}
                @filter=${({ detail }) => (this.filter = detail)}
            ></filter-bar>
            <finding-table .rows=${groupByCVE(applyFilter(this.findings, this.filter))}></finding-table>
        `
    }
}

customElements.define('all-page', AllPage)
