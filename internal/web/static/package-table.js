import { LitElement, html, css } from './lit-core.min.js'
import { label, targets } from './findings.js'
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
                        <th>Image</th>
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
                <td class="muted">${group.images.join(', ')}</td>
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

        return html`
            <tr
                class="cve ${finding.seen ? '' : 'unread'}"
                tabindex=${finding.seen ? -1 : 0}
                @click=${(event) => readRow(this, event, finding)}
                @keydown=${(event) => event.key === 'Enter' && readRow(this, event, finding)}
            >
                <td>${cveLink(finding)} ${ignored(finding.ignore)}</td>
                <td class="muted">first seen ${new Date(finding.firstSeen).toLocaleDateString()}</td>
                <td class="muted">${finding.fixedIn ? `fixed in ${finding.fixedIn}` : 'no fix yet'}</td>
                <td>${severity(finding)}</td>
                <td class="actions"><button @click=${() => emit(this, name, detail)}>${caption}</button></td>
            </tr>
        `
    }

    renderMore(count) {
        return html`<tr><td colspan="5" class="muted">${count} more, narrow the filters.</td></tr>`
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
