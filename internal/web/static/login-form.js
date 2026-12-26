import { LitElement, html, css } from './lit-core.min.js'
import { call } from './api.js'
import { controls, styleTag } from './styles.js'

styleTag(
    'dredge-app login-form',
    controls,
    css`
    form {
        display: flex;
        flex-direction: column;
        gap: 12px;
        max-width: 320px;
        margin: 15vh auto 0;
        padding: 24px;
        border: 1px solid var(--border);
        border-radius: 12px;
        background: var(--surface);
    }

    img {
        align-self: center;
    }

    h1 {
        margin: 0;
        font-size: 22px;
        text-align: center;
    }

    input {
        background: var(--background);
    }

    p {
        margin: 0;
        color: var(--critical);
    }
    `,
)

// The first visit sets the password, the next ones ask for it.
const modes = {
    setup: { title: 'Set your password', button: 'Start', path: 'api/account' },
    login: { title: 'dredge', button: 'Log in', path: 'api/login' },
}

class LoginForm extends LitElement {
    static properties = {
        mode: { state: true },
        error: { state: true },
        codeRequired: { state: true },
    }

    constructor() {
        super()
        this.mode = ''
        this.error = ''
        this.codeRequired = false
    }

    connectedCallback() {
        super.connectedCallback()
        this.load()
    }

    async load() {
        try {
            const { ready } = await call('GET', 'account')
            this.mode = ready ? 'login' : 'setup'
        } catch (error) {
            this.error = `Cannot reach dredge: ${error.message}`
        }
    }

    // Password managers do not fill fields inside a shadow root.
    createRenderRoot() {
        return this
    }

    async submit(event) {
        event.preventDefault()
        const fields = Object.fromEntries(new FormData(event.target))

        if ('repeat' in fields && fields.repeat !== fields.password) {
            this.error = 'The passwords differ'
            return
        }

        // A plain fetch, so a wrong password is not sent twice.
        try {
            const response = await fetch(modes[this.mode].path, { method: 'POST', body: JSON.stringify(fields) })
            if (!response.ok) {
                await this.refused(response)
                return
            }

            this.dispatchEvent(new CustomEvent('login'))
        } catch (error) {
            this.error = `Cannot log in: ${error.message}`
        }
    }

    async refused(response) {
        const reason = (await response.text()).trim()
        if (reason === 'code required') {
            this.askForCode()
            return
        }

        this.error = response.status === 401 ? (reason === 'wrong code' ? 'Wrong code' : 'Wrong password') : reason

        // Somebody else may have set the password in the meantime.
        if (response.status === 409) {
            await this.load()
        }
    }

    // Asked for only after a good password, so after a reset the new one is already saved.
    askForCode() {
        this.mode = 'login'
        this.codeRequired = true
        this.error = ''
    }

    updated(changed) {
        if (changed.has('codeRequired') && this.codeRequired) {
            this.querySelector('[name=code]').focus()
        }
    }

    render() {
        if (!this.mode) {
            return this.error ? html`<p class="critical">${this.error}</p>` : ''
        }

        const { title, button } = modes[this.mode]
        const autocomplete = this.mode === 'setup' ? 'new-password' : 'current-password'

        return html`
            <form @submit=${this.submit}>
                <img src="logo.svg" alt="" width="96" height="96" />
                <h1>${title}</h1>
                <input name="password" type="password" placeholder="Password" autocomplete=${autocomplete} required autofocus />
                ${this.mode === 'setup'
                    ? html`<input name="repeat" type="password" placeholder="Repeat the password" autocomplete=${autocomplete} required />`
                    : ''}
                ${this.codeRequired ? this.renderCode() : ''}
                ${this.error ? html`<p>${this.error}</p>` : ''}
                <button>${button}</button>
            </form>
        `
    }

    renderCode() {
        return html`<input name="code" inputmode="numeric" placeholder="Code from the authenticator app" autocomplete="one-time-code" required />`
    }
}

customElements.define('login-form', LoginForm)
