import { LitElement, html, css } from './lit-core.min.js'
import { targets } from './findings.js'
import { emit } from './html.js'
import { controls, text } from './styles.js'

class IgnoreDialog extends LitElement {
    static properties = {
        request: { state: true },
    }

    static styles = [
        controls,
        text,
        css`
            dialog {
                width: min(360px, 90vw);
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
                color: var(--text);
            }

            dialog::backdrop {
                background: rgb(0 0 0 / 50%);
            }

            form {
                display: flex;
                flex-direction: column;
                gap: 12px;
            }

            h2 {
                margin: 0;
                font-size: 17px;
            }

            label {
                display: flex;
                flex-direction: column;
                gap: 4px;
            }

            label.inline {
                flex-direction: row;
                align-items: center;
                gap: 8px;
            }

            input {
                background: var(--background);
            }

            footer {
                display: flex;
                justify-content: flex-end;
                gap: 8px;
            }
        `,
    ]

    constructor() {
        super()
        this.request = null
    }

    async open(request) {
        this.request = request
        await this.updateComplete
        this.renderRoot.querySelector('form').reset()
        this.renderRoot.querySelector('dialog').showModal()
    }

    get busy() {
        return !!this.renderRoot.querySelector('dialog')?.open
    }

    close() {
        this.renderRoot.querySelector('dialog').close()
    }

    submit(event) {
        event.preventDefault()
        const form = new FormData(event.target)

        emit(this, 'ignore', {
            targets: targets(this.request.rows),
            reason: form.get('reason'),
            until: form.get('until'),
            untilFix: form.has('untilFix'),
        })
        this.close()
    }

    fixedReason() {
        return this.request.rows.length > 1 ? 'Some of these already have a fix.' : 'A fix is already there.'
    }

    render() {
        // A fix that is already there would end the ignore at once.
        const fixed = this.request?.rows.some((row) => row.fixedIn)

        return html`
            <dialog>
                <form @submit=${this.submit}>
                    <h2>${this.request?.title}</h2>
                    <label>Why <input name="reason" required autofocus /></label>
                    <label>Until, empty for no end <input name="until" type="date" /></label>
                    <label class="inline"><input name="untilFix" type="checkbox" ?disabled=${fixed} /> Only until a fix appears</label>
                    ${fixed ? html`<small class="muted">${this.fixedReason()}</small>` : ''}
                    <footer>
                        <button type="button" @click=${this.close}>Cancel</button>
                        <button>Ignore</button>
                    </footer>
                </form>
            </dialog>
        `
    }
}

customElements.define('ignore-dialog', IgnoreDialog)
