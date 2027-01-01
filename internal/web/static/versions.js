// What the page shows about the versions of the images. A row is one image of one app.

export const hasUpdate = (row) => !!(row.patch || row.minor || row.major)

// The rows by what is to be done about them.
export function summarizeVersions(versions) {
    const byImage = (a, b) => a.app.localeCompare(b.app) || a.image.localeCompare(b.image)
    const sorted = [...versions].sort(byImage)

    return {
        floating: sorted.filter((row) => row.floating),
        updates: sorted.filter((row) => !row.floating && hasUpdate(row)),
        unchecked: sorted.filter((row) => row.problem && !row.floating && !hasUpdate(row)),
        current: sorted.filter((row) => !row.problem && !hasUpdate(row)),
    }
}

// What the page shows about the packages of the servers. A row is one server.

export const hasPackages = (row) => row.packages.length > 0

export const securityCount = (row) => row.packages.filter((item) => item.security).length

// The images, servers and repositories with something newer.
export const countUpdates = (versions, serverUpdates, repositoryUpdates) =>
    versions.filter(hasUpdate).length + serverUpdates.filter(hasPackages).length + repositoryUpdates.filter(hasPackages).length

// For servers and for repositories.
export function summarizePackages(rows) {
    const sorted = [...rows].sort((a, b) => a.app.localeCompare(b.app))

    return {
        pending: sorted.filter(hasPackages),
        unchecked: sorted.filter((row) => row.problem && !hasPackages(row)),
        current: sorted.filter((row) => !row.problem && !hasPackages(row)),
    }
}

// The name of the image without its registry, owner and tag.
export const shortName = (image) => image.split('@')[0].replace(/:[^/]*$/, '').split('/').pop()

// Docker takes latest when there is no tag, and none when the image is pinned by a digest.
export function tagOf(image) {
    const [name, digest] = image.split('@')

    return name.match(/:([^/]+)$/)?.[1] ?? (digest ? '' : 'latest')
}

// A version is shown where it first appears, so one that is the newest in every scope is no repetition.
export function scopes({ patch, minor, major }) {
    return {
        patch,
        minor: minor !== patch ? minor : '',
        major: major !== minor ? major : '',
    }
}

// The newest version, and how far it is from the running one.
export function newest(row) {
    const { patch, minor, major } = row
    const kind = major !== minor ? 'major' : minor !== patch ? 'minor' : 'patch'

    return { version: major || minor || patch, kind }
}

// The page of the project, the releases of it when it is on GitHub. Only web links are used.
export function changesLink(source) {
    let url
    try {
        url = new URL(source)
    } catch {
        return null
    }
    if (!['http:', 'https:'].includes(url.protocol)) {
        return null
    }

    const github = url.hostname === 'github.com'
    const path = url.pathname.replace(/\.git$/, '').replace(/\/$/, '')

    return github ? { url: `${url.origin}${path}/releases`, label: 'Releases ↗' } : { url: url.href, label: 'Project ↗' }
}
