import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByCVE, noFilter, sortRows } from './findings.js'
import { controls, text } from './styles.js'
import './filter-bar.js'
import './finding-table.js'

const pageSize = 100

class AllPage extends LitElement {
    static properties = {
        findings: { attribute: false },
        route: { attribute: false },
        filter: { state: true },
        sort: { state: true },
        page: { state: true },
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

            /* The table shrinks, so the pager below it stays on screen. */
            finding-table {
                flex: 0 1 auto;
            }

            footer {
                display: flex;
                justify-content: flex-end;
                align-items: center;
                gap: 10px;
            }
        `,
    ]

    willUpdate(changed) {
        if (changed.has('route')) {
            this.filter = { ...noFilter, view: this.route.view || noFilter.view }
            this.sort = { by: 'severity', reversed: false }
            this.page = 0
        }
    }

    updated(changed) {
        if (changed.has('page') || changed.has('filter') || changed.has('sort')) {
            const table = this.renderRoot.querySelector('finding-table')
            table.scrollTop = 0
            // Where the whole page scrolls, back to the first row.
            if (changed.get('page') !== undefined) {
                table.scrollIntoView({ block: 'nearest' })
            }
        }
    }

    render() {
        const rows = sortRows(groupByCVE(applyFilter(this.findings, this.filter)), this.sort)
        const pages = Math.max(1, Math.ceil(rows.length / pageSize))
        // Reading or ignoring rows can remove the page that was open.
        const page = Math.min(this.page, pages - 1)

        return html`
            <filter-bar .findings=${this.findings} .filter=${this.filter} @filter=${this.changeFilter}></filter-bar>
            <finding-table
                .rows=${rows.slice(page * pageSize, (page + 1) * pageSize)}
                .sort=${this.sort}
                @sort=${this.changeSort}
            ></finding-table>
            <footer>
                <span class="muted">${rows.length.toLocaleString()} shown</span>
                <button ?disabled=${page === 0} @click=${() => (this.page = page - 1)}>‹ Previous</button>
                <span class="muted">${page + 1} / ${pages}</span>
                <button ?disabled=${page + 1 >= pages} @click=${() => (this.page = page + 1)}>Next ›</button>
            </footer>
        `
    }

    changeFilter({ detail }) {
        this.filter = detail
        this.page = 0
    }

    // A second click on the same column turns the order around.
    changeSort({ detail }) {
        this.sort = { by: detail, reversed: this.sort.by === detail && !this.sort.reversed }
        this.page = 0
    }
}

customElements.define('all-page', AllPage)
