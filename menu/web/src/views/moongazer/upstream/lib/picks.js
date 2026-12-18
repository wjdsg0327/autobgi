// 筛选集合为空时匹配全部数据，切换后按选项顺序收集并折叠全选状态。
export function fitsPicks(picks, fits) {
  return picks.length === 0 || picks.some(fits)
}

// 切换单个筛选值；所有选项均被选中时用空数组表达“全部”。
export function togglePick(options, picks, value) {
  const next = options.filter(option => (option === value) !== picks.includes(option))
  return next.length === options.length ? [] : next
}
