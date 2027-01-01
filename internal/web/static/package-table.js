import { LitElement, html, css } from './lit-core.min.js'
import { isRepository, isServer, label, targets } from './findings.js'
import { cveLink, emit, ignored, readRow, severity } from './html.js'
import { controls, table, text } from './styles.js'

// CVEs shown of one opened package.
const limit = 100

class PackageTable extends LitElement {
    static properties = {
        app: {},
        route: { attribute: false },
        groups: { attribute: false },
        open: { state: true },
    }

    static styles = [
        controls,
        text,
        table,
        css`
            .cve td:first-child {
                padding-left: 36px;
            }

            .cve {
                background: var(--background);
            }

            /* The images are named above the table, and a phone has no room for them. */
            @media (max-width: 800px) {
                .image-column {
                    display: none;
                }

                table {
                    font-size: 13px;
                }

                th,
                td {
                    padding: 8px 6px;
                }

                /* Only a long name of a package breaks. */
                td:first-child {
                    overflow-wrap: anywhere;
                }

                .cve td:first-child {
                    padding-left: 18px;
                }

                .actions button {
                    padding: 2px 6px;
                }
            }
        `,
    ]

    constructor() {
        super()
        this.open = new Set()
    }

    willUpdate(changed) {
        // What the search found is shown opened.
        if (changed.has('route')) {
            this.open = new Set(this.route.query ? this.groups.map((group) => group.name) : [])
        }
    }

    render() {
        if (!this.groups.length) {
            return html`<p class="muted">Nothing here.</p>`
        }

        return html`
            <table>
                <thead>
                    <tr>
                        <th>Package → fix</th>
                        ${this.hasImages ? html`<th class="image-column">Image</th>` : ''}
                        <th>CVEs</th>
                        <th>Worst</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.groups.map((group) => this.renderGroup(group))}
                </tbody>
            </table>
        `
    }

    // Servers and repositories have no images, the column would only repeat the name.
    get hasImages() {
        return !isServer(this.app) && !isRepository(this.app)
    }

    renderGroup(group) {
        const open = this.open.has(group.name)

        return html`
            <tr
                class="clickable ${group.unread ? 'unread' : ''}"
                tabindex="0"
                aria-expanded=${open}
                @click=${(event) => this.toggle(event, group.name)}
                @keydown=${(event) => event.key === 'Enter' && this.toggle(event, group.name)}
            >
                <td>
                    ${open ? '▾' : '▸'} <b>${group.name}</b> <span class="muted">${group.versions.join(', ')}</span>
                    ${this.renderFix(group)}
                </td>
                ${this.hasImages ? html`<td class="image-column muted">${group.images.join(', ')}</td>` : ''}
                <td>
                    ${group.findings.length}
                    ${group.unread ? html`<span class="muted">(${group.unread} unread)</span>` : ''}
                </td>
                <td>${severity(group)}</td>
                <td class="actions">${this.renderGroupAction(group)}</td>
            </tr>
            ${open ? group.findings.slice(0, limit).map((finding) => this.renderFinding(finding)) : ''}
            ${open && group.findings.length > limit ? this.renderMore(group.findings.length - limit) : ''}
        `
    }

    // CVEs of a package are often fixed in different versions, then no single one can be named.
    renderFix({ fixes, fixable, findings }) {
        if (!fixable) {
            return html`→ <span class="muted">no fix yet</span>`
        }
        if (fixes.length === 1 && fixable === findings.length) {
            return html`→ ${fixes[0]}`
        }

        return html`<span class="muted">· ${fixable} of ${findings.length} have a fix</span>`
    }

    renderGroupAction({ name, findings }) {
        const all = findings.every((finding) => finding.ignore)
        const action = all
            ? () => emit(this, 'restore', targets(findings))
            : () => emit(this, 'ask-ignore', { title: `Ignore ${findings.length} CVEs of ${name} in ${label(this.app)}`, rows: findings })

        return html`<button @click=${action}>${all ? 'Restore all' : 'Ignore all'}</button>`
    }

    renderFinding(finding) {
        const [name, caption] = finding.ignore ? ['restore', 'Restore'] : ['ask-ignore', 'Ignore']
        const detail = finding.ignore
            ? targets([finding])
            : { title: `Ignore ${finding.cve} in ${label(this.app)}`, rows: [finding] }

        const firstSeen = html`<span class="muted">first seen ${new Date(finding.firstSeen).toLocaleDateString()}</span>`

        return html`
            <tr
                class="cve ${finding.seen ? '' : 'unread'}"
                tabindex=${finding.seen ? -1 : 0}
                @click=${(event) => readRow(this, event, finding)}
                @keydown=${(event) => event.key === 'Enter' && readRow(this, event, finding)}
            >
                <td>${cveLink(finding)} ${this.hasImages ? '' : firstSeen} ${ignored(finding.ignore)}</td>
                ${this.hasImages ? html`<td class="image-column">${firstSeen}</td>` : ''}
                <td class="muted">${finding.fixedIn ? `fixed in ${finding.fixedIn}` : 'no fix yet'}</td>
                <td>${severity(finding)}</td>
                <td class="actions"><button @click=${() => emit(this, name, detail)}>${caption}</button></td>
            </tr>
        `
    }

    renderMore(count) {
        return html`<tr><td colspan=${this.hasImages ? 5 : 4} class="muted">${count} more, narrow the filters.</td></tr>`
    }

    toggle(event, name) {
        if (event.target.closest('button')) {
            return
        }

        const open = new Set(this.open)
        open.delete(name) || open.add(name)
        this.open = open
    }
}

customElements.define('package-table', PackageTable)
