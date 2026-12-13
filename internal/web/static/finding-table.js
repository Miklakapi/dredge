import { LitElement, html, css } from './lit-core.min.js'

// Drawing thousands of rows makes the page slow, search narrows them down.
const limit = 200

class FindingTable extends LitElement {
    static properties = {
        rows: { attribute: false },
    }

    static styles = css`
        :host {
            display: block;
            overflow-x: auto;
            border: 1px solid var(--border);
            border-radius: 12px;
            background: var(--surface);
        }

        table {
            width: 100%;
            border-collapse: collapse;
        }

        th,
        td {
            padding: 10px 12px;
            border-bottom: 1px solid var(--border);
            text-align: left;
            vertical-align: top;
        }

        th,
        .muted {
            color: var(--muted);
            font-weight: normal;
        }

        tr:last-child td {
            border-bottom: none;
        }

        a {
            color: var(--accent);
            white-space: nowrap;
        }

        .severity {
            font-weight: 600;
            text-transform: capitalize;
        }

        .critical {
            color: var(--critical);
        }

        .high {
            color: var(--high);
        }

        .medium {
            color: var(--medium);
        }

        .low,
        .negligible,
        .unknown {
            color: var(--low);
        }

        .exploited {
            display: block;
            color: var(--critical);
            font-size: 12px;
            white-space: nowrap;
        }

        p {
            margin: 0;
            padding: 16px;
            text-align: center;
        }
    `

    constructor() {
        super()
        this.rows = []
    }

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
                    </tr>
                </thead>
                <tbody>
                    ${this.rows.slice(0, limit).map((row) => this.renderRow(row))}
                </tbody>
            </table>
            ${this.rows.length > limit ? html`<p class="muted">${this.rows.length - limit} more, narrow the search.</p>` : ''}
        `
    }

    renderRow(row) {
        return html`
            <tr>
                <td>
                    <span class="severity ${row.severity}">${row.severity}</span>
                    ${row.exploited ? html`<span class="exploited">⚠ exploited</span>` : ''}
                </td>
                <td><a href=${row.url} target="_blank" rel="noreferrer">${row.cve}</a></td>
                <td title=${row.image}>${row.app}</td>
                <td>${row.packages.map((finding) => this.renderPackage(finding))}</td>
                <td class="muted">${new Date(row.firstSeen).toLocaleDateString()}</td>
            </tr>
        `
    }

    renderPackage({ package: name, version, fixedIn }) {
        return html`
            <div>${name} <span class="muted">${version}</span> → ${fixedIn || html`<span class="muted">no fix yet</span>`}</div>
        `
    }
}

customElements.define('finding-table', FindingTable)
