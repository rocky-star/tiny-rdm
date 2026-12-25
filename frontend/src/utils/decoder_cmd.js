import { includes, isEmpty, toLower, toUpper, trim } from 'lodash'

/**
 * join execute path and arguments into a command string
 * @param {string} path
 * @param {string[]} args
 * @param {string} [emptyContent]
 * @param {string} [protocol] 'stdin' | 'argv'
 * @return {string}
 */
export const joinCommand = (path, args = [], emptyContent = '-', protocol = 'argv') => {
    const isStdin = toLower(trim(protocol)) === 'stdin'
    let cmd = ''
    if (!isEmpty(trim(path))) {
        let containValuePlaceholder = false
        const cleanPath = trim(path)
        cmd = includes(cleanPath, ' ') ? `"${cleanPath}"` : cleanPath
        for (let part of args || []) {
            if (isStdin) {
                if (part === undefined || part === null || part === '') {
                    continue
                }
                cmd += includes(part, ' ') ? ` "${part}"` : ` ${part}`
                continue
            }
            part = trim(part)
            if (isEmpty(part)) {
                continue
            }
            if (includes(part, ' ')) {
                cmd += ' "' + part + '"'
            } else {
                if (toUpper(part) === '{VALUE}') {
                    part = '{VALUE}'
                    containValuePlaceholder = true
                }
                cmd += ' ' + part
            }
        }
        if (!isStdin && !containValuePlaceholder) {
            cmd += ' {VALUE}'
        }
    }
    return cmd || emptyContent
}
