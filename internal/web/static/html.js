// Small pieces of markup that more components show.
import { html } from './lit-core.min.js'
import { isServer } from './findings.js'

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

// The first letter stays until, and unless, the picture loads. Servers have no pictures.
export const appIcon = (name) =>
    isServer(name)
        ? html`<span class="icon">▤</span>`
        : html`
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
