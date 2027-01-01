import { LitElement, html, css } from './lit-core.min.js'
import { request } from './api.js'
import { isRepository, isServer } from './findings.js'
import { emit } from './html.js'
import { controls, styleTag, text } from './styles.js'
import './copy-field.js'
import './device-table.js'
import './git-tokens.js'
import './icon-table.js'
import './mcp-tokens.js'
import './repository-list.js'
import './server-table.js'
import './two-step-login.js'

styleTag(
    'dredge-app settings-page',
    controls,
    text,
    css`
    & {
        display: flex;
        flex-direction: column;
        gap: 12px;
        max-width: 760px;
    }

    h2 {
        margin: 10px 0 0;
        font-size: 15px;
    }

    p {
        margin: 0;
    }

    server-table,
    icon-table,
    copy-field,
    repository-list,
    git-tokens,
    mcp-tokens,
    two-step-login,
    device-table {
        flex: none;
    }

    form {
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
    }

    input {
        flex: 1;
        min-width: 160px;
    }
    `,
)

class SettingsPage extends LitElement {
    static properties = {
        apps: { attribute: false },
        icons: { state: true },
        servers: { state: true },
        publicKey: { state: true },
        error: { state: true },
        refreshing: { state: true },
    }

    constructor() {
        super()
        this.apps = []
        this.icons = []
        this.servers = []
        this.publicKey = ''
        this.error = ''
        this.refreshing = false
        this.addEventListener('move-server', ({ detail: { name, address } }) =>
            this.send('PUT', `api/servers/${encodeURIComponent(name)}`, { address }),
        )
        this.addEventListener('remove-server', ({ detail }) => this.send('DELETE', `api/servers/${encodeURIComponent(detail)}`))
        this.addEventListener('remove-icon', ({ detail }) => this.changeIcon(detail, { method: 'DELETE' }))
        this.addEventListener('logged-out-others', () => this.querySelector('device-table').load())
    }

    // Password managers do not fill fields inside a shadow root.
    createRenderRoot() {
        return this
    }

    connectedCallback() {
        super.connectedCallback()
        this.load()
        this.loadIcons()
    }

    async load() {
        try {
            const response = await request('api/servers')
            if (!response.ok) {
                throw new Error(await response.text())
            }

            const { servers, publicKey } = await response.json()
            Object.assign(this, { servers, publicKey })
        } catch (error) {
            this.error = `Cannot load the servers: ${error.message}`
        }
    }

    async loadIcons() {
        try {
            const response = await request('api/icons')
            if (!response.ok) {
                throw new Error(await response.text())
            }
            this.icons = await response.json()
        } catch (error) {
            this.error = `Cannot load your icons: ${error.message}`
        }
    }

    // Tells whether it was saved, so the form keeps what was not.
    async send(method, path, body) {
        try {
            const response = await request(path, { method, body: JSON.stringify(body) })
            if (!response.ok) {
                throw new Error(await response.text())
            }
        } catch (error) {
            this.error = `Not saved: ${error.message}`
            return false
        }

        this.error = ''
        await this.load()
        // A removed server takes its findings with it.
        emit(this, 'changed')
        return true
    }

    // Run on a server with dredge-probe, it lets the key in.
    get command() {
        return this.publicKey && `sudo dredge-probe set-key "${this.publicKey}"`
    }

    async refreshIcons() {
        this.refreshing = true
        try {
            const response = await request('api/icons/refresh', { method: 'POST' })
            if (!response.ok) {
                throw new Error(await response.text())
            }
            // The pictures already on the page are shown again only after a reload.
            location.reload()
        } catch (error) {
            this.error = `Icons not refreshed: ${error.message}`
            this.refreshing = false
        }
    }

    async changeIcon(app, options) {
        try {
            const response = await request(`api/icons/${encodeURIComponent(app)}`, options)
            if (!response.ok) {
                throw new Error(await response.text())
            }
            location.reload()
        } catch (error) {
            this.error = `Icon not saved: ${error.message}`
        }
    }

    addIcon(event) {
        event.preventDefault()
        const values = new FormData(event.target)

        this.changeIcon(values.get('app').trim(), { method: 'PUT', body: values.get('icon') })
    }

    async add(event) {
        event.preventDefault()
        const form = event.target
        const values = new FormData(form)

        const saved = await this.send('POST', 'api/servers', {
            name: values.get('name').trim(),
            address: values.get('address').trim(),
        })
        if (saved) {
            form.reset()
        }
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''}
            <h2>Servers</h2>
            <server-table .servers=${this.servers}></server-table>
            <form @submit=${this.add}>
                <input name="name" placeholder="Name, e.g. raspberry" required aria-label="Name" />
                <input name="address" placeholder="Address, e.g. 192.168.1.47" required aria-label="Address" />
                <button>Add server</button>
            </form>

            <h2>Key of dredge</h2>
            <p class="muted">
                Run this once on every server with <b>dredge-probe</b>, it lets dredge in. The key is public, the private
                one never leaves dredge.
            </p>
            <copy-field .value=${this.command} label="Command which lets dredge in"></copy-field>

            <h2>Repositories</h2>
            <p class="muted">Projects whose dependencies dredge is to check.</p>
            <repository-list></repository-list>

            <h2>Git tokens</h2>
            <p class="muted">
                For private repositories, read only access is enough. A token is used for every repository whose address
                starts like it, the longest match wins.
            </p>
            <git-tokens></git-tokens>

            <h2>App icons</h2>
            <p class="muted">Downloads the icons of all apps again, without a scan.</p>
            <div>
                <button ?disabled=${this.refreshing} @click=${this.refreshIcons}>
                    ${this.refreshing ? 'Refreshing…' : 'Refresh icons'}
                </button>
            </div>

            <h2>Your icons</h2>
            <p class="muted">For apps without an icon, or with a wrong one. SVG or PNG, up to 1 MiB.</p>
            <icon-table .apps=${this.icons}></icon-table>
            <form @submit=${this.addIcon}>
                <input name="app" list="apps" placeholder="Name of the app" required aria-label="Name of the app" />
                <input name="icon" type="file" accept=".svg,.png" required aria-label="Icon" />
                <button>Add icon</button>
            </form>
            <h2>MCP tokens</h2>
            <p class="muted">For assistants that read the findings at <b>${location.origin}/mcp</b>, they change nothing.</p>
            <mcp-tokens></mcp-tokens>

            <h2>Two-step login</h2>
            <two-step-login></two-step-login>

            <h2>Logged in devices</h2>
            <device-table></device-table>

            <datalist id="apps">
                ${this.apps
                    .filter(({ name }) => !isServer(name) && !isRepository(name) && name !== 'dredge')
                    .map(({ name }) => html`<option value=${name}></option>`)}
            </datalist>
        `
    }
}

customElements.define('settings-page', SettingsPage)
