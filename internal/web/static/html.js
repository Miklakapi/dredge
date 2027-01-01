// Small pieces of markup that more components show.
import { html } from './lit-core.min.js'
import { isRepository, isServer } from './findings.js'
import { scopes } from './versions.js'

export const emit = (element, name, detail) =>
    element.dispatchEvent(new CustomEvent(name, { detail, bubbles: true, composed: true }))

// Clicking a row reads it, also through its CVE link. Buttons do their own thing,
// and selecting text to copy it is not a click on the row.
export function readRow(element, event, row) {
    if (row.seen || event.target.closest('button') || String(window.getSelection())) {
        return
    }

    emit(element, 'read', [{ app: row.app, cve: row.cve }])
}

export const severity = ({ severity, exploited }) => html`
    <span class="severity ${severity}">${severity}</span>
    ${exploited ? html`<span class="exploited">⚠ exploited</span>` : ''}
`

export const cveLink = ({ cve, url }) => html`<a href=${url} target="_blank" rel="noreferrer">${cve}</a>`

export const fix = ({ version, fixedIn }) => html`
    <span class="muted">${version}</span> → ${fixedIn || html`<span class="muted">no fix yet</span>`}
`

// The newer versions of one dependency of a repository, as a row of a table.
export const upgradeCells = (item) => {
    const { patch, minor, major } = scopes(item)
    const version = (value) => (value ? html`<b>${value}</b>` : html`<span class="muted">–</span>`)

    return html`
        <td>${item.current}</td>
        <td>${version(patch)}</td>
        <td>${version(minor)}</td>
        <td>${major ? html`<span class="pill major">major</span> ` : ''}${version(major)}</td>
    `
}

export const ignored = (ignore) => {
    if (!ignore) {
        return ''
    }

    const { reason, until, untilFix } = ignore
    // The ignore ends at midnight after its last day.
    const lastDay = until && new Date(new Date(until) - 1).toLocaleDateString()

    return html`
        <div class="muted">
            Ignored: ${reason}${lastDay ? `, until ${lastDay}` : ''}${untilFix ? ', until a fix appears' : ''}
        </div>
    `
}

// A branch of git, in the color of the text like the other signs.
const branch = html`
    <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
        <circle cx="6" cy="5" r="2.5" />
        <circle cx="6" cy="19" r="2.5" />
        <circle cx="18" cy="7" r="2.5" />
        <path d="M6 7.5v9M18 9.5c0 5-6 5-11.5 7.5" />
    </svg>
`

// Two units of a server rack, one above the other.
const rack = html`
    <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true">
        <rect x="3" y="3.5" width="18" height="7" rx="2" />
        <rect x="3" y="13.5" width="18" height="7" rx="2" />
        <path d="M7 7h.01M7 17h.01" stroke-linecap="round" stroke-width="3" />
    </svg>
`

// The first letter stays until, and unless, the picture loads. Servers and repositories
// have no pictures of their own.
export const appIcon = (name) => {
    if (isServer(name)) {
        return html`<span class="icon" title="Server">${rack}</span>`
    }
    if (isRepository(name)) {
        return html`<span class="icon" title="Repository">${branch}</span>`
    }

    return html`
        <span class="icon">
            ${name[0]}
            <img
                src=${name === 'dredge' ? 'logo.svg' : `api/icons/${encodeURIComponent(name)}`}
                alt=""
                @load=${({ target }) => target.parentElement.classList.add('loaded')}
                @error=${({ target }) => target.parentElement.classList.remove('loaded')}
            />
        </span>
    `
}
