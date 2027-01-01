import { LitElement, html } from './lit-core.min.js'
import { call } from './api.js'
import { controls, editableList, text } from './styles.js'

class GitTokens extends LitElement {
    static properties = {
        addresses: { state: true },
        error: { state: true },
    }

    static styles = [controls, text, editableList]

    constructor() {
        super()
        this.addresses = []
        this.error = ''
    }

    connectedCallback() {
        super.connectedCallback()
        this.change(async () => {})
    }

    // change does something with the tokens and shows what there is after it.
    async change(action) {
        try {
            await action()
            this.addresses = await call('GET', 'git-tokens')
            this.error = ''
        } catch (error) {
            this.error = error.message
        }
    }

    save(event) {
        event.preventDefault()
        const form = event.target

        this.change(async () => {
            await call('POST', 'git-tokens', Object.fromEntries(new FormData(form)))
            form.reset()
        })
    }

    remove(address) {
        if (confirm(`Remove the token of ${address}? Private repositories under it cannot be read without it.`)) {
            this.change(() => call('DELETE', `git-tokens/${encodeURIComponent(address)}`))
        }
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''}
            ${this.addresses.length ? this.renderAddresses() : html`<p class="muted">No tokens</p>`}
            <form @submit=${this.save}>
                <input name="address" placeholder="Address, e.g. github.com" required aria-label="Address of the token" />
                <input name="token" type="password" autocomplete="off" placeholder="Token" required aria-label="Token" />
                <button>Save token</button>
            </form>
        `
    }

    renderAddresses() {
        return html`
            <table>
                <thead>
                    <tr>
                        <th>Token for</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.addresses.map(
                        (address) => html`
                            <tr>
                                <td>${address}</td>
                                <td class="actions"><button @click=${() => this.remove(address)}>Remove</button></td>
                            </tr>
                        `,
                    )}
                </tbody>
            </table>
        `
    }
}

customElements.define('git-tokens', GitTokens)
