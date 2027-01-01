import { LitElement, html, css } from './lit-core.min.js'
import { groupByCVE, views } from './findings.js'
import { text } from './styles.js'
import { countUpdates } from './versions.js'
import './apps-table.js'

const cards = [
    { view: 'exploited', label: 'Actively exploited', color: 'critical' },
    { view: 'urgent', label: 'Urgent', color: 'high' },
    { view: 'unread', label: 'Unread', color: '' },
    { view: 'updates', label: 'Updates available', color: 'accent' },
    { view: 'all', label: 'All findings', color: 'muted' },
]

class OverviewPage extends LitElement {
    static properties = {
        apps: { attribute: false },
        findings: { attribute: false },
        versions: { attribute: false },
        serverUpdates: { attribute: false },
        repositoryUpdates: { attribute: false },
    }

    static styles = [
        text,
        css`
            :host {
                display: flex;
                flex-direction: column;
                gap: 12px;
                min-height: 0;
            }

            .cards {
                display: grid;
                grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
                gap: 12px;
            }

            .cards a {
                padding: 12px 16px;
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
                color: var(--muted);
                text-decoration: none;
                transition: border-color 120ms;
            }

            .cards a:hover {
                border-color: var(--accent);
            }

            b {
                display: block;
                color: var(--text);
                font-size: 28px;
                line-height: 1.2;
            }

            b.critical {
                color: var(--critical);
            }

            b.high {
                color: var(--high);
            }

            b.muted {
                color: var(--muted);
            }

            b.accent {
                color: var(--accent);
            }

            h2 {
                margin: 10px 0 0;
                font-size: 15px;
            }
        `,
    ]

    render() {
        return html`
            <div class="cards">${cards.map((card) => this.renderCard(card))}</div>
            <h2>What to update</h2>
            <apps-table .apps=${this.apps}></apps-table>
        `
    }

    renderCard({ view, label, color }) {
        const updates = view === 'updates'
        const count = updates
            ? countUpdates(this.versions, this.serverUpdates, this.repositoryUpdates)
            : groupByCVE(this.findings.filter(views[view].shows)).length

        return html`<a href=${updates ? '#updates' : `#all/${view}`}>${label}<b class=${color}>${count.toLocaleString()}</b></a>`
    }
}

customElements.define('overview-page', OverviewPage)
