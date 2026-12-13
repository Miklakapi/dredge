const severities = ['critical', 'high', 'medium', 'low', 'negligible', 'unknown']

// One row for a CVE of an app, however many packages it is in. The worst ones come first.
export function groupByCVE(findings) {
    const rows = new Map()

    for (const finding of findings) {
        const key = `${finding.app} ${finding.cve}`
        const row = rows.get(key) ?? { ...finding, packages: [] }

        row.exploited ||= finding.exploited
        row.seen &&= finding.seen
        row.severity = severities[Math.min(rank(row), rank(finding))]
        row.packages.push(finding)
        rows.set(key, row)
    }

    return [...rows.values()].sort(
        (a, b) =>
            b.exploited - a.exploited ||
            rank(a) - rank(b) ||
            a.app.localeCompare(b.app) ||
            a.cve.localeCompare(b.cve),
    )
}

function rank({ severity }) {
    return severities.indexOf(severity)
}
