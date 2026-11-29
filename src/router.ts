import { ref } from 'vue'

// Minimal hash router: "#/config/device/<id>/<channel>" -> ['config','device',id,channel]
function parse(): string[] {
  return location.hash.replace(/^#\/?/, '').split('/').filter(Boolean).map(decodeURIComponent)
}

export const route = ref<string[]>(parse())

window.addEventListener('hashchange', () => {
  route.value = parse()
})

export function go(...parts: string[]) {
  location.hash = '/' + parts.map(encodeURIComponent).join('/')
}
