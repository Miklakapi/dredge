import { LitElement, html, css } from './lit-core.min.js'
import { call } from './api.js'
import { emit } from './html.js'
import { controls, styleTag, text } from './styles.js'
import './copy-field.js'

styleTag(
    'dredge-app two-step-login',
    controls,
    text,
    css`
    & {
        display: flex;
        flex-direction: column;
        gap: 12px;
    }

    img {
        align-self: flex-start;
        border-radius: 8px;
    }
    `,
)

class TwoStepLogin extends LitElement {
    static properties = {
        enabled: { state: true },
        newSecret: { state: true },
        error: { state: true },
    }

    constructor() {
        super()
        this.enabled = null
        this.newSecret = null
        this.error = ''
    }

    // Password managers do not fill fields inside a shadow root.
    createRenderRoot() {
        return this
    }

    connectedCallback() {
        super.connectedCallback()
        this.load()
    }

    async load() {
        try {
            this.enabled = (await call('GET', 'totp')).enabled
        } catch (error) {
            this.error = `Cannot load the two-step login: ${error.message}`
        }
    }

    async askForSecret(event) {
        event.preventDefault()
        const fields = Object.fromEntries(new FormData(event.target))
        await this.change('Wrong password', async () => {
            this.newSecret = await call('POST', 'totp', fields)
        })
    }

    async turnOn(event) {
        event.preventDefault()
        const fields = Object.fromEntries(new FormData(event.target))
        await this.change('Wrong code', async () => {
            await call('POST', 'totp/enable', fields)
            this.newSecret = null
            // It logs the other devices out.
            emit(this, 'logged-out-others')
        })
    }

    async turnOff(event) {
        event.preventDefault()
        const fields = Object.fromEntries(new FormData(event.target))
        await this.change('Wrong password', () => call('DELETE', 'totp', fields))
    }

    // The server answers 400 to a wrong password or code, and tells itself about the rest.
    async change(wrong, request) {
        try {
            await request()
            this.error = ''
        } catch (error) {
            this.error = error.status === 400 ? wrong : error.message
            return
        }
        await this.load()
    }

    cancel() {
        this.newSecret = null
        this.error = ''
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''} ${this.renderState()}
        `
    }

    renderState() {
        if (this.enabled === null) {
            return ''
        }
        if (this.enabled) {
            return this.renderEnabled()
        }

        return this.newSecret ? this.renderNewSecret() : this.renderDisabled()
    }

    renderDisabled() {
        return html`
            <p class="muted">Asks also for a code from an authenticator app at every login.</p>
            <form @submit=${this.askForSecret}>
                ${this.renderPassword()}
                <button>Turn on</button>
            </form>
        `
    }

    renderNewSecret() {
        return html`
            <p class="muted">
                Scan the QR code with your authenticator app or type the secret into it, then enter the code it shows. There are no
                recovery codes. Your other devices will be logged out.
            </p>
            <img src=${this.newSecret.qr} alt="QR code of the secret" width="200" height="200" />
            <copy-field .value=${this.newSecret.secret} label="Secret"></copy-field>
            <form @submit=${this.turnOn}>
                <input name="code" inputmode="numeric" placeholder="Code from the app" autocomplete="one-time-code" required aria-label="Code" />
                <button>Confirm</button>
                <button type="button" @click=${this.cancel}>Cancel</button>
            </form>
        `
    }

    renderEnabled() {
        return html`
            <p class="muted">A code is asked for at every login. To turn it off, enter the password.</p>
            <form @submit=${this.turnOff}>
                ${this.renderPassword()}
                <button>Turn off</button>
            </form>
        `
    }

    renderPassword() {
        return html`<input name="password" type="password" placeholder="Password" autocomplete="current-password" required aria-label="Password" />`
    }
}

customElements.define('two-step-login', TwoStepLogin)
