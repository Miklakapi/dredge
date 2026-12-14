import { LitElement, html, css } from './lit-core.min.js'
import { appIcon, emit } from './html.js'
import { controls, table, text } from './styles.js'

class IconTable extends LitElement {
    static properties = {
        apps: { attribute: false },
    }

    static styles = [
        controls,
        text,
        table,
        css`
            td {
                vertical-align: middle;
            }

            .icon {
                margin-right: 8px;
            }
        `,
    ]

    remove(app) {
        if (confirm(`Remove your icon of ${app}?`)) {
            emit(this, 'remove-icon', app)
        }
    }

    render() {
        if (!this.apps.length) {
            return html`<p class="muted">No icons of your own yet</p>`
        }

        return html`
            <table>
                <thead>
                    <tr>
                        <th>App</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.apps.map(
                        (app) => html`
                            <tr>
                                <td>${appIcon(app)} ${app}</td>
                                <td class="actions"><button @click=${() => this.remove(app)}>Remove</button></td>
                            </tr>
                        `,
                    )}
                </tbody>
            </table>
        `
    }
}

customElements.define('icon-table', IconTable)
