import { hasUpdate } from './versions.js'

export const severities = ['critical', 'high', 'medium', 'low', 'negligible', 'unknown']

export const views = {
    urgent: { label: 'Urgent', shows: (finding) => !finding.ignore && finding.urgent },
    unread: { label: 'Unread', shows: (finding) => !finding.ignore && !finding.seen },
    exploited: { label: 'Exploited', shows: (finding) => !finding.ignore && finding.exploited },
    all: { label: 'All', shows: (finding) => !finding.ignore },
    ignored: { label: 'Ignored', shows: (finding) => !!finding.ignore },
}

export const noFilter = { view: 'urgent', severity: '', fix: '', search: '' }

export function applyFilter(findings, { view, severity, fix, search }) {
    const text = search.trim().toLowerCase()

    return findings.filter(
        (finding) =>
            views[view].shows(finding) &&
            (!severity || finding.severity === severity) &&
            (!fix || (fix === 'yes') === !!finding.fixedIn) &&
            `${finding.cve} ${finding.package}`.toLowerCase().includes(text),
    )
}

// One row for a CVE of an app, however many packages it is in. The worst ones come first.
export function groupByCVE(findings) {
    return group(findings, (finding) => `${finding.app} ${finding.cve}`)
        .map((packages) => ({
            ...packages[0],
            ...summarize(packages),
            packages,
        }))
        .sort((a, b) => worstFirst(a, b) || a.app.localeCompare(b.app) || a.cve.localeCompare(b.cve))
}

// One row for a package of an app, with all its CVEs.
export function groupByPackage(findings) {
    return group(findings, (finding) => finding.package)
        .map((list) => ({
            name: list[0].package,
            ...summarize(list),
            versions: unique(list.map((finding) => finding.version)),
            images: unique(list.map((finding) => finding.image)),
            fixes: unique(list.map((finding) => finding.fixedIn).filter(Boolean)),
            fixable: list.filter((finding) => finding.fixedIn).length,
            unread: list.filter((finding) => !finding.seen).length,
            findings: list.sort((a, b) => worstFirst(a, b) || a.cve.localeCompare(b.cve)),
        }))
        .sort((a, b) => worstFirst(a, b) || b.findings.length - a.findings.length)
}

// Findings of a server are kept like those of an app, under this prefix.
export const isServer = (app) => app.startsWith('server:')

// And those of a repository under this one.
export const isRepository = (app) => app.startsWith('repo:')

export const label = (app) => app.replace(/^(server|repo):/, '')

// What the menu and the overview show about every app, server and repository, the most urgent first.
export function summarizeApps(data) {
    const { findings, images, lastScan, servers, repositories, versions, serverUpdates, repositoryUpdates } = data
    const names = unique([...servers, ...repositories, ...images, ...findings].map((entry) => entry.app))

    return names
        .map((name) => {
            const own = images.filter((image) => image.app === name)
            const rows = groupByCVE(findings.filter((finding) => finding.app === name && !finding.ignore))
            const count = (test) => rows.filter(test).length

            return {
                name,
                images: own,
                url: repositories.find((repository) => repository.app === name)?.url,
                unreachable: servers.some((server) => server.app === name && server.unreachable),
                // An app that the last scan did not see runs no more. Servers and repositories stay.
                gone: !isServer(name) && !isRepository(name) && !!lastScan && own.every((image) => new Date(image.lastSeen) < new Date(lastScan.appsChecked)),
                // Silence about such an image means nothing.
                unchecked: own.length
                    ? own.filter(problem).map((image) => `${image.name}: ${problem(image)}`)
                    : ['not scanned yet'],
                updates:
                    versions.filter((row) => row.app === name && hasUpdate(row)).length +
                    [...serverUpdates, ...repositoryUpdates].filter((row) => row.app === name && row.packages.length).length,
                urgent: count((row) => row.urgent),
                unreadUrgent: count((row) => row.urgent && !row.seen),
                unread: count((row) => !row.seen),
                critical: count((row) => row.severity === 'critical'),
                high: count((row) => row.severity === 'high'),
                fixable: count((row) => row.packages.some((finding) => finding.fixedIn)),
                unfixable: count((row) => !row.packages.some((finding) => finding.fixedIn)),
            }
        })
        .sort((a, b) => b.urgent - a.urgent || a.name.localeCompare(b.name))
}

export function problem(image) {
    if (image.failed) {
        return 'not scanned'
    }
    if (image.unchecked) {
        return `not checked: ${image.unchecked}`
    }

    return image.packages ? '' : 'nothing recognized inside'
}

export const targets = (rows) => rows.map(({ app, cve }) => ({ app, cve }))

function group(findings, keyOf) {
    const groups = new Map()

    for (const finding of findings) {
        const key = keyOf(finding)
        groups.set(key, groups.get(key) ?? [])
        groups.get(key).push(finding)
    }

    return [...groups.values()]
}

function summarize(findings) {
    return {
        severity: severities[Math.min(...findings.map(rank))],
        exploited: findings.some((finding) => finding.exploited),
        urgent: findings.some((finding) => finding.urgent),
        seen: findings.every((finding) => finding.seen),
    }
}

function worstFirst(a, b) {
    return b.exploited - a.exploited || rank(a) - rank(b)
}

function rank({ severity }) {
    return severities.indexOf(severity)
}

const unique = (values) => [...new Set(values)]

const orders = {
    severity: worstFirst,
    cve: (a, b) => a.cve.localeCompare(b.cve),
    app: (a, b) => a.app.localeCompare(b.app),
    package: (a, b) => a.package.localeCompare(b.package),
    date: (a, b) => Date.parse(b.firstSeen) - Date.parse(a.firstSeen), // Newest first.
}

// Rows that are equal keep the order of groupByCVE, so the worst stay on top.
export function sortRows(rows, { by, reversed }) {
    const sorted = [...rows].sort(orders[by])

    return reversed ? sorted.reverse() : sorted
}

// What the search finds: apps, then packages and CVEs, each with the view that shows it.
export function search(apps, findings, query) {
    const text = query.trim().toLowerCase()
    const matching = apps.filter((app) => label(app.name).toLowerCase().includes(text))
    const hits = matching.map((app) => ({ kind: 'app', app: app.name, label: label(app.name) }))
    if (!text) {
        return hits
    }

    return [...hits.slice(0, 5), ...searchIn(findings, 'package', text), ...searchIn(findings, 'cve', text)]
}

function searchIn(findings, field, text) {
    const found = findings.filter((finding) => finding[field].toLowerCase().includes(text))

    return group(found, (finding) => `${finding.app} ${finding[field]}`)
        .slice(0, 8)
        .map((list) => ({
            kind: field === 'cve' ? 'CVE' : field,
            app: list[0].app,
            label: list[0][field],
            query: list[0][field],
            view: list.every((finding) => finding.ignore) ? 'ignored' : 'all',
        }))
}
