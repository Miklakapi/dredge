import { LitElement, html, css } from './lit-core.min.js'
import { call } from './api.js'
import { deviceName } from './device-name.js'
import { controls, table, text } from './styles.js'

// The devices that are logged in.
class DeviceTable extends LitElement {
    static properties = {
        devices: { state: true },
        error: { state: true },
    }

    static styles = [
        controls,
        text,
        table,
        css`
            :host {
                display: flex;
                flex-direction: column;
                align-items: flex-start;
                gap: 12px;
                overflow: visible;
                border: none;
                background: none;
            }

            table {
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
                /* Or the header covers the round corners. */
                overflow: hidden;
            }

            td {
                vertical-align: middle;
            }

            p {
                padding: 0;
            }
        `,
    ]

    constructor() {
        super()
        this.devices = []
        this.error = ''
    }

    connectedCallback() {
        super.connectedCallback()
        this.load()
    }

    async load() {
        try {
            this.devices = await call('GET', 'sessions')
        } catch (error) {
            this.error = `Cannot load the devices: ${error.message}`
        }
    }

    async logOut(path, question) {
        if (!confirm(question)) {
            return
        }

        try {
            await call('DELETE', path)
            this.error = ''
        } catch (error) {
            this.error = `Not logged out: ${error.message}`
        }
        await this.load()
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''}
            <table>
                <thead>
                    <tr>
                        <th>Device</th>
                        <th>Address</th>
                        <th>Active</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.devices.map((device) => this.renderDevice(device))}
                </tbody>
            </table>
            ${this.devices.length > 1
                ? html`<button @click=${() => this.logOut('sessions', 'Log out every device except this one?')}>
                      Log out all others
                  </button>`
                : ''}
        `
    }

    renderDevice({ id, userAgent, address, refreshed, current }) {
        const name = deviceName(userAgent)

        return html`
            <tr>
                <td>${name}</td>
                <td>${address}</td>
                <td>${new Date(refreshed).toLocaleString()}</td>
                <td class="actions">
                    ${current
                        ? html`<span class="muted">this device</span>`
                        : html`<button @click=${() => this.logOut(`sessions/${id}`, `Log out ${name}?`)}>Log out</button>`}
                </td>
            </tr>
        `
    }
}

customElements.define('device-table', DeviceTable)
