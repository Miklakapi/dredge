import { LitElement, html, css } from './lit-core.min.js'
import { copy } from './clipboard.js'
import { controls } from './styles.js'

// A text to take elsewhere, with a button that copies it.
class CopyField extends LitElement {
    static properties = {
        value: {},
        label: {},
        copied: { state: true },
    }

    static styles = [
        controls,
        css`
            :host {
                display: flex;
                align-items: center;
                gap: 6px;
                padding: 4px;
                border: 1px solid var(--border);
                border-radius: 8px;
                background: var(--surface);
            }

            input {
                flex: 1;
                min-width: 0;
                border: none;
                background: none;
                font-family: ui-monospace, monospace;
                font-size: 13px;
            }

            button {
                padding: 4px 10px;
                font-size: 13px;
            }
        `,
    ]

    constructor() {
        super()
        this.value = ''
        this.label = ''
        this.copied = false
    }

    async copy() {
        this.copied = await copy(this.value)
        setTimeout(() => (this.copied = false), 2000)
    }

    render() {
        return html`
            <input readonly .value=${this.value} aria-label=${this.label} />
            <button type="button" @click=${this.copy}>${this.copied ? 'Copied' : 'Copy'}</button>
        `
    }
}

customElements.define('copy-field', CopyField)
