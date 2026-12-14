// The clipboard API works only over HTTPS, and dredge is often opened without it.
export async function copy(text) {
    try {
        await navigator.clipboard.writeText(text)
        return true
    } catch {
        return copyTheOldWay(text)
    }
}

// The old way copies a selection, so it is made where nobody sees it.
function copyTheOldWay(text) {
    const hidden = document.createElement('textarea')
    hidden.value = text
    hidden.style.cssText = 'position: fixed; opacity: 0'
    document.body.append(hidden)
    hidden.select()

    const copied = document.execCommand('copy')
    hidden.remove()
    return copied
}
