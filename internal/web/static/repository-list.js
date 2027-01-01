import { LitElement, html } from './lit-core.min.js'
import { call } from './api.js'
import { emit } from './html.js'
import { controls, editableList, text } from './styles.js'

class RepositoryList extends LitElement {
    static properties = {
        repositories: { state: true },
        error: { state: true },
    }

    static styles = [controls, text, editableList]

    constructor() {
        super()
        this.repositories = []
        this.error = ''
    }

    connectedCallback() {
        super.connectedCallback()
        this.change(async () => {})
    }

    // change does something with the repositories and shows what there is after it.
    async change(action) {
        try {
            await action()
            this.repositories = await call('GET', 'repositories')
            this.error = ''
        } catch (error) {
            this.error = error.message
        }
    }

    add(event) {
        event.preventDefault()
        const form = event.target

        this.change(async () => {
            await call('POST', 'repositories', Object.fromEntries(new FormData(form)))
            form.reset()
            emit(this, 'changed')
        })
    }

    remove({ name }) {
        if (confirm(`Remove ${name}? Its findings and ignores are removed too.`)) {
            this.change(async () => {
                await call('DELETE', `repositories/${encodeURIComponent(name)}`)
                // A removed repository takes its findings with it.
                emit(this, 'changed')
            })
        }
    }

    render() {
        return html`
            ${this.error ? html`<p class="critical" role="alert">${this.error}</p>` : ''}
            ${this.repositories.length ? this.renderRepositories() : html`<p class="muted">No repositories yet</p>`}
            <form @submit=${this.add}>
                <input name="url" type="url" placeholder="https://github.com/owner/project" required aria-label="Address" />
                <input name="name" placeholder="Name, by default from the address" aria-label="Name" />
                <button>Add repository</button>
            </form>
        `
    }

    renderRepositories() {
        return html`
            <table>
                <thead>
                    <tr>
                        <th>Repository</th>
                        <th>Address</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    ${this.repositories.map(
                        (repository) => html`
                            <tr>
                                <td>${repository.name}</td>
                                <td>${repository.url}</td>
                                <td class="actions"><button @click=${() => this.remove(repository)}>Remove</button></td>
                            </tr>
                        `,
                    )}
                </tbody>
            </table>
        `
    }
}

customElements.define('repository-list', RepositoryList)
