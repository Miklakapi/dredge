import { LitElement, html, css } from './lit-core.min.js'
import { controls } from './styles.js'

class LoginForm extends LitElement {
    static properties = {
        error: { state: true },
    }

    static styles = [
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
    ]

    constructor() {
        super()
        this.error = ''
    }

    async logIn(event) {
        event.preventDefault()
        const form = new FormData(event.target)

        try {
            const response = await fetch('api/login', { method: 'POST', body: JSON.stringify(Object.fromEntries(form)) })
            if (!response.ok) {
                this.error = await response.text()
                return
            }

            this.dispatchEvent(new CustomEvent('login'))
        } catch (error) {
            this.error = `Cannot log in: ${error.message}`
        }
    }

    render() {
        return html`
            <form @submit=${this.logIn}>
                <img src="logo.svg" alt="" width="96" height="96" />
                <h1>dredge</h1>
                <input name="username" placeholder="Username" autocomplete="username" required autofocus />
                <input name="password" type="password" placeholder="Password" autocomplete="current-password" required />
                ${this.error ? html`<p>${this.error}</p>` : ''}
                <button>Log in</button>
            </form>
        `
    }
}

customElements.define('login-form', LoginForm)
