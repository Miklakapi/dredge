// The first match wins, as most browsers also claim to be the ones they were built from.
const browsers = [
    ['Edg', 'Edge'],
    ['OPR', 'Opera'],
    ['Firefox', 'Firefox'],
    ['FxiOS', 'Firefox'],
    ['CriOS', 'Chrome'],
    ['Chrome', 'Chrome'],
    ['Safari', 'Safari'],
]

const systems = [
    ['iPhone', 'iPhone'],
    ['iPad', 'iPad'],
    ['Android', 'Android'],
    ['Windows', 'Windows'],
    ['Mac OS X', 'macOS'],
    ['Linux', 'Linux'],
]

const find = (names, userAgent) => names.find(([mark]) => userAgent.includes(mark))?.[1]

export function deviceName(userAgent) {
    const known = [find(browsers, userAgent), find(systems, userAgent)].filter(Boolean)

    return known.join(', ') || userAgent || 'Unknown device'
}
