import { onBeforeUnmount, ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, START_LOCATION, useRouter } from 'vue-router'

export function usesNativeDesktop(profileId, status, nativeProfiles) {
  if (status?.desired && status.desktopBackend) return status.desktopBackend === 'native'
  return nativeProfiles?.[profileId] === true
}

export function openRemoteDesktop(router, profileId, query) {
  return router.push({ path: `/OneRemote/Desktop/${encodeURIComponent(profileId)}`, query })
}

export function markDesktopEntry(to, from, routerHistory) {
  if (from !== START_LOCATION) {
    to.meta.freshDesktopEntry = routerHistory.location === from.fullPath
    return
  }
  const timing = window.performance
  const type = timing?.getEntriesByType?.('navigation')?.[0]?.type
  to.meta.freshDesktopEntry = type ? type === 'navigate' : timing?.navigation?.type === 0
}

export function openRemoteConsole(router, profileId, { refresh = false } = {}) {
  const query = profileId ? { focus: profileId } : {}
  if (profileId && refresh) query.refresh = '1'
  return router.push({ path: '/OneRemote/Wall', query })
}

export function useDesktopRouteActivity({ pauseOnUpdate = false } = {}) {
  const active = ref(true)
  const router = useRouter()
  let destination
  function pause(to) {
    destination = to
    active.value = false
  }
  function finish(to) {
    if (to !== destination) return
    destination = null
    active.value = true
  }
  onBeforeRouteLeave(pause)
  if (pauseOnUpdate) onBeforeRouteUpdate(pause)
  onBeforeUnmount(router.afterEach(finish))
  onBeforeUnmount(router.onError((error, to) => finish(to)))
  return active
}
