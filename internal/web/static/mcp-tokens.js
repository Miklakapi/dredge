import { LitElement, html, css } from './lit-core.min.js'
import { call } from './api.js'
import { controls, table, text } from './styles.js'
import './copy-field.js'

class McpTokens extends LitElement {
    static properties = {
        tokens: { state: true },
        token: { state: true },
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
                text-align: left;
            }

            form {
                display: flex;
                gap: 8px;
            }

            input {
                flex: 1;
            }
        `,
    ]

    constructor() {
        super()
        this.tokens = []
        this.token = '' // The new one, shown only now.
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
            this.tokens = await call('GET', 'mcp-tokens')
            this.error = ''
        } catch (error) {
            this.error = error.message
        }
    }

    add(event) {
        event.preventDefault()
        const form = event.target

        this.change(async () => {
            this.token = (await call('POST', 'mcp-tokens', Object.fromEntries(new FormData(form)))).token
            form.reset()
        })
    }

    remove({ id, name }) {
        if (confirm(`Remove the token ${name}? The assistant using it stops working.`)) {
            this.change(async () => {
                await call('DELETE', `mcp-tokens/${id}`)
                // It may be the one still on the screen.
                this.token = ''
            })
        }
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''}
            ${this.tokens.length ? this.renderTokens() : html`<p class="muted">No tokens, no assistant can get in</p>`}
            <form @submit=${this.add}>
                <input name="name" placeholder="Name, e.g. laptop" required aria-label="Name of the token" />
                <button>Add token</button>
            </form>
            ${this.token
                ? html`
                      <p>Copy the token now, it is not shown again.</p>
                      <copy-field .value=${this.token} label="New token"></copy-field>
                  `
                : ''}
        `
    }

    renderTokens() {
        return html`
            <table>
                <thead>
                    <tr>
                        <th>Token</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.tokens.map(
                        (token) => html`
                            <tr>
                                <td>${token.name}</td>
                                <td class="actions"><button @click=${() => this.remove(token)}>Remove</button></td>
                            </tr>
                        `,
                    )}
                </tbody>
            </table>
        `
    }
}

customElements.define('mcp-tokens', McpTokens)
