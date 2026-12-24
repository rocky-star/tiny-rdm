export const GROUP_SEPARATOR = '::'

/**
 * Split a group path into segments.
 * @param {string} path
 * @returns {string[]}
 */
export function splitGroupPath(path) {
    if (!path) {
        return []
    }
    return String(path)
        .split(GROUP_SEPARATOR)
        .filter((seg) => seg.length > 0)
}

/**
 * Join group path segments with GROUP_SEPARATOR.
 * @param {...string} parts
 * @returns {string}
 */
export function joinGroupPath(...parts) {
    return parts
        .filter((part) => typeof part === 'string' && part.length > 0)
        .join(GROUP_SEPARATOR)
}

/**
 * Get the leaf segment name of a group path.
 * @param {string} path
 * @returns {string}
 */
export function getGroupLeafName(path) {
    const parts = splitGroupPath(path)
    return parts.length > 0 ? parts[parts.length - 1] : ''
}

/**
 * Get the parent path of a group path, or '' for a top-level group.
 * @param {string} path
 * @returns {string}
 */
export function getParentGroupPath(path) {
    const parts = splitGroupPath(path)
    if (parts.length <= 1) {
        return ''
    }
    return parts.slice(0, -1).join(GROUP_SEPARATOR)
}

/**
 * Check whether groupPath equals targetPath or is a descendant of targetPath.
 * @param {string} groupPath
 * @param {string} targetPath
 * @returns {boolean}
 */
export function isGroupOrDescendant(groupPath, targetPath) {
    if (!groupPath || !targetPath) {
        return false
    }
    return groupPath === targetPath || groupPath.startsWith(targetPath + GROUP_SEPARATOR)
}

/**
 * Format a group path for user-facing display.
 * @param {string} path
 * @returns {string}
 */
export function formatGroupDisplayPath(path) {
    return splitGroupPath(path).join(' / ')
}

/**
 * Validate a single group segment name (no '/', '\\', or GROUP_SEPARATOR).
 * @param {string} name
 * @returns {boolean}
 */
export function isValidGroupSegment(name) {
    if (typeof name !== 'string' || name.trim().length === 0) {
        return false
    }
    if (name.includes('/') || name.includes('\\') || name.includes(GROUP_SEPARATOR)) {
        return false
    }
    return true
}

/**
 * Build a unique tree key for a group node.
 * @param {string} groupPath
 * @returns {string}
 */
export function makeGroupKey(groupPath) {
    return groupPath + '/'
}

/**
 * Build a unique tree key for a server node.
 * @param {string} groupPath
 * @param {string} serverName
 * @returns {string}
 */
export function makeServerKey(groupPath, serverName) {
    return (groupPath || '') + '/' + serverName
}
