import { LitElement, html } from './lit-core.min.js'
import { targets } from './findings.js'
import { cveLink, emit, fix, ignored, readRow, severity } from './html.js'
import { controls, table, text } from './styles.js'

// Drawing thousands of rows makes the page slow, filters narrow them down.
const limit = 200

class FindingTable extends LitElement {
    static properties = {
        rows: { attribute: false },
    }

    static styles = [controls, text, table]

    render() {
        if (!this.rows.length) {
            return html`<p class="muted">Nothing here.</p>`
        }

        return html`
            <table>
                <thead>
                    <tr>
                        <th>Severity</th>
                        <th>CVE</th>
                        <th>App</th>
                        <th>Package → fix</th>
                        <th>First seen</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.rows.slice(0, limit).map((row) => this.renderRow(row))}
                </tbody>
            </table>
            ${this.rows.length > limit ? html`<p class="muted">${this.rows.length - limit} more, narrow the filters.</p>` : ''}
        `
    }

    renderRow(row) {
        const [action, label] = row.ignore ? ['restore', 'Restore'] : ['ask-ignore', 'Ignore']
        const detail = row.ignore ? targets([row]) : { title: `Ignore ${row.cve} in ${row.app}`, rows: [row] }

        return html`
            <tr
                class=${row.seen ? '' : 'unread'}
                tabindex=${row.seen ? -1 : 0}
                @click=${(event) => readRow(this, event, row)}
                @keydown=${(event) => event.key === 'Enter' && readRow(this, event, row)}
            >
                <td>${severity(row)}</td>
                <td>${cveLink(row)}</td>
                <td title=${row.image}>${row.app}</td>
                <td>
                    ${row.packages.map((finding) => html`<div>${finding.package} ${fix(finding)}</div>`)}
                    ${ignored(row.ignore)}
                </td>
                <td class="muted">${new Date(row.firstSeen).toLocaleDateString()}</td>
                <td class="actions"><button @click=${() => emit(this, action, detail)}>${label}</button></td>
            </tr>
        `
    }
}

customElements.define('finding-table', FindingTable)
