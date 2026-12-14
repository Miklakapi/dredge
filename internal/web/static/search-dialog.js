import { LitElement, html, css } from './lit-core.min.js'
import { label, search } from './findings.js'
import { appIcon, emit } from './html.js'
import { text } from './styles.js'

class SearchDialog extends LitElement {
    static properties = {
        apps: { attribute: false },
        findings: { attribute: false },
        query: { state: true },
        selected: { state: true },
    }

    static styles = [
        text,
        css`
            dialog {
                width: min(560px, 90vw);
                margin-top: 12vh;
                padding: 0;
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
                color: var(--text);
            }

            dialog::backdrop {
                background: rgb(0 0 0 / 55%);
            }

            input {
                box-sizing: border-box;
                width: 100%;
                padding: 14px 16px;
                border: none;
                border-bottom: 1px solid var(--border);
                outline: none;
                background: transparent;
                color: inherit;
                font: inherit;
            }

            ul {
                max-height: 50vh;
                margin: 0;
                padding: 6px 0;
                overflow: auto;
                list-style: none;
            }

            li {
                display: flex;
                align-items: center;
                gap: 10px;
                padding: 8px 16px;
                cursor: pointer;
            }

            li[aria-selected='true'] {
                background: color-mix(in srgb, var(--accent) 16%, transparent);
            }

            .label {
                flex: 1;
            }
        `,
    ]

    constructor() {
        super()
        this.query = ''
        this.selected = 0
    }

    async open() {
        this.query = ''
        this.selected = 0
        await this.updateComplete
        this.renderRoot.querySelector('dialog').showModal()
        this.renderRoot.querySelector('input').focus()
    }

    get busy() {
        return !!this.renderRoot.querySelector('dialog')?.open
    }

    close() {
        this.renderRoot.querySelector('dialog').close()
    }

    updated() {
        this.renderRoot.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
    }

    render() {
        const hits = search(this.apps, this.findings, this.query)

        return html`
            <dialog @click=${(event) => event.target.tagName === 'DIALOG' && this.close()}>
                <input
                    placeholder="Search apps, packages, CVEs…"
                    aria-label="Search"
                    .value=${this.query}
                    @input=${(event) => {
                        this.query = event.target.value
                        this.selected = 0
                    }}
                    @keydown=${(event) => this.press(event, hits)}
                />
                <ul role="listbox">
                    ${hits.map((hit, index) => this.renderHit(hit, index))}
                    ${hits.length ? '' : html`<li class="muted">Nothing found</li>`}
                </ul>
            </dialog>
        `
    }

    renderHit(hit, index) {
        return html`
            <li
                role="option"
                aria-selected=${index === this.selected}
                @mousemove=${() => (this.selected = index)}
                @click=${() => this.choose(hit)}
            >
                ${appIcon(hit.app)}
                <span class="label">${hit.label} ${hit.kind === 'app' ? '' : html`<span class="muted">in ${label(hit.app)}</span>`}</span>
                <span class="muted">${hit.kind}</span>
            </li>
        `
    }

    press(event, hits) {
        const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
        if (step && hits.length) {
            event.preventDefault()
            this.selected = (this.selected + step + hits.length) % hits.length
        }
        if (event.key === 'Enter' && hits[this.selected]) {
            event.preventDefault()
            this.choose(hits[this.selected])
        }
    }

    choose(hit) {
        this.close()
        emit(this, 'go', hit)
    }
}

customElements.define('search-dialog', SearchDialog)
