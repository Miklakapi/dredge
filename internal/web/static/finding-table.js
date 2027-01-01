import { LitElement, html, css } from './lit-core.min.js'
import { label, targets } from './findings.js'
import { appIcon, cveLink, emit, fix, ignored, readRow, severity } from './html.js'
import { controls, table, text } from './styles.js'

const columns = [
    ['severity', 'Severity'],
    ['cve', 'CVE'],
    ['app', 'Where'],
    ['package', 'Package → fix'],
    ['date', 'First seen'],
]

class FindingTable extends LitElement {
    static properties = {
        rows: { attribute: false },
        sort: { attribute: false },
    }

    static styles = [
        controls,
        text,
        table,
        css`
            th button {
                padding: 0;
                border: none;
                background: none;
                color: inherit;
            }

            th button:not(:disabled):hover {
                background: none;
                color: var(--text);
            }

            /* A phone is too narrow for the columns, so each finding is a card. */
            @media (max-width: 800px) {
                table,
                thead,
                tbody {
                    display: block;
                }

                thead tr {
                    display: flex;
                    flex-wrap: wrap;
                    gap: 4px 14px;
                    padding: 8px 12px;
                    border-bottom: 1px solid var(--border);
                    font-size: 13px;
                }

                th {
                    position: static;
                    padding: 0;
                    border: none;
                }

                th:empty {
                    display: none;
                }

                tbody tr {
                    display: flex;
                    flex-wrap: wrap;
                    align-items: center;
                    gap: 4px 12px;
                    padding: 10px 12px;
                    border-bottom: 1px solid var(--border);
                }

                tbody tr:last-child {
                    border-bottom: none;
                }

                tr.unread {
                    box-shadow: inset 3px 0 var(--accent);
                }

                td,
                tr.unread td:first-child {
                    padding: 0;
                    border: none;
                    box-shadow: none;
                }

                /* The package gets a line of its own, above the rest about the finding. */
                .of-package {
                    order: 1;
                    flex-basis: 100%;
                    overflow-wrap: anywhere;
                }

                .of-where,
                .of-date,
                .actions {
                    order: 2;
                }

                .of-date {
                    font-size: 13px;
                }

                .actions {
                    width: auto;
                    margin-left: auto;
                }
            }
        `,
    ]

    render() {
        if (!this.rows.length) {
            return html`<p class="muted">Nothing here.</p>`
        }

        return html`
            <table>
                <thead>
                    <tr>
                        ${columns.map(([name, label]) => this.renderHeader(name, label))}
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.rows.map((row) => this.renderRow(row))}
                </tbody>
            </table>
        `
    }

    renderHeader(name, label) {
        const active = this.sort.by === name

        return html`
            <th aria-sort=${active ? (this.sort.reversed ? 'ascending' : 'descending') : 'none'}>
                <button @click=${() => emit(this, 'sort', name)}>${label} ${active ? (this.sort.reversed ? '↑' : '↓') : ''}</button>
            </th>
        `
    }

    renderRow(row) {
        const [action, caption] = row.ignore ? ['restore', 'Restore'] : ['ask-ignore', 'Ignore']
        const detail = row.ignore ? targets([row]) : { title: `Ignore ${row.cve} in ${label(row.app)}`, rows: [row] }

        return html`
            <tr
                class=${row.seen ? '' : 'unread'}
                tabindex=${row.seen ? -1 : 0}
                @click=${(event) => readRow(this, event, row)}
                @keydown=${(event) => event.key === 'Enter' && readRow(this, event, row)}
            >
                <td>${severity(row)}</td>
                <td>${cveLink(row)}</td>
                <td class="of-where" title=${row.image}>${appIcon(row.app)} ${label(row.app)}</td>
                <td class="of-package">
                    ${row.packages.map((finding) => html`<div>${finding.package} ${fix(finding)}</div>`)}
                    ${ignored(row.ignore)}
                </td>
                <td class="of-date muted">${new Date(row.firstSeen).toLocaleDateString()}</td>
                <td class="actions"><button @click=${() => emit(this, action, detail)}>${caption}</button></td>
            </tr>
        `
    }
}

customElements.define('finding-table', FindingTable)
