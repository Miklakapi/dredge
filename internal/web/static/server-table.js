import { LitElement, html, css } from './lit-core.min.js'
import { emit } from './html.js'
import { controls, table, text } from './styles.js'

class ServerTable extends LitElement {
    static properties = {
        servers: { attribute: false },
        editing: { state: true },
    }

    static styles = [
        controls,
        text,
        table,
        css`
            input {
                padding: 2px 8px;
                background: var(--background);
            }

            td {
                vertical-align: middle;
            }
        `,
    ]

    constructor() {
        super()
        this.editing = ''
    }

    save(event, name) {
        event.preventDefault()
        emit(this, 'move-server', { name, address: new FormData(event.target).get('address').trim() })
        this.editing = ''
    }

    remove(name) {
        if (confirm(`Remove ${name}? Its findings and ignores are removed too.`)) {
            emit(this, 'remove-server', name)
        }
    }

    render() {
        if (!this.servers.length) {
            return html`<p class="muted">No servers yet</p>`
        }

        return html`
            <table>
                <thead>
                    <tr>
                        <th>Server</th>
                        <th>Address</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.servers.map((server) => this.renderServer(server))}
                </tbody>
            </table>
        `
    }

    renderServer({ name, address }) {
        return html`
            <tr>
                <td>${name}</td>
                <td>
                    ${this.editing === name
                        ? html`
                              <form @submit=${(event) => this.save(event, name)}>
                                  <input name="address" .value=${address} required aria-label="Address of ${name}" />
                                  <button>Save</button>
                                  <button type="button" @click=${() => (this.editing = '')}>Cancel</button>
                              </form>
                          `
                        : address}
                </td>
                <td class="actions">
                    <button @click=${() => (this.editing = name)}>Change address</button>
                    <button @click=${() => this.remove(name)}>Remove</button>
                </td>
            </tr>
        `
    }
}

customElements.define('server-table', ServerTable)
