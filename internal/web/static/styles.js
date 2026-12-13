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
