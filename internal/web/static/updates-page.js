import { LitElement, html, css } from './lit-core.min.js'
import { label } from './findings.js'
import { appIcon } from './html.js'
import { cells, text } from './styles.js'
import { changesLink, scopes, shortName, summarizeVersions, tagOf } from './versions.js'

class UpdatesPage extends LitElement {
    static properties = {
        versions: { attribute: false },
        checked: {}, // When the registries were asked last, empty before the first time.
        showAll: { state: true },
    }

    static styles = [
        text,
        cells,
        css`
            :host {
                display: flex;
                flex-direction: column;
                gap: 12px;
                min-height: 0;
                overflow: auto;
            }

            h2 {
                margin: 6px 0 0;
                font-size: 15px;
            }

            .box {
                overflow: auto;
                border: 1px solid var(--border);
                border-radius: 12px;
                background: var(--surface);
            }

            .box.bad {
                border-color: var(--critical);
            }

            button.link {
                padding: 0;
                border: none;
                background: none;
                color: var(--accent);
                font: inherit;
                cursor: pointer;
            }

            .rest {
                margin: 0;
                padding: 0;
                text-align: left;
            }
        `,
    ]

    constructor() {
        super()
        this.showAll = false
    }

    render() {
        if (!this.checked) {
            return html`<p class="muted">Not checked yet. Press “Check for updates”.</p>`
        }

        const { floating, updates, unchecked, current } = summarizeVersions(this.versions)

        return html`
            ${floating.length ? this.renderFloating(floating) : ''}
            <h2>Updates available</h2>
            ${updates.length ? this.renderUpdates(updates) : html`<p class="muted rest">Nothing to update.</p>`}
            ${unchecked.length ? this.renderUnchecked(unchecked) : ''} ${this.renderCurrent(current)}
        `
    }

    renderFloating(rows) {
        return html`
            <h2 class="critical">Should not be like this</h2>
            <div class="box bad">
                <table>
                    <thead>
                        <tr><th>App</th><th>Image</th><th>Problem</th></tr>
                    </thead>
                    <tbody>
                        ${rows.map(
                            (row) => html`
                                <tr>
                                    <td>${this.app(row)}</td>
                                    <td>${shortName(row.image)}</td>
                                    <td>
                                        <span class="pill bad">${tagOf(row.image)}</span>
                                        <span class="muted">
                                            The tag says nothing about the version. Pin one, or updates cannot be seen.
                                            ${row.version ? `It runs ${row.version}.` : ''}
                                        </span>
                                    </td>
                                </tr>
                            `,
                        )}
                    </tbody>
                </table>
            </div>
        `
    }

    renderUpdates(rows) {
        return html`
            <div class="box">
                <table>
                    <thead>
                        <tr>
                            <th>App</th><th>Image</th><th>Now</th><th>Patch</th><th>Minor</th><th>Major</th><th>Changes</th>
                        </tr>
                    </thead>
                    <tbody>
                        ${rows.map((row) => this.renderUpdate(row))}
                    </tbody>
                </table>
            </div>
        `
    }

    renderUpdate(row) {
        const { patch, minor, major } = scopes(row)
        const version = (value) => (value ? html`<b>${value}</b>` : html`<span class="muted">–</span>`)

        return html`
            <tr>
                <td>${this.app(row)}</td>
                <td>${shortName(row.image)}</td>
                <td>${tagOf(row.image) || row.version}</td>
                <td>${version(patch)}</td>
                <td>${version(minor)}</td>
                <td>${major ? html`<span class="pill major">major</span> ` : ''}${version(major)}</td>
                <td>${this.changes(row)}</td>
            </tr>
        `
    }

    renderUnchecked(rows) {
        return html`
            <h2>Not checked</h2>
            <div class="box">
                <table>
                    <tbody>
                        ${rows.map(
                            (row) => html`
                                <tr>
                                    <td>${this.app(row)}</td>
                                    <td>${shortName(row.image)}${tagOf(row.image) ? `:${tagOf(row.image)}` : ''}</td>
                                    <td class="muted">${row.problem}</td>
                                </tr>
                            `,
                        )}
                    </tbody>
                </table>
            </div>
        `
    }

    renderCurrent(rows) {
        if (!rows.length) {
            return ''
        }

        return html`
            <p class="muted rest">
                ${rows.length} images are up to date.
                <button class="link" @click=${() => (this.showAll = !this.showAll)}>${this.showAll ? 'Hide' : 'Show all'}</button>
            </p>
            ${this.showAll
                ? html`
                      <div class="box">
                          <table>
                              <tbody>
                                  ${rows.map(
                                      (row) => html`
                                          <tr>
                                              <td>${this.app(row)}</td>
                                              <td>${shortName(row.image)}</td>
                                              <td class="muted">${tagOf(row.image) || row.version}</td>
                                          </tr>
                                      `,
                                  )}
                              </tbody>
                          </table>
                      </div>
                  `
                : ''}
        `
    }

    app(row) {
        return html`${appIcon(row.app)} ${label(row.app)}`
    }

    changes({ source }) {
        const link = changesLink(source)

        return link ? html`<a href=${link.url} target="_blank" rel="noreferrer">${link.label}</a>` : html`<span class="muted">no link</span>`
    }
}

customElements.define('updates-page', UpdatesPage)
