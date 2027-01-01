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
        transition:
            background-color 120ms,
            border-color 120ms,
            transform 80ms;
    }

    button,
    select {
        cursor: pointer;
    }

    button:not(:disabled):hover,
    select:hover {
        border-color: var(--accent);
        background-color: color-mix(in srgb, var(--accent) 12%, var(--surface));
    }

    button:not(:disabled):active {
        transform: translateY(1px);
    }

    button:disabled {
        cursor: default;
        opacity: 0.5;
    }

    input:hover {
        border-color: var(--muted);
    }

    :focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: 2px;
    }

    /* The arrow of the system sits against the edge, so it is drawn here. */
    select {
        appearance: none;
        padding-right: 36px;
        background-image: linear-gradient(45deg, transparent 50%, var(--muted) 50%),
            linear-gradient(135deg, var(--muted) 50%, transparent 50%);
        background-position:
            right 18px center,
            right 13px center;
        background-size: 5px 5px;
        background-repeat: no-repeat;
    }
`

// For components rendered in light DOM, which have no :host to keep their styles to.
export function styleTag(tag, ...styles) {
    const sheet = new CSSStyleSheet()
    sheet.replaceSync(`${tag} { ${styles.join('\n')} }`)
    document.adoptedStyleSheets.push(sheet)
}

export const text = css`
    a {
        color: var(--accent);
        white-space: nowrap;
    }

    .muted {
        color: var(--muted);
    }

    .severity {
        font-weight: 600;
        text-transform: capitalize;
    }

    .critical {
        color: var(--critical);
    }

    .high {
        color: var(--high);
    }

    .medium {
        color: var(--medium);
    }

    .low,
    .negligible,
    .unknown {
        color: var(--low);
    }

    .exploited {
        color: var(--critical);
        font-size: 12px;
        white-space: nowrap;
    }

    .ok {
        color: var(--ok);
    }

    .warning {
        color: var(--high);
        font-weight: 700;
    }

    .badge {
        padding: 0 8px;
        border-radius: 99px;
        background: color-mix(in srgb, var(--critical) 22%, transparent);
        color: var(--critical);
        font-size: 12px;
        font-weight: 600;
    }

    .pill {
        padding: 0 8px;
        border-radius: 99px;
        background: color-mix(in srgb, var(--accent) 22%, transparent);
        color: var(--accent);
        font-size: 12px;
        font-weight: 600;
        white-space: nowrap;
    }

    .pill.major {
        background: color-mix(in srgb, var(--high) 22%, transparent);
        color: var(--high);
    }

    .pill.bad {
        background: color-mix(in srgb, var(--critical) 22%, transparent);
        color: var(--critical);
    }

    .icon {
        display: inline-grid;
        flex: none;
        place-items: center;
        width: 22px;
        height: 22px;
        vertical-align: middle;
        border-radius: 6px;
        background: var(--border);
        font-size: 12px;
        font-weight: 700;
        text-transform: uppercase;
    }

    .icon img {
        display: none;
        width: 100%;
        height: 100%;
        object-fit: contain;
    }

    .icon.loaded {
        background: none;
        font-size: 0;
    }

    .icon.loaded img {
        display: block;
    }

    /* Black logos would disappear on the dark background. */
    @media (prefers-color-scheme: dark) {
        .icon img {
            filter: drop-shadow(0 0 1px rgb(255 255 255 / 70%));
        }
    }
`

// The rows and cells of a table, for a component that holds more than one.
export const cells = css`
    table {
        width: 100%;
        border-collapse: separate;
        border-spacing: 0;
    }

    th,
    td {
        padding: 10px 12px;
        border-bottom: 1px solid var(--border);
        text-align: left;
        vertical-align: top;
    }

    th {
        position: sticky;
        /* Or the pictures in the rows come over it. */
        z-index: 1;
        top: 0;
        background: var(--surface);
        color: var(--muted);
        font-weight: normal;
        white-space: nowrap;
    }

    tbody tr {
        transition: background-color 120ms;
    }

    tbody tr:hover {
        background: color-mix(in srgb, var(--accent) 8%, transparent);
    }

    tbody tr:last-child td {
        border-bottom: none;
    }

    tr.unread,
    tr.clickable {
        cursor: pointer;
    }

    td:first-child {
        box-shadow: inset 3px 0 transparent;
        transition: box-shadow 200ms;
    }

    tr.unread td:first-child {
        box-shadow: inset 3px 0 var(--accent);
    }

    .actions {
        width: 1%;
        text-align: right;
        white-space: nowrap;
    }

    .actions button {
        padding: 2px 10px;
        font-size: 13px;
    }

    p {
        margin: 0;
        padding: 16px;
        text-align: center;
    }
`

// A table that scrolls by itself, so the header and what is around it stay in place.
export const table = [
    css`
        :host {
            display: block;
            min-height: 0;
            overflow: auto;
            border: 1px solid var(--border);
            border-radius: 12px;
            background: var(--surface);
        }
    `,
    cells,
]

// A table with a form under it, which change what is in the table.
export const editableList = [
    cells,
    css`
        :host {
            display: flex;
            flex: none;
            flex-direction: column;
            gap: 12px;
        }

        table {
            border: 1px solid var(--border);
            border-radius: 12px;
            background: var(--surface);
            /* Or the header covers the round corners. */
            overflow: hidden;
        }

        td {
            vertical-align: middle;
        }

        p {
            padding: 0;
            text-align: left;
        }

        form {
            display: flex;
            flex-wrap: wrap;
            gap: 8px;
        }

        input {
            flex: 1;
            min-width: 160px;
        }

        td {
            overflow-wrap: anywhere;
        }

        td.actions {
            overflow-wrap: normal;
        }
    `,
]
