import { computed, reactive } from 'vue'

// Validators return an error message, or '' when the value is fine.

export function required(value: string, label: string): string {
  return value.trim() ? '' : `${label} is required`
}

export function maxLength(value: string, max: number, label: string): string {
  return value.trim().length > max ? `${label} can be at most ${max} characters` : ''
}

/** IPv4 address, IPv6 address in brackets, or hostname, each with an optional :port. */
export function address(value: string): string {
  const v = value.trim()
  if (!v) return 'Address is required'
  if (/\s/.test(v)) return 'An address cannot contain spaces'
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(v) || v.includes('/')) return 'Enter only the IP address or hostname, without https:// or a path'

  let host = v
  let port = ''
  const v6 = v.match(/^\[([0-9a-f:.]+)\](?::(\d*))?$/i)
  if (v6) {
    if (!v6[1].includes(':') || !/^[0-9a-f:.]+$/i.test(v6[1])) return 'This is not a valid IPv6 address'
    host = ''
    port = v6[2] ?? ''
    if (v.endsWith(':')) return 'Port must be between 1 and 65535'
  } else if (v.includes('[') || v.includes(']')) {
    return 'An IPv6 address goes in brackets, for example [fe80::1]'
  } else {
    const i = v.lastIndexOf(':')
    if (i >= 0) {
      if (v.indexOf(':') !== i) return 'An IPv6 address goes in brackets, for example [fe80::1]'
      host = v.slice(0, i)
      port = v.slice(i + 1)
      if (!port) return 'Port must be between 1 and 65535'
    }
  }
  if (port && (!/^\d+$/.test(port) || +port < 1 || +port > 65535)) return 'Port must be between 1 and 65535'
  if (v6) return ''

  if (!host) return 'Address is required'
  const parts = host.split('.')
  if (parts.every((p) => /^\d+$/.test(p))) {
    if (parts.length !== 4) return 'An IP address has four numbers, for example 192.168.1.20'
    if (parts.some((p) => +p > 255 || (p.length > 1 && p.startsWith('0')))) return 'Each number in an IP address must be between 0 and 255'
    return ''
  }
  // A dotted name whose last part starts with a digit is a mistyped IP address, not a hostname:
  // real hostnames end in a part that starts with a letter (camera.local, cam1.example.com).
  if (parts.length > 1 && !/^[a-z]/i.test(parts[parts.length - 1])) {
    return /^\d/.test(parts[0]) ? 'This is not a valid IP address' : 'The last part of a hostname must start with a letter'
  }
  if (host.length > 253) return 'This hostname is too long'
  if (parts.some((p) => !p)) return 'A hostname cannot have empty parts between dots'
  if (parts.some((p) => !/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/i.test(p))) return 'A hostname can only contain letters, digits and hyphens'
  return ''
}

/** Splits "host", "host:port", "[v6]" or "[v6]:port" into host and port (443 when none is given). */
export function splitAddress(value: string): { host: string; port: number } {
  const v = value.trim()
  const v6 = v.match(/^(\[[^\]]*\])(?::(\d+))?$/)
  if (v6) return { host: v6[1], port: v6[2] ? Number(v6[2]) : 443 }
  const i = v.lastIndexOf(':')
  if (i > 0 && v.indexOf(':') === i && /^\d+$/.test(v.slice(i + 1))) return { host: v.slice(0, i), port: Number(v.slice(i + 1)) }
  return { host: v, port: 443 }
}

/** The stored address: the host alone on the HTTPS default port 443, "host:port" otherwise. */
export function joinAddress(host: string, port: number): string {
  const h = host.trim()
  return port === 443 || !Number.isInteger(port) ? h : `${h}:${port}`
}

export function wholeNumber(value: number, min: number, max: number, label: string): string {
  if (!Number.isInteger(value)) return `${label} must be a whole number`
  if (value < min || value > max) return `${label} must be between ${min} and ${max}`
  return ''
}

/**
 * Form state for a set of named checks. Validation is live: every error is shown as soon as it applies,
 * and `valid` says whether saving may go ahead (the Save button is disabled while it is false).
 */
export function useValidation<K extends string>(checks: Record<K, () => string>) {
  const touched = reactive({}) as Record<string, boolean>
  const errors = computed(() => {
    const out = {} as Record<K, string>
    for (const k in checks) out[k] = checks[k]()
    return out
  })
  return {
    errors,
    valid: computed(() => Object.values<string>(errors.value).every((e) => !e)),
    shown: (k: K) => errors.value[k],
    touch: (k: K) => void (touched[k] = true),
    touchAll: () => {
      for (const k in checks) touched[k] = true
    },
  }
}
