import { LitElement, html, css } from './lit-core.min.js'
import { applyFilter, groupByCVE, severities, targets, views } from './findings.js'
import { emit } from './html.js'
import { controls } from './styles.js'

class FilterBar extends LitElement {
    static properties = {
        findings: { attribute: false }, // Everything the page is about.
        filter: { attribute: false },
    }

    static styles = [
        controls,
        css`
            :host {
                display: flex;
                flex-wrap: wrap;
                gap: 8px;
            }

            button[aria-pressed='true'] {
                border-color: var(--accent);
                color: var(--accent);
            }

            .read {
                margin-left: auto;
            }

            .break {
                flex-basis: 100%;
            }

            input {
                flex: 1;
                min-width: 180px;
            }
        `,
    ]

    render() {
        const unread = groupByCVE(applyFilter(this.findings, this.filter)).filter((row) => !row.seen)

        return html`
            ${Object.entries(views).map(([name, view]) => this.renderView(name, view))}
            <button class="read" ?disabled=${!unread.length} @click=${() => emit(this, 'read', targets(unread))}>
                Mark shown as read
            </button>
            <span class="break"></span>
            ${this.renderSelect('severity', [['', 'Any severity'], ...severities.map((name) => [name, name])])}
            ${this.renderSelect('fix', [['', 'Fix or not'], ['yes', 'Has a fix'], ['no', 'No fix yet']])}
            <input
                type="search"
                placeholder="Filter by CVE or package"
                .value=${this.filter.search}
                @input=${(event) => this.change('search', event.target.value)}
            />
        `
    }

    renderView(name, { label, shows }) {
        return html`
            <button aria-pressed=${this.filter.view === name} @click=${() => this.change('view', name)}>
                ${label} (${groupByCVE(this.findings.filter(shows)).length})
            </button>
        `
    }

    renderSelect(name, options) {
        return html`
            <select aria-label=${name} @change=${(event) => this.change(name, event.target.value)}>
                ${options.map(([value, label]) => html`<option value=${value} ?selected=${this.filter[name] === value}>${label}</option>`)}
            </select>
        `
    }

    change(name, value) {
        emit(this, 'filter', { ...this.filter, [name]: value })
    }
}

customElements.define('filter-bar', FilterBar)
