import { css } from './lit-core.min.js'

export const controls = css`
    button,
    select,
    input {
        padding: 6px 12px;
        border: 1px solid var(--border);
        border-radius: 8px;
        background: var(--surface);
        color: inherit;
        font: inherit;
    }

    button {
        cursor: pointer;
    }
`
