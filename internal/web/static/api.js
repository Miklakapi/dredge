let refreshing = null

// fetch that renews the access token when it has ended. A 401 means: log in again.
export async function request(path, options) {
    const response = await fetch(path, options)
    if (response.status !== 401) {
        return response
    }

    // A refresh token works once, so requests made together share one refresh.
    refreshing ??= fetch('api/refresh', { method: 'POST' }).finally(() => (refreshing = null))
    await refreshing

    // Tried even after a failed refresh: another tab may have just renewed the cookies.
    return fetch(path, options)
}
