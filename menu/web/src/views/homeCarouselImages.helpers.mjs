export function buildPriorityCarouselWindow(images, activeIndex, preloadAhead = 1) {
  if (!Array.isArray(images) || images.length === 0) {
    return []
  }

  const safeActiveIndex = Number.isInteger(activeIndex) && activeIndex >= 0
    ? activeIndex % images.length
    : 0
  const totalSlots = Math.max(0, preloadAhead) + 1
  const windowIndexes = []

  for (let offset = 0; offset < totalSlots; offset += 1) {
    const index = (safeActiveIndex + offset) % images.length

    if (!windowIndexes.includes(index)) {
      windowIndexes.push(index)
    }
  }

  return windowIndexes.map((index) => ({
    index,
    src: images[index]
  }))
}
