import { LitElement, html, css } from './lit-core.min.js'
import { label } from './findings.js'
import { appIcon } from './html.js'
import { table, text } from './styles.js'

class AppsTable extends LitElement {
    static properties = {
        apps: { attribute: false },
    }

    static styles = [
        text,
        table,
        css`
            /* The name stays next to its icon. */
            td:first-child {
                white-space: nowrap;
            }
        `,
    ]

    render() {
        return html`
            <table>
                <thead>
                    <tr>
                        <th>Name</th>
                        <th>Urgent</th>
                        <th>Unread</th>
                        <th>Critical</th>
                        <th>High</th>
                        <th>Has a fix</th>
                        <th>No fix yet</th>
                    </tr>
                </thead>
                <tbody>
                    ${this.apps.map((app) => this.renderApp(app))}
                </tbody>
            </table>
        `
    }

    renderApp(app) {
        const count = (value) => value || html`<span class="muted">–</span>`
        const open = () => (location.hash = `app/${encodeURIComponent(app.name)}`)
        // An image that was not checked must not look clean.
        const clean = app.unchecked.length ? count(0) : html`<span class="ok">✓</span>`

        return html`
            <tr class="clickable" tabindex="0" @click=${open} @keydown=${(event) => event.key === 'Enter' && open()}>
                <td>
                    ${appIcon(app.name)} ${label(app.name)}
                    ${app.unchecked.length ? html`<span class="warning" title=${app.unchecked.join(', ')}>!</span>` : ''}
                </td>
                <td>${app.urgent ? html`<span class="badge">${app.urgent}</span>` : clean}</td>
                <td>${count(app.unread)}</td>
                <td class="critical">${count(app.critical)}</td>
                <td class="high">${count(app.high)}</td>
                <td>${count(app.fixable)}</td>
                <td class="muted">${count(app.unfixable)}</td>
            </tr>
        `
    }
}

customElements.define('apps-table', AppsTable)
